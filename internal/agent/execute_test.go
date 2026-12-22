package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

func TestTruncatedToolCallIsNotRun(t *testing.T) {
	// The arguments stop mid-string: running this would send broken JSON.
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":`}, "length"),
		sse("", "recovered", "", nil, "stop"),
	}}
	a, done := newAgent(t, stub, Options{MaxTurns: 3, MaxTokens: 512}, &captureSink{})
	defer done()

	if err := a.Ask(context.Background(), "read it"); err != nil {
		t.Fatal(err)
	}
	if len(stub.requests) != 2 {
		t.Fatalf("requests = %d, want the truncated turn and the answer", len(stub.requests))
	}
	next := stub.requests[1]["messages"].([]any)
	last := next[len(next)-1].(map[string]any)
	if last["role"] != "tool" || !strings.Contains(fmt.Sprint(last["content"]), "cut off") {
		t.Fatalf("the cut call was not answered with why it did not run: %v", last)
	}
}

// a path outside the project never reaches a question: the tool refuses it and the model reads why
func TestAPathOutsideTheRootIsRefusedWithoutBeingAsked(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "outside.txt"), []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":"../outside.txt"}`}, "tool_calls"),
		sse("", "fine", "", nil, "stop"),
	}}
	server := httptest.NewServer(stub)
	defer server.Close()
	root, err := os.OpenRoot(project)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	sink := &captureSink{}
	a := New(llm.NewClient(server.URL+"/v1"),
		tools.NewRegistry(tools.NewReadFile(root, project)), "test-model",
		Options{MaxTurns: 3, MaxTokens: 512}, sink)

	if err := a.Ask(context.Background(), "read the file above the root"); err != nil {
		t.Fatal(err)
	}
	if reply := toolReply(t, stub.lastRequest(t)); !strings.Contains(reply, "outside the project root") {
		t.Fatalf("tool result = %q, want it to say the path is outside the root", reply)
	}
	if len(stub.requests) != 2 {
		t.Errorf("requests = %d, want the refused call and then the answer", len(stub.requests))
	}
}

func TestARequestAfterACutOffTurnDoesNotEndWithAnAssistantLine(t *testing.T) {
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":`}, "length"),
		sse("", "recovered", "", nil, "stop"),
	}}
	a, done := newAgent(t, stub, Options{MaxTurns: 3, MaxTokens: 512}, &captureSink{})
	defer done()

	if err := a.Ask(context.Background(), "read it"); err != nil {
		t.Fatal(err)
	}
	if len(stub.requests) != 2 {
		t.Fatalf("requests = %d, want the cut-off turn and the retry", len(stub.requests))
	}
	messages := stub.requests[1]["messages"].([]any)
	last := messages[len(messages)-1].(map[string]any)
	if last["role"] == "assistant" {
		t.Errorf("the retry request ends with role %v: a server sees that as its own unfinished reply and continues it\n%v",
			last["role"], last["content"])
	}
	if !strings.Contains(fmt.Sprint(last["content"]), "cut off") {
		t.Errorf("the retry request does not end with the notice:\n%v", last["content"])
	}
}

// exec_command starts in the project root, so a cd into it is dropped; a cd anywhere else is kept
func TestACDIntoTheProjectRootIsDropped(t *testing.T) {
	const root = "/work/proj"
	for in, want := range map[string]string{
		"cd /work/proj && go test ./...":  "go test ./...",
		"cd /work/proj; ls -la":           "ls -la",
		`cd "/work/proj" && make build`:   "make build",
		"cd '/work/proj/' && make":        "make",
		"cd . && ls":                      "ls",
		"cd /work/proj && cd sub && ls":   "cd sub && ls", // the second cd is the command's own
		"cd /work/other && ls":            "cd /work/other && ls",
		"cd sub && ls":                    "cd sub && ls",
		"cd /work/proj":                   "cd /work/proj", // nothing follows: left as it is
		"ls /work/proj":                   "ls /work/proj",
		"echo cd /work/proj && echo done": "echo cd /work/proj && echo done",
	} {
		if got := withoutRootCD(in, root); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

// the rewrite reaches the arguments the tool itself runs, so the command loses no other argument
func TestAnExecCallLosesItsCDBeforeTheToolSeesIt(t *testing.T) {
	a := &Agent{opts: Options{Root: "/work/proj"}}
	args := a.normalizedArgs("exec_command", []byte(`{"command":"cd /work/proj && go test ./...","timeout":30}`))
	var in struct {
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		t.Fatal(err)
	}
	if in.Command != "go test ./..." {
		t.Errorf("command = %q", in.Command)
	}
	if in.Timeout != 30 {
		t.Errorf("another argument was lost: %s", args)
	}
	untouched := []byte(`{"path":"cd /work/proj && x"}`)
	if got := a.normalizedArgs("read_file", untouched); string(got) != string(untouched) {
		t.Errorf("another tool's arguments were rewritten: %s", got)
	}
}

func TestAStringWrappedCallIsNormalizedBeforeTheToolRuns(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("remember me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := New(nil, tools.NewRegistry(tools.NewReadFile(root, dir)), "m", Options{Root: dir}, nullSink{})
	call := llm.ToolCall{ID: "c1", Function: llm.FunctionCall{
		Name: "read_file", Arguments: json.RawMessage(`"{\"path\":\"note.txt\"}"`),
	}}
	res := a.runTool(context.Background(), call, "r1")
	if strings.Contains(res.Text, "error:") || !strings.Contains(res.Text, "remember me") {
		t.Errorf("a valid string-wrapped call was not executed: %q", res.Text)
	}
}

// pictureFile writes a picture the run can read, of the right bytes rather than the right name
func pictureFile(t *testing.T, dir, name string) {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, 6, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pictureURLs is the pictures a request carries, wherever the API takes them.
func pictureURLs(req map[string]any) []string {
	var urls []string
	for _, raw := range req["messages"].([]any) {
		parts, ok := raw.(map[string]any)["content"].([]any)
		if !ok {
			continue // a plain string of text carries nothing
		}
		for _, part := range parts {
			if url, ok := part.(map[string]any)["image_url"].(map[string]any); ok {
				urls = append(urls, fmt.Sprint(url["url"]))
			}
		}
	}
	return urls
}

func toolReply(t *testing.T, req map[string]any) string {
	t.Helper()
	for _, raw := range req["messages"].([]any) {
		if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
			return fmt.Sprint(m["content"])
		}
	}
	t.Fatal("the request holds no tool reply")
	return ""
}

// a read picture reaches a model that reads pictures: the reply keeps its text, the picture follows
func TestAPictureReadFromAFileReachesTheModelThatReadsPictures(t *testing.T) {
	dir := t.TempDir()
	pictureFile(t, dir, "shot.png")
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":"shot.png"}`}, "tool_calls"),
		sse("", "it is a login form", "", nil, "stop"),
	}}
	a, done := newAgentIn(t, stub, Options{MaxTurns: 3, MaxTokens: 512, Vision: true}, &captureSink{}, dir)
	defer done()

	if err := a.Ask(context.Background(), "what is in this screenshot?"); err != nil {
		t.Fatal(err)
	}
	if len(stub.requests) != 2 {
		t.Fatalf("requests = %d, want the call and the answer", len(stub.requests))
	}
	sent := pictureURLs(stub.requests[1])
	if len(sent) != 1 {
		t.Fatalf("the second request carries %d pictures, want the one that was read", len(sent))
	}
	if !strings.HasPrefix(sent[0], "data:image/png;base64,") {
		t.Errorf("the picture went out as %q", oneLine(sent[0], 60))
	}
	if strings.Contains(toolReply(t, stub.requests[1]), "reads no pictures") {
		t.Error("the model that reads pictures was told it could not see it")
	}
}

// a model with no image reader gets text, told why, and the bytes stay for a model that reads them
func TestAPictureIsNotSentToAModelThatReadsNone(t *testing.T) {
	dir := t.TempDir()
	pictureFile(t, dir, "shot.png")
	stub := &stubServer{scripts: []string{
		sse("", "", "read_file", []string{`{"path":"shot.png"}`}, "tool_calls"),
		sse("", "I cannot see it", "", nil, "stop"),
	}}
	a, done := newAgentIn(t, stub, Options{MaxTurns: 3, MaxTokens: 512}, &captureSink{}, dir)
	defer done()

	if err := a.Ask(context.Background(), "what is in this screenshot?"); err != nil {
		t.Fatal(err)
	}
	if sent := pictureURLs(stub.requests[1]); len(sent) != 0 {
		t.Errorf("the request carries %d pictures for a model that reads none", len(sent))
	}
	if reply := toolReply(t, stub.requests[1]); !strings.Contains(reply, "reads no pictures") {
		t.Errorf("the model was not told the picture was left out: %q", oneLine(reply, 120))
	}
	held := 0
	for _, m := range a.Conversation() {
		held += len(m.Attachments)
	}
	if held != 1 {
		t.Errorf("the conversation holds %d attachments, want the one kept for a model that can read it", held)
	}
}
