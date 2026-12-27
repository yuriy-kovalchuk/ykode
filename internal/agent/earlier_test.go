package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

func lookEarlier(t *testing.T, a *Agent, args string) string {
	t.Helper()
	tool, offered := a.tools.Get(earlierTool)
	if !offered {
		t.Fatal("read_earlier is not offered")
	}
	got, err := tool.Run(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// foldedRun reads three files with a thought before the first, then folds
func foldedRun(t *testing.T, dir string, opts Options) (*Agent, func()) {
	t.Helper()
	read := func(thought, name string) string {
		writeLines(t, dir, name, 20)
		return sse(thought, "", "read_file", []string{`{"path":"` + name + `"}`}, "tool_calls")
	}
	stub := &stubServer{scripts: []string{
		read("the zebra cache is stale because nobody clears it", "a.txt"), read("", "b.txt"), read("", "c.txt"),
		sse("", "all read", "", nil, "stop"),
		sse("", "## Goal\nread the files", "", nil, "stop"),
	}}
	opts.MaxTurns, opts.MaxTokens, opts.CtxSize = 6, 64, 40000
	a, done := newAgentIn(t, stub, opts, &captureSink{}, dir)
	if err := a.Ask(context.Background(), "read them all"); err != nil {
		t.Fatal(err)
	}
	if got := lookEarlier(t, a, `{}`); !strings.Contains(got, "nothing earlier is saved") {
		t.Errorf("before a fold a look back found %q", got)
	}
	if a.Compact(context.Background()) <= 0 {
		t.Fatal("nothing was folded")
	}
	return a, done
}

func TestThinkingAFoldReplacedCanStillBeRead(t *testing.T) {
	dir := t.TempDir()
	saved := session.New(dir, "s20260101-120000", dir)
	a, done := foldedRun(t, dir, Options{Session: saved})
	defer done()

	if !strings.Contains(a.history[1].Content, "can still be read with read_earlier") {
		t.Errorf("the summary does not say where the rest is:\n%s", a.history[1].Content)
	}
	if text, folded := recapOf(a.history[1]); !folded || strings.Contains(text, "read_earlier") {
		t.Errorf("the note was read back as part of the summary: %q", text)
	}
	if got := lookEarlier(t, a, `{"search":"zebra"}`); !strings.Contains(got, "thought: the zebra cache is stale") {
		t.Errorf("the thought is lost: %q", got)
	}
	if got := lookEarlier(t, a, `{"search":"a.txt carrying"}`); !strings.Contains(got, "result: ") {
		t.Errorf("the result is lost: %q", got)
	}

	// a resume reads the same past, and a reset has none
	back, err := session.Load(filepath.Join(dir, "s20260101-120000.jsonl"), dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed, closeIt := newAgentIn(t, &stubServer{}, Options{Session: session.New(dir, "s20260101-120000", dir)}, &captureSink{}, dir)
	defer closeIt()
	resumed.Resume(back)
	if got := lookEarlier(t, resumed, `{"search":"zebra"}`); !strings.Contains(got, "thought: ") {
		t.Errorf("a resumed run cannot look back: %q", got)
	}
	a.Reset()
	if got := lookEarlier(t, a, `{"search":"zebra"}`); strings.Contains(got, "thought: ") {
		t.Errorf("a reset conversation still reads what it forgot: %q", got)
	}
}

func TestASummaryPromisesNoLookBackItCannotKeep(t *testing.T) {
	dir := t.TempDir()
	a, done := foldedRun(t, dir, Options{})
	defer done()
	if strings.Contains(a.history[1].Content, "read_earlier") {
		t.Error("nothing is saved, and the summary still points at read_earlier")
	}
	off, closeIt := newAgentIn(t, &stubServer{}, Options{Session: session.New(dir, "s20260101-120000", dir),
		Disabled: []string{earlierTool}}, &captureSink{}, dir)
	defer closeIt()
	if off.earlierBlock() != "" {
		t.Error("the tool is off, and a summary would still point at it")
	}
}

// a server may give every reply's call the same id, so a look back must not hide a later result
func TestALookBackIsNoPartOfTheRecord(t *testing.T) {
	calls := func(name string) llm.Message {
		return llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "c1",
			Function: llm.FunctionCall{Name: name, Arguments: json.RawMessage(`{}`)}}}}
	}
	result := func(text string) llm.Message { return llm.Message{Role: "tool", ToolCallID: "c1", Content: text} }
	var past []session.Past
	for _, m := range []llm.Message{calls(earlierTool), result("a repeat"), calls("read_file"), result("a file")} {
		past = append(past, session.Past{Message: m, Gone: true})
	}
	got := entriesOf(past)
	if len(got) != 2 || got[0].Text != "read_file {}" || got[1].Text != "a file" || got[1].Number != 2 {
		t.Errorf("entries = %+v", got)
	}
}
