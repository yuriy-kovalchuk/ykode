package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/home"
	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

func loginHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("YKODE_HOME", dir)
	t.Setenv("LOCAL_LLM_API_KEY", "")
	home.Reset()
	t.Cleanup(home.Reset)
	return dir
}

func TestTheLoginPromptMasksTheKeyAndSavesIt(t *testing.T) {
	loginHome(t)
	const key = "sk-login-test"
	var saved string
	screen := newLoginScreen(func(value string) error {
		saved = value
		return nil
	})

	if _, _, taken := screen.keys(tea.PasteMsg{Content: key}); !taken {
		t.Fatal("the login prompt did not accept a paste")
	}
	if got := screen.input.Value(); got != key {
		t.Error("the login prompt did not receive the pasted key")
	}
	if view := screen.view(80, 24); strings.Contains(view, key) {
		t.Error("the login prompt rendered the key instead of a mask")
	}
	_, next, taken := screen.keys(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !taken || next != closeOverlay || saved != key {
		t.Error("enter did not save the key and close the login prompt")
	}
}

func TestTheLoginPromptRequiresAKey(t *testing.T) {
	called := false
	screen := newLoginScreen(func(string) error {
		called = true
		return nil
	})

	_, next, taken := screen.keys(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !taken || next != stayOpen || called || screen.err == "" {
		t.Error("an empty login did not stay open with an error")
	}
}

func TestLoginSavesToUserAuthAndUpdatesTheRun(t *testing.T) {
	loginHome(t)
	const key = "sk-model-login"
	root := t.TempDir()
	a := agent.New(llm.NewClient("http://127.0.0.1:1"), nil, "test-model", agent.Options{Root: root}, nil)
	m := newModel(context.Background(), a, NewHub(), config.Config{Root: root})
	m.openLogin()
	m.Update(tea.PasteMsg{Content: key})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.picker != nil {
		t.Error("the login overlay stayed open after a successful save")
	}
	if m.cfg.APIKey != key {
		t.Error("the running configuration did not receive the new API key")
	}
	if _, err := os.Stat(home.AuthFile()); err != nil {
		t.Fatalf("the user-level auth file was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".ykode", "auth.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the login wrote a credential inside the project")
	}
	if view := stripCodes(m.render()); strings.Contains(view, key) {
		t.Error("the key appeared in the session transcript after login")
	}
}
