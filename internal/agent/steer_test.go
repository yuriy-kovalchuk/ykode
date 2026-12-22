package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// steerSink adds an ask at the event it waits for, the mid-turn moment a front end types at
type steerSink struct {
	captureSink
	wait  EventKind
	ask   string
	agent *Agent
	gave  bool
}

func (s *steerSink) Emit(ev Event) {
	if !s.gave && ev.Kind == s.wait {
		s.gave = true
		s.agent.Steer(s.ask)
	}
	s.captureSink.Emit(ev)
}

// what was typed mid-turn reaches the model at the next round-trip, interrupting nothing running
func TestASteeredAskJoinsTheNextRoundTrip(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":"seeded.txt"}`}, "tool_calls"),
		sse("", "both files are there", "", nil, "stop"),
	}}
	sink := &steerSink{wait: ToolEnd, ask: "and the tests too"}
	a, done := newAgent(t, stub, Options{MaxTurns: 5, MaxTokens: 512}, sink)
	defer done()
	sink.agent = a

	if err := a.Ask(context.Background(), "what files are here?"); err != nil {
		t.Fatal(err)
	}
	second := stub.requests[1]["messages"].([]any)
	if !hasVoice(second, "user", "and the tests too") {
		t.Fatalf("the next round-trip never got the ask:\n%v", second)
	}
	if !steered(sink, "and the tests too") {
		t.Errorf("the run never said it took the ask: %v", sink.kinds())
	}
}

// an ask that was typed but never reached the model is handed back rather than lost
func TestAnAskWaitingWhenTheRunEndedIsHandedBack(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("", "one file", "", nil, "stop")}}
	a, done := newAgent(t, stub, Options{MaxTurns: 5, MaxTokens: 512}, &captureSink{})
	defer done()

	a.Steer("and the tests too")
	if got := a.Waiting(); len(got) != 1 || got[0] != "and the tests too" {
		t.Fatalf("waiting = %v, want the ask shown until it is delivered", got)
	}
	ask, ok := a.NextWaiting()
	if !ok || ask != "and the tests too" {
		t.Fatalf("next waiting = %q, ok=%v, want the ask to start as an ordinary prompt", ask, ok)
	}
	if _, ok := a.NextWaiting(); ok {
		t.Errorf("the same ask was handed over twice")
	}
}

// starting over forgets what was waiting too: it would otherwise land in an empty conversation
func TestStartingOverDropsWhatWasWaiting(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("", "one file", "", nil, "stop")}}
	a, done := newAgent(t, stub, Options{MaxTurns: 5, MaxTokens: 512}, &captureSink{})
	defer done()

	a.Steer("and the tests too")
	a.Reset()
	if got := a.Waiting(); len(got) != 0 {
		t.Fatalf("waiting after a reset = %v, want nothing", got)
	}
}

// two asks typed in a row arrive in the order they were typed
func TestAsksAreTakenInTheOrderTheyWereTyped(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":"seeded.txt"}`}, "tool_calls"),
		sse("", "done", "", nil, "stop"),
	}}
	sink := &steerSink{wait: ToolEnd, ask: "first", agent: nil}
	a, done := newAgent(t, stub, Options{MaxTurns: 5, MaxTokens: 512}, sink)
	defer done()
	sink.agent = a
	sink.gave = false

	if err := a.Ask(context.Background(), "start"); err != nil {
		t.Fatal(err)
	}
	a.Steer("second")
	messages := stub.requests[1]["messages"].([]any)
	if !hasVoice(messages, "user", "first") {
		t.Fatalf("the first ask is missing:\n%v", messages)
	}
	if got := a.Waiting(); len(got) != 1 || got[0] != "second" {
		t.Fatalf("waiting = %v, want the ask typed after the run to stay", got)
	}
}

// steeredText says whether the run reported taking an ask.
func steered(sink *steerSink, text string) bool {
	for _, ev := range sink.events {
		if ev.Kind == Steered && strings.Contains(ev.Text, text) {
			return true
		}
	}
	return false
}

// hasVoice says whether a request carries a message in that voice holding that text.
func hasVoice(messages []any, role, text string) bool {
	for _, raw := range messages {
		m := raw.(map[string]any)
		if m["role"] == role && strings.Contains(fmt.Sprint(m["content"]), text) {
			return true
		}
	}
	return false
}

// an ask sent now stops the reply in flight: the request goes again at once with the ask, the half reply gone
func TestAnAskSentNowStopsTheReplyAndGoesAtOnce(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	asked := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(raw))
		first := len(bodies) == 1
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		if first {
			fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"half a rep\"}}]}\n\n")
			w.(http.Flusher).Flush()
			asked <- struct{}{}
			<-r.Context().Done() // a local server stops generating when the client goes
			return
		}
		fmt.Fprint(w, sse("", "using tabs", "", nil, "stop"))
	}))
	defer server.Close()

	a := New(llm.NewClient(server.URL+"/v1"), nil, "test-model", Options{}, &captureSink{})
	if a.SendNow() {
		t.Error("SendNow stopped something with nothing waiting and nothing running")
	}
	done := make(chan error, 1)
	go func() { done <- a.Ask(context.Background(), "format the file") }()
	<-asked
	a.Steer("use tabs, not spaces")
	if !a.SendNow() {
		t.Fatal("SendNow did not stop the reply in flight")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 || !strings.Contains(bodies[1], "use tabs, not spaces") {
		t.Fatalf("%d requests; the ask did not go in the second", len(bodies))
	}
	for _, m := range a.history {
		if strings.Contains(m.Content, "half a rep") || strings.Contains(m.Content, "cancelled") {
			t.Errorf("the stopped reply left %q in the history", m.Content)
		}
	}
	if last := a.history[len(a.history)-1]; last.Content != "using tabs" {
		t.Errorf("the ask ended on %q, want the answer to the request sent again", last.Content)
	}
}

// an ask typed mid-run steers the job; it does not make the job itself the first thing to go
func TestASteeredAskDoesNotUnprotectTheOriginal(t *testing.T) {
	a := New(nil, nil, "m", Options{}, &captureSink{})
	a.task, a.steered = "the original job", []string{"and mind the tests"}
	a.add(llm.Message{Role: "user", Content: "an ask answered long ago"})
	a.add(llm.Message{Role: "user", Content: a.task})
	for _, id := range []string{"c1", "c2", "c3"} {
		if id == "c2" {
			a.add(llm.Message{Role: "user", Content: a.steered[0]})
		}
		a.add(llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: id, Type: "function",
			Function: llm.FunctionCall{Name: "read_file", Arguments: []byte(`{}`)}}}})
		a.add(llm.Message{Role: "tool", ToolCallID: id, Content: "x"})
	}
	if start, asks := a.compactCut(true); len(asks) != 2 || a.history[asks[0]].Content != a.task || start <= asks[1] {
		t.Errorf("a fold keeps the asks at %v before %d, want both", asks, start)
	}
	for a.dropOldestUnit() != nil {
	}
	left := map[string]bool{}
	for _, m := range a.history {
		left[m.Content] = true
	}
	if !left["the original job"] || !left["and mind the tests"] || left["an ask answered long ago"] {
		t.Errorf("what was left after dropping: %v", left)
	}
}
