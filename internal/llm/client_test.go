package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func frame(payload string) string { return "data: " + payload + "\n\n" }

// streamServer answers a chat request with raw SSE text and records the body it received.

func streamServer(t *testing.T, sse string) (*Client, *ChatRequest) {
	t.Helper()
	var got ChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, sse)
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL + "/v1"), &got
}

func collect(t *testing.T, c *Client) (Turn, []Delta, error) {
	t.Helper()
	var deltas []Delta
	turn, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, func(d Delta) {
		deltas = append(deltas, d)
	})
	return turn, deltas, err
}

func TestChatStreamRequestIsAlwaysStreamed(t *testing.T) {
	body := ChatRequest{
		Model:              "m",
		Messages:           []Message{{Role: "user", Content: "go"}},
		Tools:              []ToolSpec{{Type: "function", Function: ToolFunction{Name: "list_dir", Parameters: json.RawMessage(`{"type":"object"}`)}}},
		ToolChoice:         "auto",
		MaxTokens:          512,
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	}
	sse := frame(`{"choices":[{"delta":{"content":"ok"}}],"finish_reason":"stop"}`)
	c, got := streamServer(t, sse)
	var rendered int
	if _, err := c.ChatStream(context.Background(), body, func(Delta) { rendered++ }); err != nil {
		t.Fatal(err)
	}
	if rendered == 0 {
		t.Fatal("no deltas reached the renderer")
	}
	if !got.Stream {
		t.Fatal("stream must always be true")
	}
	if got.MaxTokens != 512 || got.ToolChoice != "auto" || got.ChatTemplateKwargs["enable_thinking"] != false {
		t.Fatalf("request lost fields: %+v", got)
	}
	if got.Messages[0].Reasoning != "" {
		t.Fatal("thinking must not be sent back")
	}
}

func TestChatStreamKeepsServerTimings(t *testing.T) {
	sse := frame(`{"choices":[{"delta":{"content":"x"}}]}`) +
		frame(`{"choices":[],"timings":{"cache_n":120,"prompt_n":961,"predicted_n":60,"prompt_per_second":456.2,"predicted_per_second":34.2,"draft_n":80,"draft_n_accepted":52}}`)
	c, _ := streamServer(t, sse)

	turn, _, err := collect(t, c)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Timings.PromptTokens() != 1081 || turn.Timings.PredictedPerSecond != 34.2 {
		t.Fatalf("timings = %+v", turn.Timings)
	}
	// a router running a draft model reports what it proposed and what was kept
	if turn.Timings.DraftN != 80 || turn.Timings.DraftNAccepted != 52 {
		t.Errorf("the draft counters were dropped: %+v", turn.Timings)
	}
}

func TestChatStreamQuotesTheServerErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"error":"Failed to parse tool call arguments as JSON"}`)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL+"/v1").ChatStream(context.Background(), ChatRequest{}, nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") || !strings.Contains(err.Error(), "tool call arguments") {
		t.Fatalf("error = %v, want the status and the quoted body", err)
	}
}

func TestModelsReadsContextSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[
		  {"id":"loaded","meta":{"n_ctx":8192}},
		  {"id":"unloaded","status":{"args":["llama-server","--ctx-size","131072","-m","x.gguf"]}},
		  {"id":"silent"},
		  {"id":""}]}`)
	}))
	defer srv.Close()

	models, err := NewClient(srv.URL + "/v1").Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelInfo{{ID: "loaded", CtxSize: 8192}, {ID: "unloaded", CtxSize: 131072}, {ID: "silent"}}
	if len(models) != len(want) {
		t.Fatalf("models = %+v", models)
	}
	for i := range want {
		if models[i] != want[i] {
			t.Errorf("model %d = %+v, want %+v", i, models[i], want[i])
		}
	}
}

// a router's list names the window in many shapes, and /props is not asked once it lists several
func TestModelsReadTheWindowInEveryShapeAServerWritesIt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
		  {"id":"short-flag","status":{"args":["llama-server","-c","100000","-m","x.gguf"]}},
		  {"id":"equals","status":{"args":["llama-server","--ctx-size=65536"]}},
		  {"id":"openrouter","context_length":131072},
		  {"id":"baseten","max_context_length":32768},
		  {"id":"vllm","max_model_len":40960},
		  {"id":"slot-wins","meta":{"n_ctx":16384},"context_length":262144}]}`)
	}))
	defer srv.Close()

	models, err := NewClient(srv.URL + "/v1").Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"short-flag": 100000, "equals": 65536, "openrouter": 131072, "baseten": 32768,
		"vllm": 40960, "slot-wins": 16384}
	for _, m := range models {
		if m.CtxSize != want[m.ID] {
			t.Errorf("%s: window %d, want %d", m.ID, m.CtxSize, want[m.ID])
		}
	}
}

func TestModelsSayWhetherTheyTakeImages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
		  {"id":"declared","meta":{"n_ctx":8192,"input_modalities":["text","image"]}},
		  {"id":"architecture","architecture":{"input_modalities":["text","image"]},"meta":{"n_ctx":256000}},
		  {"id":"architecture-text","architecture":{"input_modalities":["text"],"output_modalities":["text"]}},
		  {"id":"projector","status":{"args":["llama-server","--mmproj","mmproj.gguf","-m","x.gguf"]}},
		  {"id":"radiance","capabilities":{"image":true,"audio":false}},
		  {"id":"radiance-parked","capabilities":null},
		  {"id":"radiance-text","capabilities":{"image":false}},
		  {"id":"no-projector","status":{"args":["llama-server","-m","x.gguf"]}},
		  {"id":"says-text","meta":{"input_modalities":["text"]}}]}`)
	}))
	defer srv.Close()

	models, err := NewClient(srv.URL + "/v1").Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range models {
		seen[m.ID] = m.Vision
	}
	want := map[string]bool{"declared": true, "architecture": true, "architecture-text": false,
		"projector": true, "radiance": true, "radiance-parked": false, "radiance-text": false,
		"no-projector": false, "says-text": false}
	for id, expect := range want {
		if got, ok := seen[id]; got != expect || !ok {
			t.Errorf("%s vision = %v (present: %v), want %v", id, got, ok, expect)
		}
	}
}

func TestModelsReportsEmptyAndFailedServers(t *testing.T) {
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer empty.Close()
	if _, err := NewClient(empty.URL + "/v1").Models(context.Background()); err == nil {
		t.Fatal("an empty model list should be an error")
	}

	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, "no healthy upstream")
	}))
	defer unavailable.Close()
	_, err := NewClient(unavailable.URL + "/v1").Models(context.Background())
	if err == nil || !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "no healthy upstream") {
		t.Fatalf("error = %v", err)
	}
}

func flakyServer(t *testing.T, fails int, status int, body string) (*Client, *atomic.Int32) {
	t.Helper()
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= int32(fails) {
			w.WriteHeader(status)
			fmt.Fprint(w, body)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, frame(`{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL + "/v1"), &attempts
}

func TestChatStreamRetriesATransientGatewayFailure(t *testing.T) {
	c, attempts := flakyServer(t, 1, http.StatusBadGateway, "upstream went away")
	turn, _, err := collect(t, c)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Message.Content != "ok" {
		t.Errorf("answer = %q, want the retry to succeed", turn.Message.Content)
	}
	if attempts.Load() != 2 {
		t.Errorf("attempts = %d, want 2", attempts.Load())
	}
}

func TestChatStreamDoesNotReplayADeterministicServerError(t *testing.T) {
	c, attempts := flakyServer(t, 5, http.StatusInternalServerError, `{"error":"Failed to parse tool call arguments as JSON"}`)
	_, _, err := collect(t, c)
	if err == nil {
		t.Fatal("want an error")
	}
	if attempts.Load() != 1 {
		t.Errorf("attempts = %d, want 1: replaying a bad request only wastes a turn", attempts.Load())
	}
}

func TestChatStreamNamesALoadingModel(t *testing.T) {
	c, attempts := flakyServer(t, 5, http.StatusServiceUnavailable, `{"error":"model is loading"}`)
	_, _, err := collect(t, c)
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "may still be starting") {
		t.Errorf("error = %v, want the hint that the server is still loading the model", err)
	}
	if attempts.Load() != chatAttempts {
		t.Errorf("attempts = %d, want %d", attempts.Load(), chatAttempts)
	}
}

func TestChatStreamRetriesADroppedConnection(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		conn.Close()
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL+"/v1").ChatStream(context.Background(),
		ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err == nil {
		t.Fatal("want an error")
	}
	if attempts.Load() != chatAttempts {
		t.Errorf("attempts = %d, want %d", attempts.Load(), chatAttempts)
	}
}

func TestChatStreamStopsPromptlyWhenCancelled(t *testing.T) {
	c, attempts := flakyServer(t, 5, http.StatusServiceUnavailable, "model is loading")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	_, err := c.ChatStream(ctx, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if attempts.Load() != 0 {
		t.Errorf("attempts = %d, want no request at all", attempts.Load())
	}
	if spent := time.Since(start); spent > retryWait/2 {
		t.Errorf("waited %v after the user cancelled, want no retry delay at all", spent)
	}
}

func TestNoRequestCarriesAnAuthHeader(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"m","meta":{"n_ctx":8192}}]}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	if _, err := c.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil); err != nil {
		t.Fatal(err)
	}
	for _, got := range seen {
		if got != "" {
			t.Errorf("Authorization = %q, want no header on /models and /chat", got)
		}
	}
}

func TestAnAPIKeyIsSentAsABearerTokenOnEveryRequest(t *testing.T) {
	const key = "sk-test"
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if got := r.Header.Get("Authorization"); got != "Bearer "+key {
			t.Errorf("%s did not carry the expected bearer token", r.URL.Path)
		}
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"m"},{"id":"other"}]}`)
		case "/props":
			fmt.Fprint(w, `{"total_slots":1}`)
		case "/slots/2":
			fmt.Fprint(w, `{}`)
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`+"\n\n"+`data: [DONE]`+"\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	c.APIKey = key
	if _, err := c.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.SlotCount(context.Background()); got != 1 {
		t.Errorf("slot count = %d, want 1", got)
	}
	if err := c.SaveSlot(context.Background(), 2, "cache"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 4 {
		t.Errorf("requests = %d, want models, props, slot and chat", got)
	}
}

// a stream that started answering and then stops is dead; one that never started is waited for
func TestChatStreamGivesUpOnAStreamThatGoesQuiet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"x"}}]}`+"\n\n")
		w.(http.Flusher).Flush() // one chunk arrives, then silence
		<-r.Context().Done()
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	c.Idle = 50 * time.Millisecond
	_, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err == nil || !strings.Contains(err.Error(), "sent nothing for 50ms") {
		t.Fatalf("ChatStream() error = %v, want the gap between tokens named", err)
	}
}

// a fold-rewritten prompt sends nothing for a while: the first-byte wait is not the wait between tokens
func TestChatStreamWaitsForAServerToStartAnswering(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		time.Sleep(120 * time.Millisecond) // longer than a token gap, shorter than the opening wait
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"late"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	c.Idle, c.opening = 40*time.Millisecond, 2*time.Second
	turn, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err != nil {
		t.Fatalf("a slow start was cut off: %v", err)
	}
	if turn.Message.Content != "late" {
		t.Fatalf("content = %q", turn.Message.Content)
	}
}

// the opening wait still ends a stream that never began, and the error names that wait
func TestChatStreamGivesUpWhenNoByteArrives(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush() // headers arrive, then nothing at all
		<-r.Context().Done()
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	c.Idle, c.opening = time.Minute, 50*time.Millisecond
	_, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err == nil || !strings.Contains(err.Error(), "sent nothing for 50ms") {
		t.Fatalf("ChatStream() error = %v, want the opening wait named", err)
	}
}

func TestChatStreamTakesAsLongAsItNeedsBetweenChunks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < 4; i++ {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(40 * time.Millisecond)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	c.Idle = 150 * time.Millisecond // longer than any gap, shorter than the whole stream
	turn, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err != nil {
		t.Fatalf("a slow but living stream must not be cut off: %v", err)
	}
	if turn.Message.Content != "xxxx" {
		t.Fatalf("content = %q", turn.Message.Content)
	}
}

func TestTheWireNeverCarriesYkodeOwnResultIds(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	if _, err := NewClient(srv.URL+"/v1").ChatStream(context.Background(), ChatRequest{
		Messages: []Message{{Role: "tool", Name: "read_file", ToolCallID: "c1", CallID: "r1", Content: "the text"}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.Messages) != 1 {
		t.Fatalf("the request carried %d messages", len(sent.Messages))
	}
	if _, ok := sent.Messages[0]["call_id"]; ok {
		t.Errorf("ykode's own result id went to the server: %s", body)
	}
	if _, ok := sent.Messages[0]["tool_call_id"]; !ok {
		t.Errorf("the server's own id went missing from the request: %s", body)
	}
}

// every request names the run, so a proxy can keep it on the slot already holding its prompt cache
func TestEveryRequestNamesTheRunItBelongsTo(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("X-Session-Id"))
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"m","n_ctx":4096}]}`)
		default:
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, frame(`{"choices":[{"delta":{"content":"hi"}}]}`)+"data: [DONE]\n\n")
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/v1")
	if _, err := c.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ChatStream(context.Background(), ChatRequest{Model: "m"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, got := range seen {
		if got != "" {
			t.Errorf("a request carried %q before the run was named", got)
		}
	}

	c.Session = "20261108-1930.000"
	seen = nil
	if _, err := c.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ChatStream(context.Background(), ChatRequest{Model: "m"}, nil); err != nil {
		t.Fatal(err)
	}
	named := len(seen) >= 2
	for _, got := range seen {
		named = named && got == c.Session
	}
	if !named {
		t.Errorf("requests carried %v, want the run on every one", seen)
	}
}

// the second failure of a retried turn is the blander one, so the first travels with the error
func TestARetriedFailureKeepsTheFirstReason(t *testing.T) {
	c, attempts := flakyServer(t, 5, http.StatusServiceUnavailable, "model is loading")
	_, _, err := collect(t, c)
	if err == nil {
		t.Fatal("want an error")
	}
	if attempts.Load() != chatAttempts {
		t.Errorf("attempts = %d, want %d", attempts.Load(), chatAttempts)
	}
	if !strings.Contains(err.Error(), "model is loading") {
		t.Errorf("%v: want the first failure's reason kept beside the second", err)
	}
}

// propsServer answers /v1/models with the given list and /props with the given body, or 404 when it is empty
func propsServer(t *testing.T, models, props string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, models)
		case "/props":
			if props == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, props)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL + "/v1")
}

// stock llama-server lists no window in /models: /props gives the slot's, so no --ctx is needed
func TestAWindowTheModelListLacksIsReadFromProps(t *testing.T) {
	c := propsServer(t, `{"data":[{"id":"qwen","meta":{"n_ctx_train":262144}}]}`,
		`{"default_generation_settings":{"n_ctx":65536},"modalities":{"vision":true}}`)
	models, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if models[0].CtxSize != 65536 || !models[0].Vision {
		t.Errorf("got %+v, want the 65536 window and the eyes /props reports", models[0])
	}
}

func TestTheLoadedModelInputWindowComesFromMaxInputTokens(t *testing.T) {
	c := propsServer(t, `{"data":[
	  {"id":"other"},
	  {"id":"nemochonk-ultra","max_input_tokens":256000,"max_output_tokens":256000}
	]}`, "")
	models, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[1].CtxSize != 256000 {
		t.Errorf("models = %+v, want the loaded model's 256000-token input window", models)
	}
}

// several slots share one model's window, and a request only ever gets one slot's share
func TestASlotsSmallerWindowWinsOverTheModels(t *testing.T) {
	c := propsServer(t, `{"data":[{"id":"qwen","meta":{"n_ctx":131072}}]}`, `{"default_generation_settings":{"n_ctx":32768}}`)
	models, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if models[0].CtxSize != 32768 {
		t.Errorf("window %d, want the slot's 32768", models[0].CtxSize)
	}
}

// a router's /props is about whichever model it loaded, so a list of several is left as it came
func TestPropsIsNotAskedAboutARoutersSeveralModels(t *testing.T) {
	c := propsServer(t, `{"data":[{"id":"a","meta":{"n_ctx":8192}},{"id":"b","meta":{"n_ctx":131072}}]}`,
		`{"default_generation_settings":{"n_ctx":4096}}`)
	models, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if models[0].CtxSize != 8192 || models[1].CtxSize != 131072 {
		t.Errorf("got %+v, want each model's own window", models)
	}
}

// a server with no /props is an OpenAI-compatible one like any other: the list stands
func TestAServerWithoutPropsKeepsWhatItsListSaid(t *testing.T) {
	c := propsServer(t, `{"data":[{"id":"qwen","meta":{"n_ctx":16384}}]}`, "")
	models, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if models[0].CtxSize != 16384 {
		t.Errorf("window %d, want the 16384 the list said", models[0].CtxSize)
	}
}

// radiance names the words a template takes at the end of a long body, so the list survives the read
func TestARefusedEffortCarriesTheWordsTheServerNamed(t *testing.T) {
	message := strings.Repeat("this template takes other levels. ", 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":{"message":"reasoning_effort: 'max' is not a level. %s","param":"reasoning_effort",`+
			`"code":"unsupported_value","supported":["none","minimal","low","medium","xhigh"]}}`, message)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL+"/v1").ChatStream(context.Background(), ChatRequest{ReasoningEffort: "max"}, nil)
	supported, rejected := RejectedEffort(err)
	if !rejected || strings.Join(supported, ",") != "none,minimal,low,medium,xhigh" {
		t.Fatalf("rejected = %v, supported = %v from %v", rejected, supported, err)
	}
	if len(err.Error()) > maxErrorQuote+64 {
		t.Errorf("the error quotes %d bytes of the body, want at most %d", len(err.Error()), maxErrorQuote)
	}
}

// llama.cpp says the template refused the word without listing others: still a refusal, with no list
func TestARefusalThatNamesNoWordsIsStillARefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":400,"message":"reasoning_effort \"max\" is not supported by the chat template"}}`)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL+"/v1").ChatStream(context.Background(), ChatRequest{ReasoningEffort: "max"}, nil)
	if supported, rejected := RejectedEffort(err); !rejected || len(supported) != 0 {
		t.Errorf("rejected = %v, supported = %v from %v", rejected, supported, err)
	}
}

// any other refusal is not about the effort word, so it is not answered by changing it
func TestAnUnrelatedRefusalIsNotAnEffortRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"the request exceeds the available context size"}`)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL+"/v1").ChatStream(context.Background(), ChatRequest{}, nil)
	if _, rejected := RejectedEffort(err); rejected {
		t.Errorf("an overflow was read as a refused effort: %v", err)
	}
	if _, rejected := RejectedEffort(errors.New("reasoning_effort")); rejected {
		t.Error("an error that is not a server's answer was read as a refused effort")
	}
}

// the thinking cap goes under both names: strata and llama.cpp read one, radiance the other
func TestTheThinkingCapIsSentUnderBothNames(t *testing.T) {
	req := ChatRequest{Model: "m", ReasoningEffort: "high"}
	req.CapThinking(4096)
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"reasoning_effort":"high"`, `"thinking_budget_tokens":4096`, `"reasoning_budget_tokens":4096`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the request lacks %s: %s", want, raw)
		}
	}
	req.CapThinking(0)
	req.ReasoningEffort = ""
	raw, _ = json.Marshal(req)
	for _, absent := range []string{"reasoning_effort", "budget_tokens"} {
		if strings.Contains(string(raw), absent) {
			t.Errorf("a request with no cap and no word still names %s: %s", absent, raw)
		}
	}
}

// an error that quotes a long body stops on a whole character, so the message is still valid UTF-8
func TestAQuotedErrorBodyNeverSplitsACharacter(t *testing.T) {
	failure := chatFailure{status: "500 Internal Server Error", detail: strings.Repeat("a", maxErrorQuote-1) + strings.Repeat("é", 10)}
	if msg := failure.Error(); !utf8.ValidString(msg) || !strings.HasSuffix(msg, ": "+strings.Repeat("a", maxErrorQuote-1)) {
		t.Errorf("the error ends %q", msg[max(len(msg)-20, 0):])
	}
}

// servers that follow the API parse arguments out of a string, and a resumed call must send the same bytes
func TestArgumentsTravelAsAStringThatDoesNotChangeOnResume(t *testing.T) {
	sent := func(args string) string {
		raw, err := json.Marshal(ChatRequest{Messages: []Message{{Role: "assistant", ToolCalls: []ToolCall{{ID: "c1", Type: "function",
			Function: FunctionCall{Name: "write_file", Arguments: json.RawMessage(args)}}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	live := `{"path": "a.html", "content": "<b>&\u0041 \\u003c"}`
	saved, err := json.Marshal(json.RawMessage(live)) // what a session file holds
	if err != nil {
		t.Fatal(err)
	}
	if sent(live) != sent(string(saved)) {
		t.Errorf("a resumed call is sent as other bytes:\n%s\n%s", sent(live), sent(string(saved)))
	}
	var body struct {
		Messages []struct {
			ToolCalls []struct {
				Function struct{ Arguments string }
			} `json:"tool_calls"`
		}
	}
	if err := json.Unmarshal([]byte(sent(live)), &body); err != nil {
		t.Fatalf("arguments are not a string: %v", err)
	}
	var want, got map[string]string
	if json.Unmarshal([]byte(live), &want) != nil || json.Unmarshal([]byte(body.Messages[0].ToolCalls[0].Function.Arguments), &got) != nil {
		t.Fatal("the arguments sent are not the JSON that was written")
	}
	if got["content"] != want["content"] || got["path"] != want["path"] {
		t.Errorf("arguments = %q, want %q", got, want)
	}
}

func TestAWholeAnswerInPlaceOfAStreamIsNotAskedForTwice(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"a whole answer"}}]}`)
	}))
	defer srv.Close()
	_, _, err := collect(t, NewClient(srv.URL+"/v1"))
	if err == nil || !strings.Contains(err.Error(), "instead of an event stream") || attempts.Load() != 1 {
		t.Errorf("%d attempts, err = %v; want one, and the reason", attempts.Load(), err)
	}
}

// a server that never even sends its headers is reported as silent, not as cancelled by somebody
func TestChatStreamNamesTheWaitWhenNoHeaderArrives(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := NewClient(srv.URL + "/v1")
	c.Idle, c.opening = time.Minute, 50*time.Millisecond
	_, err := c.ChatStream(context.Background(), ChatRequest{Model: "m"}, nil)
	if err == nil || !strings.Contains(err.Error(), "sent nothing for 50ms") {
		t.Fatalf("ChatStream() error = %v, want the wait named", err)
	}
}

func TestALongerSilenceAlsoLengthensTheOpeningWait(t *testing.T) {
	c := NewClient("http://unused")
	if c.WaitThrough(time.Minute); c.Idle != time.Minute || c.opening != firstByteWait {
		t.Errorf("a short silence gave %s and %s", c.Idle, c.opening)
	}
	if c.WaitThrough(time.Hour); c.Idle != time.Hour || c.opening != time.Hour {
		t.Errorf("an hour of silence gave %s and %s", c.Idle, c.opening)
	}
}
