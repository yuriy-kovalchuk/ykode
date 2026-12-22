package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/cli"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// only the screen is offered ask_user: a -p run would stall on a question nobody can answer
func TestOnlyTheScreenIsAsked(t *testing.T) {
	offered := func(sink agent.Sink) bool {
		_, canAnswer := sink.(agent.Asker)
		return canAnswer
	}
	if !offered(NewFrontEnd(config.Config{TUI: true}).View) {
		t.Error("the full-screen session was not offered the question")
	}
	if offered(NewFrontEnd(config.Config{Prompt: "task"}).View) {
		t.Error("a -p run was offered a question nobody can answer")
	}
	if offered(NewFrontEnd(config.Config{Prompt: "task", JSON: true}).View) {
		t.Error("a JSON run was offered a question nobody can answer")
	}
}

func TestJSONOneShotWritesOnlyTheResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	var out bytes.Buffer
	view := cli.NewJSONView(&out, io.Discard)
	root := t.TempDir()
	a := agent.New(llm.NewClient(srv.URL+"/v1"), tools.NewRegistry(), "m", agent.Options{
		Root: root, CtxSize: 8000, MaxTurns: 1,
	}, view)
	cfg := config.Config{Prompt: "task", Session: "s20260101-120000", JSON: true}
	if err := answerOnceJSON(a, cfg, view); err != nil {
		t.Fatal(err)
	}
	var result cli.JSONResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("stdout is not one JSON object: %q: %v", out.String(), err)
	}
	if result.Answer != "hello" || result.SessionID != cfg.Session || result.Model != "m" || result.Root != root {
		t.Errorf("unexpected JSON result: %+v", result)
	}
}

// a script reads the exit code, so a run stopped before its answer must not end as a success
func TestAOneShotWithoutAnAnswerFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	var out bytes.Buffer
	view := cli.NewJSONView(&out, io.Discard)
	a := agent.New(llm.NewClient(srv.URL+"/v1"), tools.NewRegistry(), "m", agent.Options{Root: t.TempDir(), CtxSize: 8000}, view)
	if err := answerOnceJSON(a, config.Config{Prompt: "task", JSON: true}, view); err == nil || out.Len() > 0 {
		t.Errorf("err = %v, stdout = %q; want a failure and no result", err, out.String())
	}
}
