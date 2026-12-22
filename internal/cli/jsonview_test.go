package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

func TestJSONViewWritesOneResultAfterCollectingEvents(t *testing.T) {
	var out bytes.Buffer
	view := NewJSONView(&out, io.Discard)
	view.Emit(agent.Event{Kind: agent.Thinking, Text: "not part of the answer"})
	view.Emit(agent.Event{Kind: agent.Answer, Text: "hel"})
	view.Emit(agent.Event{Kind: agent.Answer, Text: "lo"})
	view.Emit(agent.Event{Kind: agent.TurnEnd, Stats: agent.Stats{
		PromptTokens: 10, CachedTokens: 2, OutputTokens: 3, FinishReason: "stop",
	}})
	view.Emit(agent.Event{Kind: agent.Answer, Text: "next"})
	view.Emit(agent.Event{Kind: agent.TurnEnd, Stats: agent.Stats{
		PromptTokens: 20, CachedTokens: 4, OutputTokens: 5, FinishReason: "length",
	}})
	if out.Len() != 0 {
		t.Fatalf("events wrote before the result was requested: %q", out.String())
	}
	if err := view.WriteResult(JSONResult{SessionID: "s1", Model: "m", Root: "/project"}); err != nil {
		t.Fatal(err)
	}
	var result JSONResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("output is not exactly one JSON object: %q: %v", out.String(), err)
	}
	if result.Answer != "hello\nnext" || result.SessionID != "s1" || result.Model != "m" || result.Root != "/project" {
		t.Errorf("unexpected JSON result: %+v", result)
	}
	if result.Usage.Turns != 2 || result.Usage.PromptTokens != 30 || result.Usage.CachedTokens != 6 || result.Usage.OutputTokens != 8 || result.Usage.FinishReason != "length" {
		t.Errorf("unexpected usage: %+v", result.Usage)
	}
}

func TestJSONViewClearResetsTheCollectedAnswer(t *testing.T) {
	var out bytes.Buffer
	view := NewJSONView(&out, io.Discard)
	view.Emit(agent.Event{Kind: agent.Answer, Text: "old"})
	view.Emit(agent.Event{Kind: agent.Cleared})
	view.Emit(agent.Event{Kind: agent.Answer, Text: "new"})
	if err := view.WriteResult(JSONResult{}); err != nil {
		t.Fatal(err)
	}
	var result JSONResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Answer != "new" {
		t.Errorf("answer after clear = %q, want new", result.Answer)
	}
}

type jsonFailWriter struct{}

func (jsonFailWriter) Write([]byte) (int, error) {
	return 0, errors.New("stream closed")
}

func TestJSONViewReportsAWriteFailure(t *testing.T) {
	view := NewJSONView(jsonFailWriter{}, io.Discard)
	if err := view.WriteResult(JSONResult{}); err == nil || !strings.Contains(err.Error(), "stream closed") {
		t.Fatalf("write failure was lost: %v", err)
	}
}

func TestJSONViewKeepsDiagnosticsOnTheLogStream(t *testing.T) {
	var out, log bytes.Buffer
	view := NewJSONView(&out, &log)
	view.Emit(agent.Event{Kind: agent.Notice, Text: "session write failed"})
	view.Emit(agent.Event{Kind: agent.ToolFail, Tool: "read_file", Text: "missing"})
	if err := view.WriteResult(JSONResult{}); err != nil {
		t.Fatal(err)
	}
	var result JSONResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "session write failed") || !strings.Contains(log.String(), "read_file: missing") {
		t.Errorf("diagnostics did not reach stderr: %q", log.String())
	}
	if strings.Contains(out.String(), "session write failed") || strings.Contains(out.String(), "read_file") {
		t.Errorf("diagnostics contaminated JSON stdout: %q", out.String())
	}
}

func TestJSONViewReportsDiagnosticWriteFailure(t *testing.T) {
	view := NewJSONView(io.Discard, jsonFailWriter{})
	view.Emit(agent.Event{Kind: agent.Notice, Text: "failed to save"})
	if err := view.WriteResult(JSONResult{}); err == nil || !strings.Contains(err.Error(), "write diagnostic") {
		t.Fatalf("diagnostic write failure was lost: %v", err)
	}
}

func TestTheFinishReasonIsTheLastTurnsOwn(t *testing.T) {
	var out bytes.Buffer
	view := NewJSONView(&out, io.Discard)
	view.Emit(agent.Event{Kind: agent.TurnEnd, Stats: agent.Stats{FinishReason: "tool_calls"}})
	view.Emit(agent.Event{Kind: agent.TurnEnd})
	if err := view.WriteResult(JSONResult{}); err != nil || strings.Contains(out.String(), "tool_calls") {
		t.Errorf("result %s, err %v", out.String(), err)
	}
}
