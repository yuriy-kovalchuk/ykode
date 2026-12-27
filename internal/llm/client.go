// Package llm talks to an OpenAI-compatible chat-completions server over plain net/http.
package llm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// streamIdleTimeout bounds the gap between events: only a stream that stops producing at all counts as dead
	streamIdleTimeout = 2 * time.Minute
	// firstByteWait bounds the wait for a server to start answering, which a rewritten prompt makes longer
	firstByteWait = 10 * time.Minute

	// maxResponseBytes is what one answer may cost, a body whole or a single stream line holding a whole message
	maxResponseBytes  = 8 << 20 // refuse a runaway server
	maxErrorBodyBytes = 2048    // how much of an error body to keep: radiance names the words it takes at the end
	maxErrorQuote     = 512     // how much of it an error message quotes
)

// Client is a stateless caller of one server.
type Client struct {
	baseURL string
	http    *http.Client
	Idle    time.Duration // longest silence a stream may keep before it counts as dead
	opening time.Duration // how long the server may take to send its first byte

	// Session names this conversation on every request, so a proxy can keep it on its prompt-cache slot
	Session string
	// APIKey is the optional bearer token resolved from user credentials or the environment.
	APIKey string
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		// no whole-request timeout: a long generation is fine, silence is not
		http:    &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()},
		Idle:    streamIdleTimeout,
		opening: firstByteWait,
	}
}

// WaitThrough sets the silence a stream may keep, and lengthens the opening wait when that is longer
func (c *Client) WaitThrough(silence time.Duration) {
	c.Idle, c.opening = silence, max(firstByteWait, silence)
}

func (c *Client) newRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	if c.Session != "" {
		req.Header.Set("X-Session-Id", c.Session)
	}
	return req, nil
}

// idleWatchdog cancels a stream that goes quiet, without capping how long it may take overall.
type idleWatchdog struct {
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
	idle   time.Duration
	// started is written only by the reading goroutine and read after it returns, so it needs no lock
	started bool
}

func newIdleWatchdog(ctx context.Context, opening, idle time.Duration) *idleWatchdog {
	w := &idleWatchdog{idle: idle}
	w.ctx, w.cancel = context.WithCancel(ctx)
	w.timer = time.AfterFunc(opening, w.cancel)
	return w
}

func (w *idleWatchdog) stop() { w.timer.Stop(); w.cancel() }

func (w *idleWatchdog) wrap(r io.Reader) io.Reader { return &pokeReader{r: r, w: w} }

type pokeReader struct {
	r io.Reader
	w *idleWatchdog
}

func (p *pokeReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		p.w.started = true
		p.w.timer.Reset(p.w.idle)
	}
	return n, err
}

// Models lists the served models and their context size, which llama.cpp reports in meta.n_ctx or status.args.
func (c *Client) Models(ctx context.Context) ([]ModelInfo, error) {
	req, err := c.newRequest(ctx, http.MethodGet, c.baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp)
	}
	var payload modelsResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode /models: %w", err)
	}
	var models []ModelInfo
	for _, m := range payload.Data {
		if m.ID == "" {
			continue
		}
		info := ModelInfo{ID: m.ID, CtxSize: m.Meta.CtxSize}
		if info.CtxSize == 0 {
			info.CtxSize, _ = flagValue(m.Status.Args, "--ctx-size", "-c")
		}
		if info.CtxSize == 0 {
			// what the server runs with comes first; an input-specific limit is safer than total model length
			info.CtxSize = cmp.Or(m.MaxInputTokens, m.ContextLength, m.MaxContextLength, m.MaxModelLen)
		}
		// a server that thought about what it feeds the model says so; llama.cpp says only that it has a projector
		info.Vision = takesImages(m.Meta.InputModality) || takesImages(m.Architecture.InputModality) ||
			hasFlag(m.Status.Args, "--mmproj") || (m.Capabilities != nil && m.Capabilities.Image)
		models = append(models, info)
	}
	if len(models) == 0 {
		return nil, errors.New("server answered /models with no models")
	}
	// /props describes the one model loaded, so on a router listing several it would describe the wrong one
	if len(models) == 1 {
		if props, err := c.props(ctx); err == nil {
			models[0] = props.fill(models[0])
		}
	}
	return models, nil
}

// SlotCount is how many slots llama.cpp shares its window between; 0 when the server does not say
func (c *Client) SlotCount(ctx context.Context) int {
	props, err := c.props(ctx)
	if err != nil {
		return 0
	}
	return props.Slots
}

// SaveSlot asks llama.cpp to write a slot's cache to a file of its own, under its --slot-save-path
func (c *Client) SaveSlot(ctx context.Context, slot int, name string) error {
	return c.slotAction(ctx, slot, "save", name)
}

// RestoreSlot loads a cache SaveSlot wrote back into a slot, so the next request reads only what is new
func (c *Client) RestoreSlot(ctx context.Context, slot int, name string) error {
	return c.slotAction(ctx, slot, "restore", name)
}

func (c *Client) slotAction(ctx context.Context, slot int, action, name string) error {
	body, err := json.Marshal(map[string]string{"filename": name})
	if err != nil {
		return err
	}
	url := fmt.Sprintf("%s/slots/%d?action=%s", c.serverRoot(), slot, action)
	req, err := c.newRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp)
	}
	return nil
}

// serverRoot is where llama.cpp's own endpoints live: the OpenAI ones sit under /v1, these do not
func (c *Client) serverRoot() string { return strings.TrimSuffix(c.baseURL, "/v1") }

// props reads llama.cpp's /props, which knows the slot's real window where /models gives none or the trained one
func (c *Client) props(ctx context.Context) (serverProps, error) {
	var props serverProps
	req, err := c.newRequest(ctx, http.MethodGet, c.serverRoot()+"/props", nil)
	if err != nil {
		return props, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return props, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return props, statusError(resp)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&props)
	return props, err
}

// ChatStream streams a turn; onDelta sees each reasoning and answer fragment as it arrives.
func (c *Client) ChatStream(ctx context.Context, body ChatRequest, onDelta func(Delta)) (Turn, error) {
	var empty Turn
	body.Stream = true
	body.StreamOptions = &StreamOptions{IncludeUsage: true}
	payload, err := json.Marshal(body) // MarshalJSON is what puts the conversation in the shape the API takes
	if err != nil {
		return empty, fmt.Errorf("encode request: %w", err)
	}
	watchdog := newIdleWatchdog(ctx, c.opening, c.Idle)
	defer watchdog.stop()
	// a wait that ran out cancels the request, so the bare error says cancelled when nobody did
	explain := func(err error) error {
		if ctx.Err() != nil || watchdog.ctx.Err() == nil {
			return err
		}
		wait := c.opening
		if watchdog.started {
			wait = c.Idle
		}
		return fmt.Errorf("server sent nothing for %s: the model may still be loading, or the connection died", wait)
	}

	resp, err := c.postChat(watchdog.ctx, payload)
	if err != nil {
		return empty, explain(err)
	}
	defer func() { _ = resp.Body.Close() }()

	acc := newStreamAccumulator()
	if err := readSSE(watchdog.wrap(resp.Body), acc, onDelta); err != nil {
		return empty, explain(err)
	}
	return acc.turn(), nil
}

// chatAttempts is how often one turn is sent: once, plus once more for a failure that could pass later.
const chatAttempts = 2

// retryWait separates a retry from the failure that caused it.
const retryWait = 500 * time.Millisecond

// postChat rejects any response that is not an event stream, so the rest handles one shape.
func (c *Client) postChat(ctx context.Context, payload []byte) (*http.Response, error) {
	var firstErr error
	for attempt := 1; ; attempt++ {
		resp, err := c.sendChat(ctx, payload)
		if err == nil {
			return resp, nil
		}
		if attempt == chatAttempts || !couldPassLater(err) {
			if attempt > 1 && firstErr != nil {
				// the first failure usually explains itself, where the second reads as a bare timeout
				return nil, fmt.Errorf("%w (after a first failure: %v)", err, firstErr)
			}
			return nil, err
		}
		firstErr = err
		select {
		case <-time.After(retryWait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *Client) sendChat(ctx context.Context, payload []byte) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer func() { _ = resp.Body.Close() }()
		return nil, statusError(resp)
	}
	// a proxy may answer a streaming request with one JSON body, which as SSE looks like an empty reply
	if ct := resp.Header.Get("Content-Type"); strings.HasPrefix(ct, "application/json") {
		defer func() { _ = resp.Body.Close() }()
		return nil, notStreamed{contentType: ct, body: quotedBody(resp)}
	}
	return resp, nil
}

// notStreamed is a whole answer in place of a stream: asking again would generate it all a second time
type notStreamed struct{ contentType, body string }

func (n notStreamed) Error() string {
	return fmt.Sprintf("server answered %s instead of an event stream: %s", n.contentType, preview(n.body))
}

// chatFailure is an HTTP status plus the body the server explained it with.
type chatFailure struct {
	status string
	code   int
	detail string
}

func (f chatFailure) Error() string {
	msg := "HTTP " + f.status
	if f.detail != "" {
		msg += ": " + cutBytes(f.detail, maxErrorQuote)
	}
	if modelIsLoading(f.detail) {
		msg += " (a router like this one loads models on demand, so the model may still be starting)"
	}
	return msg
}

// overflowWords is how servers say a request was bigger than the model's window.
var overflowWords = regexp.MustCompile(`(?i)(exceeds? the (available )?context|context (size|length|window)|maximum context|too many tokens|prompt is too long|n_ctx)`)

// IsOverflow says a request did not fit the window, so the run can make room and ask again
func IsOverflow(err error) bool {
	var failure chatFailure
	if !errors.As(err, &failure) {
		return false
	}
	return (failure.code == http.StatusBadRequest || failure.code == http.StatusRequestEntityTooLarge) && overflowWords.MatchString(failure.detail)
}

// RejectedEffort says the server refused the reasoning_effort word, with the words it named instead if any
func RejectedEffort(err error) (supported []string, rejected bool) {
	var failure chatFailure
	if !errors.As(err, &failure) || failure.code < 400 || !strings.Contains(failure.detail, "reasoning_effort") {
		return nil, false
	}
	var body struct {
		Error struct {
			Supported []string `json:"supported"`
		} `json:"error"`
	}
	// radiance lists the words in error.supported; llama.cpp says only that the template refused it
	if json.Unmarshal([]byte(failure.detail), &body) == nil {
		supported = body.Error.Supported
	}
	return supported, true
}

// statedTokens is where a server names the size of the request it refused, next to the size it has
var statedTokens = regexp.MustCompile(`(?i)(?:resulted in|messages? (?:are|total)|prompt(?: of| is)?|total(?: of| is)?|used|with)\s+(\d{2,9})\s+tokens`)

// StatedPromptTokens is the size a server said the overflowing request was, or 0 when it did not say
func StatedPromptTokens(err error) int {
	var failure chatFailure
	if !errors.As(err, &failure) {
		return 0
	}
	match := statedTokens.FindStringSubmatch(failure.detail)
	if len(match) < 2 {
		return 0
	}
	n, err := strconv.Atoi(match[1])
	if err != nil || n <= 0 || n > 100_000_000 {
		return 0 // a number this big is not a token count
	}
	return n
}

// couldPassLater reports a failure where asking again is worth the wait.
func couldPassLater(err error) bool {
	var whole notStreamed
	if errors.As(err, &whole) {
		return modelIsLoading(whole.body)
	}
	var failure chatFailure
	if !errors.As(err, &failure) {
		// a refused or dropped connection: the server may be restarting or swapping a model out
		return true
	}
	switch failure.code {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, http.StatusTooManyRequests:
		return true
	}
	return modelIsLoading(failure.detail)
}

// loadingWords is how servers say a model is not in memory yet.
var loadingWords = regexp.MustCompile(`(?i)(model is loading|loading model|not loaded|no model|server is (busy|starting)|overloaded|temporarily unavailable|no healthy upstream)`)

func modelIsLoading(detail string) bool { return loadingWords.MatchString(detail) }

// statusError quotes the beginning of an error response body.
func statusError(resp *http.Response) error {
	return chatFailure{status: resp.Status, code: resp.StatusCode, detail: quotedBody(resp)}
}

// quotedBody reads the beginning of a response body that is about to be dropped.
func quotedBody(resp *http.Response) string {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	return strings.TrimSpace(string(body))
}
