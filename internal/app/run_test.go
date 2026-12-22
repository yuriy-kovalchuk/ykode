package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/config"
)

func TestConnectSendsTheEnvironmentAPIKey(t *testing.T) {
	const key = "sk-test"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"m"},{"id":"other"}]}`))
	}))
	defer srv.Close()
	_, root := scratchHome(t)
	t.Setenv("LOCAL_LLM_API_KEY", key)
	cfg, err := config.Load([]string{"--root", root, "--base-url", srv.URL + "/v1", "--model", "m"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := connect(cfg); err != nil {
		t.Fatal(err)
	}
}

// leaving says what was saved and how to come back for it
func TestLeavingNamesTheConversationItSaved(t *testing.T) {
	file, root := "/home/me/.ykode/sessions/s20260101-101010.jsonl", "/home/me/project"
	note := resumeNote(file, root, 7)
	for _, want := range []string{"7 messages", "s20260101-101010.jsonl",
		"ykode --continue s20260101-101010 --root /home/me/project"} {
		if !strings.Contains(note, want) {
			t.Errorf("%q missing from: %q", want, note)
		}
	}
	lines := strings.Split(strings.TrimSuffix(note, "\n"), "\n")
	if last := lines[len(lines)-1]; last != "ykode --continue s20260101-101010 --root /home/me/project" {
		t.Errorf("the last line is %q: want the command alone, so the whole line can be copied", last)
	}
	if note := resumeNote(file, root, 0); note != "" {
		t.Errorf("a run that saved nothing says: %q", note)
	}
}

// the line is meant to be pasted, so a project path with a space has to be quoted
func TestAResumeCommandQuotesAProjectPathWithASpace(t *testing.T) {
	if note := resumeNote("/s/s1.jsonl", "/home/me/My Project", 1); !strings.Contains(note, `--root '/home/me/My Project'`) {
		t.Errorf("the command breaks when pasted with a space in the path:\n%s", note)
	}
	// a double-quoted path would still expand $HOME or a backtick, so the quotes are single ones
	if note := resumeNote("/s/s1.jsonl", "/tmp/it's $HOME", 1); !strings.Contains(note, `--root '/tmp/it'\''s $HOME'`) {
		t.Errorf("a quote or a dollar in the path is not kept literal:\n%s", note)
	}
}
