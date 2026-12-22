package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

type stubAnswers struct {
	mu      sync.Mutex
	answers []string
	seen    int
}

func (s *stubAnswers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	s.mu.Lock()
	i := s.seen
	s.seen++
	s.mu.Unlock()
	if i >= len(s.answers) {
		i = len(s.answers) - 1
	}
	fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", s.answers[i])
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitFor waits for the screen to show want, until the test's own -timeout: a busy machine is not a failure.
func waitFor(t *testing.T, screen *lockedBuffer, want string) {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		deadline = time.Now().Add(time.Minute)
	}
	deadline = deadline.Add(-2 * time.Second) // fail here with the screen, not in go test's panic
	for time.Now().Before(deadline) {
		if strings.Contains(stripCodes(screen.String()), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the screen never showed %q:\n%s", want, stripCodes(screen.String()))
}

// TestTwoPromptsInARowBothRun drives the real wiring: keys in, a turn, redraw from its reports

func writeKeys(t *testing.T, keys *os.File, burst string) {
	t.Helper()
	if _, err := keys.WriteString(burst); err != nil {
		t.Fatalf("sending %q: %v", burst, err)
	}
}

// lockedBuffer lets the test read what the screen was given while it is still being written.

type wired struct {
	m    *model
	msgs chan tea.Msg
}

func (w *wired) feed() {
	w.m.Update(wakeMsg{}) // what the run queued is taken now, whether or not the wake has landed yet
	for {
		select {
		case msg := <-w.msgs:
			w.m.Update(msg)
		default:
			return
		}
	}
}

func newWiredModel(t *testing.T, answers ...string) *wired {
	t.Helper()
	server := httptest.NewServer(&stubAnswers{answers: answers})
	t.Cleanup(server.Close)
	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 2, MaxTokens: 64, CtxSize: 8000}, hub)
	m := newModel(context.Background(), a, hub, config.Config{})
	msgs := make(chan tea.Msg, 32)
	hub.send = func(msg tea.Msg) { msgs <- msg }
	return &wired{m: m, msgs: msgs}
}

// feed runs whatever the session reported, the way a running program would.

func TestTheHubHandsTheScreenWhatARunReported(t *testing.T) {
	hub := NewHub()
	got := make(chan agent.Event, 4)
	hub.send = func(tea.Msg) { // the screen, woken: it takes what waits
		for _, msg := range hub.take() {
			if m, ok := msg.(eventMsg); ok {
				got <- m.ev
			}
		}
	}

	hub.Emit(agent.Event{Kind: agent.ToolEnd, Tool: "read_file", Text: "3 lines"})
	select {
	case ev := <-got:
		if ev.Tool != "read_file" {
			t.Errorf("the screen was handed another event: %v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the run never reached the screen")
	}
}

// stubAnswers answers each request with its own text, the way a server would.

// the wheel must arrive as its own event, so pointer reporting is taken while the screen runs and
// every mode is off before drawing and on the way out
func TestARunTakesTheWheelAndLeavesThePointerOff(t *testing.T) {
	server := httptest.NewServer(&stubAnswers{answers: []string{"answer one"}})
	defer server.Close()

	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 2, MaxTokens: 64, CtxSize: 8000}, hub)
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	defer in.Close()
	screen := &lockedBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), a, hub, config.Config{}, screen, false, tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(100, 30))
	}()

	writeKeys(t, keys, "/exit\r")
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the session ended with an error: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the session did not end")
	}

	raw := screen.String()
	// without these the terminal turns the wheel into arrow keys, which belong to the prompt box
	for _, on := range []string{"?1002h", "?1006h"} {
		if !strings.Contains(raw, on) {
			t.Errorf("the run did not report the wheel (%s is missing), so it arrives as arrow keys", on)
		}
	}
	// cell motion, not all motion: a terminal that reports every move would flood the program
	if strings.Contains(raw, "?1003h") {
		t.Error("the run asked for every mouse move, not only the wheel and the buttons")
	}
	for _, off := range []string{"?9l", "?1000l", "?1002l", "?1003l", "?1006l", "?1015l", "?1005l", "[>4m", "[<1u"} {
		if strings.Count(raw, off) < 2 {
			t.Errorf("%s is switched off %d times; once before drawing and once on the way out are needed", off, strings.Count(raw, off))
		}
	}
}

// a stray pointer report is read as a report and dropped, never as keystrokes into the box
func TestPointerBytesSentToTheProgramReachNothing(t *testing.T) {
	server := httptest.NewServer(&stubAnswers{answers: []string{"answer one"}})
	defer server.Close()

	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 2, MaxTokens: 64, CtxSize: 8000}, hub)
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	defer in.Close()
	screen := &lockedBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), a, hub, config.Config{}, screen, false, tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(100, 30))
	}()

	for _, burst := range []string{
		"\x1b[<64;20;8M", // SGR wheel up (mode 1000 with 1006)
		"\x1b[<64;20;8m", // its release
		"\x1b[M`\x34(",   // the older X10 form of the same notch
	} {
		writeKeys(t, keys, burst)
	}
	writeKeys(t, keys, "/exit\r")
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the session ended with an error: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the session did not end")
	}

	view := stripCodes(screen.String())
	for _, fragment := range []string{"<64;", "64;20;8", "`4("} {
		if strings.Contains(view, fragment) {
			t.Errorf("part of a pointer report was drawn as text: %q\n%s", fragment, view)
		}
	}
}

func TestARunStopsWhenItsContextIsCancelled(t *testing.T) {
	hub := NewHub()
	a := agent.New(nil, nil, "m", agent.Options{}, hub)
	ctx, cancel := context.WithCancel(context.Background())
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	screen := &lockedBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, a, hub, config.Config{}, screen, false,
			tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(80, 24))
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		keys.Close()
		in.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
		t.Fatal("cancelling the run context did not stop the screen")
	}
}

func TestTwoPromptsInARowBothRun(t *testing.T) {
	server := httptest.NewServer(&stubAnswers{answers: []string{"answer one", "answer two"}})
	defer server.Close()

	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 2, MaxTokens: 64, CtxSize: 8000}, hub)
	// the program reads keys from a descriptor, so an os pipe paces it the way a terminal does
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	defer in.Close()
	screen := &lockedBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), a, hub, config.Config{}, screen, false, tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(100, 30))
	}()

	writeKeys(t, keys, "first\r")
	waitFor(t, screen, "answer one")
	writeKeys(t, keys, "second\r")
	waitFor(t, screen, "answer two")

	writeKeys(t, keys, "/exit\r")
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the session ended with an error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the session would not exit")
	}
}

// the newline chords as the terminal sends them start a new line, and a plain return still sends
func TestTheNewlineChordsArriveAsTheTerminalSendsThem(t *testing.T) {
	server := httptest.NewServer(&stubAnswers{answers: []string{"answer one", "answer two"}})
	defer server.Close()
	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 2, MaxTokens: 64, CtxSize: 8000}, hub)
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	defer in.Close()
	screen := &lockedBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), a, hub, config.Config{}, screen, false, tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(100, 30))
	}()

	chords := []struct{ name, bytes, answer string }{
		{"kitty shift+enter", "\x1b[13;2u", "answer one"},
		{"ctrl+j", "\n", "answer two"},
	}
	for _, c := range chords {
		writeKeys(t, keys, "top"+c.bytes+"bottom\r")
		waitFor(t, screen, c.answer)
	}
	var asked []string
	for _, m := range a.Conversation() {
		if m.Role == "user" {
			text, _ := session.SplitEnvironment(m.Content)
			asked = append(asked, text)
		}
	}
	if len(asked) != len(chords) {
		t.Fatalf("%d prompts were sent, want one per return: %q", len(asked), asked)
	}
	for i, c := range chords {
		if asked[i] != "top\nbottom" {
			t.Errorf("%s sent %q; want the chord to be a newline and the return to send", c.name, asked[i])
		}
	}
	writeKeys(t, keys, "/exit\r")
	if err := <-done; err != nil {
		t.Errorf("the session ended with an error: %v", err)
	}
}

// stubPaused holds its first reply open, so the test types into a provably running turn
type stubPaused struct {
	mu       sync.Mutex
	release  chan struct{}
	requests []map[string]any
}

func (s *stubPaused) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		panic(fmt.Sprintf("the server got an unmarshalable request: %v", err))
	}
	s.mu.Lock()
	first := len(s.requests) == 0
	s.requests = append(s.requests, req)
	s.mu.Unlock()

	w.Header().Set("Content-Type", "text/event-stream")
	if first {
		<-s.release
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1",`+
			`"function":{"name":"read_file","arguments":"{}"}}]}}],"finish_reason":"tool_calls"}`+"\n\ndata: [DONE]\n\n")
		return
	}
	fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"answered while you waited"},`+
		`"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
}

func (s *stubPaused) asked() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *stubPaused) carries(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, req := range s.requests[1:] { // the ask cannot be in the request that was already open
		for _, raw := range req["messages"].([]any) {
			if m := raw.(map[string]any); m["role"] == "user" && strings.Contains(fmt.Sprint(m["content"]), text) {
				return true
			}
		}
	}
	return false
}

// an ask typed into a running turn reaches the model inside it, not after the turn ends
func TestAnAskTypedMidRunReachesTheModelInThatRun(t *testing.T) {
	stub := &stubPaused{release: make(chan struct{})}
	server := httptest.NewServer(stub)
	defer server.Close()

	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 3, MaxTokens: 64, CtxSize: 8000}, hub)
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	defer in.Close()
	screen := &lockedBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), a, hub, config.Config{}, screen, false, tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(100, 30))
	}()

	writeKeys(t, keys, "count the files\r")
	for stub.asked() == 0 { // the turn is open: its first reply has not been sent yet
		time.Sleep(10 * time.Millisecond)
	}
	writeKeys(t, keys, "and the tests too\r")
	waitFor(t, screen, "waits for the next round-trip") // the ask is in, and the turn is still open
	close(stub.release)

	waitFor(t, screen, "answered while you waited")
	if !stub.carries("and the tests too") {
		t.Errorf("no later request carried the ask typed mid-turn:\n%s", stripCodes(screen.String()))
	}
	if !strings.Contains(stripCodes(screen.String()), "and the tests too") {
		t.Errorf("the ask typed mid-turn was never drawn:\n%s", stripCodes(screen.String()))
	}

	writeKeys(t, keys, "/exit\r")
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the session ended with an error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the session would not exit")
	}
}

// enter on an empty box sends what waits at once: the reply in flight stops rather than finishing first
func TestEnterOnAnEmptyBoxSendsAWaitingAskNow(t *testing.T) {
	sendsNow(t, func(keys *os.File, screen *lockedBuffer) {
		writeKeys(t, keys, "and the tests too\r")
		waitFor(t, screen, "enter sends now")
		writeKeys(t, keys, "\r") // the first reply is still held: only sending now gets past it
	})
}

// ctrl+enter does both in one press, as either kind of terminal reports it
func TestCtrlEnterSendsAnAskNow(t *testing.T) {
	for _, chord := range []string{"\x1b[13;5u", "\x1b[27;5;13~"} {
		sendsNow(t, func(keys *os.File, _ *lockedBuffer) { writeKeys(t, keys, "and the tests too"+chord) })
	}
}

// sendsNow holds a first reply open and checks that what typed does gets an ask past it
func sendsNow(t *testing.T, typed func(keys *os.File, screen *lockedBuffer)) {
	t.Helper()
	stub := &stubPaused{release: make(chan struct{})}
	server := httptest.NewServer(stub)
	defer server.Close()
	defer close(stub.release) // the stopped first reply's handler is let go before the server closes

	hub := NewHub()
	a := agent.New(llm.NewClient(server.URL+"/v1"), tools.NewRegistry(), "test-model",
		agent.Options{MaxTurns: 3, MaxTokens: 64, CtxSize: 8000}, hub)
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	defer in.Close()
	screen := &lockedBuffer{}

	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), a, hub, config.Config{}, screen, false, tea.WithInput(in), tea.WithOutput(screen), tea.WithWindowSize(100, 30))
	}()

	writeKeys(t, keys, "count the files\r")
	for stub.asked() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	typed(keys, screen)
	waitFor(t, screen, "answered while you waited")
	if !strings.Contains(stripCodes(screen.String()), "stopped the reply to send what you typed now") || !stub.carries("and the tests too") {
		t.Errorf("the waiting ask was not sent at once:\n%s", stripCodes(screen.String()))
	}

	writeKeys(t, keys, "/exit\r")
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the session ended with an error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the session would not exit")
	}
}
