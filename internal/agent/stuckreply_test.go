package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// the loop that hung a benchmark run for 600 s: the same few lines, over and over
const loopParagraph = "Let me re-read the file to get the exact text.\n\n" +
	"Wait, I just realized - the read_file output shows something else.\n\n" +
	"OK, I think I need to just re-read the file and use the exact text.\n\n"

func TestALoopingReplyIsCaught(t *testing.T) {
	w := newLineRepeats()
	stuck := false
	// streamed in small pieces, the way a server sends it
	text := strings.Repeat(loopParagraph, stuckLineLimit)
	for i := 0; i < len(text); i += 7 {
		if w.add(text[i:min(i+7, len(text))]) {
			stuck = true
			break
		}
	}
	if !stuck {
		t.Fatal("a paragraph repeated ten times was not caught")
	}
}

func TestHonestTextIsNotCaught(t *testing.T) {
	w := newLineRepeats()
	var b strings.Builder
	// code repeats short lines all the time, and a plan repeats its shape but not its words
	for i := 0; i < 40; i++ {
		b.WriteString("\tif err != nil {\n\t\treturn err\n\t}\n}\n")
		b.WriteString("- step " + strings.Repeat("x", i) + ": read the next file and check its imports\n")
	}
	b.WriteString(strings.Repeat("Let me check the file again.\n", stuckLineLimit-1))
	if w.add(b.String()) {
		t.Error("ordinary text was taken for a loop")
	}
}

// a looping answer is stopped and ends the ask; what it repeated is not kept
func TestALoopingAnswerIsStopped(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("", strings.Repeat(loopParagraph, stuckLineLimit+5), "", nil, "stop")}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 4, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "which port"); err != nil {
		t.Fatal(err)
	}
	if !sink.noticed("kept repeating the same lines") || len(stub.requests) != 1 {
		t.Errorf("%d requests; want one, stopped, and the user told", len(stub.requests))
	}
	for _, m := range a.history {
		if strings.Contains(m.Content, "Let me re-read the file") {
			t.Error("the looping text was kept in the history")
		}
	}
}

// thinking that drafts code repeats lines honestly, and its budget already ends it: it is not stopped
func TestRepeatedLinesInThinkingAreNotALoop(t *testing.T) {
	draft := strings.Repeat("if err != nil { t.Fatalf(\"read: %v\", err) }\n", stuckLineLimit+5)
	stub := &stubServer{scripts: []string{sse(draft, "8443", "", nil, "stop")}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 4, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "which port"); err != nil {
		t.Fatal(err)
	}
	if got := sink.content.String(); got != "8443" || sink.noticed("kept repeating") {
		t.Errorf("answer = %q; the thinking was taken for a loop", got)
	}
}

// an empty reply ends the ask and says so; nothing is sent to make the model go on
func TestAnEmptyReplyEndsTheAsk(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":"a.go"}`}, "tool_calls"),
		sse("", "", "", nil, "stop"),
	}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 5, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "add the field"); err != nil {
		t.Fatal(err)
	}
	if n := len(stub.requests); n != 2 || !sink.noticed("returned no text") {
		t.Fatalf("%d requests, want the empty reply reported and the ask ended", n)
	}
}

// a reply that ends after its thinking is not kept: the request goes again with a note to carry on
func TestAReplyThatOnlyThoughtIsAskedToCarryOnAndNotKept(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("Let me grep the lines.", "", "", nil, "stop"),
		sse("", "done", "", nil, "stop"),
	}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 5, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "add the field"); err != nil {
		t.Fatal(err)
	}
	if n := len(stub.requests); n != 2 || !sink.noticed("stopped after thinking") {
		t.Fatalf("%d requests, want the thinking-only reply followed by the request again", n)
	}
	first, _ := json.Marshal(stub.requests[0]["messages"])
	second, _ := json.Marshal(stub.requests[1]["messages"])
	if prefix := strings.TrimSuffix(string(first), "]"); !strings.HasPrefix(string(second), prefix) {
		t.Errorf("the request sent again does not start with the one that stalled:\n%s\n%s", first, second)
	}
	if !strings.Contains(string(second), "Carry on") || strings.Contains(string(first), "Carry on") {
		t.Errorf("only the request after the stall should carry the note to carry on:\n%s", second)
	}
	for _, m := range a.history {
		if strings.Contains(m.Reasoning, "Let me grep") {
			t.Error("the reply that only thought was kept in the history")
		}
	}
	if sink.noticed("returned no text") || sink.content.String() != "done" {
		t.Errorf("answer = %q; an ask that got its answer reported an empty reply", sink.content.String())
	}
}

// every stall gets its own retries: a stall after a call ran is not refused because an earlier one was retried
func TestAStallAfterACallRanIsAskedAgainToo(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("thinking", "", "", nil, "stop"),
		sse("", "", "read_file", []string{`{"path":"a.go"}`}, "tool_calls"),
		sse("thinking", "", "", nil, "stop"),
		sse("still thinking", "", "", nil, "stop"),
		sse("", "done", "", nil, "stop"),
	}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 10, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "add the field"); err != nil {
		t.Fatal(err)
	}
	if n := len(stub.requests); n != 5 || sink.noticed("returned no text") || sink.content.String() != "done" {
		t.Fatalf("%d requests, answer %q; want every stall asked again and the ask answered", n, sink.content.String())
	}
}

// a stall that keeps happening ends the ask, and the history holds a note instead of a reply that only thought
func TestAReplyThatKeepsOnlyThinkingEndsTheAsk(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("thinking", "", "", nil, "stop"),
		sse("still thinking", "", "", nil, "stop"),
		sse("thinking yet again", "", "", nil, "stop"),
	}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 10, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "add the field"); err != nil {
		t.Fatal(err)
	}
	if n := len(stub.requests); n != 1+thinkingRetries || !sink.noticed("returned no text") {
		t.Fatalf("%d requests, want %d tries and then the ask ended", n, 1+thinkingRetries)
	}
	notes := 0
	for _, m := range a.history {
		if m.Role == "user" && strings.HasPrefix(m.Content, StallMark) {
			notes++
		}
	}
	if notes != 1 {
		t.Errorf("%d notes to carry on in the history, want one for one stall", notes)
	}
	last := a.history[len(a.history)-1]
	if last.Role != "assistant" || last.Reasoning != "" || !strings.Contains(last.Content, "stopped after its thinking") {
		t.Errorf("history ends with %+v; want the note, not the stalled reply", last)
	}
}

// the last round of a limited run is not spent again on a stall
func TestAStallOnTheLastRoundEndsTheAsk(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("thinking", "", "", nil, "stop")}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 1, MaxTokens: 512, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "add the field"); err != nil {
		t.Fatal(err)
	}
	if n := len(stub.requests); n != 1 || !sink.noticed("returned no text") {
		t.Fatalf("%d requests, want the stall on the only round to end the ask", n)
	}
}

// Ask answers nil for what the user already saw; a script asks whether there was an answer
func TestAnAskWithoutAnAnswerSaysSo(t *testing.T) {
	for name, tc := range map[string]struct {
		script string
		cancel bool
		want   error
	}{
		"answered":  {script: sse("", "8443", "", nil, "stop")},
		"no text":   {script: sse("", "", "", nil, "stop"), want: errNoText},
		"repeating": {script: sse("", strings.Repeat(loopParagraph, stuckLineLimit+5), "", nil, "stop"), want: errRepeating},
		"cancelled": {script: sse("", "8443", "", nil, "stop"), cancel: true, want: errCancelled},
	} {
		a, done := newAgent(t, &stubServer{scripts: []string{tc.script}}, Options{CtxSize: 8000}, &captureSink{})
		ctx, cancel := context.WithCancel(context.Background())
		if tc.cancel {
			cancel()
		}
		if err := a.Ask(ctx, "which port"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := a.Unanswered(); got != tc.want {
			t.Errorf("%s: Unanswered = %v, want %v", name, got, tc.want)
		}
		cancel()
		done()
	}
}
