package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRunLoadsAGlobalSkillForAScriptedProject(t *testing.T) {
	homeDir, root := scratchHome(t)
	skillPath := filepath.Join(homeDir, "skills", "release", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "# Release\n\nRun ./scripts/release.sh"
	raw := "---\nname: release\ndescription: Run the release checklist.\n---\n" + body + "\n"
	if err := os.WriteFile(skillPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var chats []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"m","context_length":8000}]}`)
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var request map[string]any
		if err := json.Unmarshal(raw, &request); err != nil {
			t.Errorf("invalid chat request: %v", err)
		}
		mu.Lock()
		chats = append(chats, request)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"done\"},"+
			"\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	err := Run([]string{
		"--root", root,
		"--base-url", server.URL + "/v1",
		"--model", "m",
		"-p", "/skill:release publish report.pdf",
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(chats) != 1 {
		t.Fatalf("chat requests = %d, want one", len(chats))
	}
	messages := chats[0]["messages"].([]any)
	system := messages[0].(map[string]any)["content"].(string)
	if strings.Contains(system, body) {
		t.Error("the global skill body was added to the system prompt")
	}
	var userText string
	for _, raw := range messages {
		message := raw.(map[string]any)
		if message["role"] == "user" {
			userText += fmt.Sprint(message["content"])
		}
	}
	for _, want := range []string{body, "publish report.pdf"} {
		if !strings.Contains(userText, want) {
			t.Errorf("scripted skill prompt missing %q:\n%s", want, userText)
		}
	}
}
