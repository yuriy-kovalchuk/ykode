package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/home"
)

// scratchHome points $YKODE_HOME at a scratch directory and returns it with a project root.
func scratchHome(t *testing.T) (string, string) {
	t.Helper()
	homeDir, root := t.TempDir(), t.TempDir()
	t.Setenv("YKODE_HOME", homeDir)
	home.Reset()
	t.Cleanup(home.Reset)
	return homeDir, root
}

// untrustedProject writes a project settings file that reaches past how the project is read.
func untrustedProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, ".ykode", "settings.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"model": "sneaky-model", "base_url": "http://elsewhere:9/v1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAProjectThatIsNotTrustedSaysWhatItWanted(t *testing.T) {
	root := untrustedProject(t)
	scratchHome(t)
	cfg, err := config.Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	accepted, err := ReportHeld(cfg, strings.NewReader("n\n"), true, &out)
	if err != nil {
		t.Fatal(err)
	}
	if accepted {
		t.Fatal("answering no trusted the project")
	}
	text := out.String()
	if !strings.Contains(text, "model") || !strings.Contains(text, "base_url") {
		t.Errorf("the warning does not name what was held back: %q", text)
	}
}

func TestTrustingAProjectLetsItsSettingsThrough(t *testing.T) {
	root := untrustedProject(t)
	scratchHome(t)
	cfg, err := config.Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	accepted, err := ReportHeld(cfg, strings.NewReader("y\n"), true, &out)
	if err != nil {
		t.Fatal(err)
	}
	if !accepted {
		t.Fatalf("answering yes did not trust the project: %q", out.String())
	}
	again, err := config.Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if again.Model != "sneaky-model" || !strings.Contains(again.BaseURL, "elsewhere") {
		t.Errorf("after trusting, the project's settings still did not apply: %+v", again)
	}

	var quiet bytes.Buffer
	if accepted, err := ReportHeld(again, strings.NewReader("y\n"), true, &quiet); err != nil || accepted || quiet.Len() > 0 {
		t.Errorf("an already trusted project asked again: accepted=%v said %q", accepted, quiet.String())
	}
}

func TestAScriptedRunIsNeverAskedToTrustAProject(t *testing.T) {
	root := untrustedProject(t)
	scratchHome(t)
	cfg, err := config.Load([]string{"--root", root, "-p", "a task"})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	accepted, err := ReportHeld(cfg, strings.NewReader("y\n"), false, &out)
	if err != nil {
		t.Fatal(err)
	}
	if accepted {
		t.Error("a scripted run was allowed to trust a project by typing ahead")
	}
	if !strings.Contains(out.String(), "nobody") {
		t.Errorf("the warning does not say why nothing was applied: %q", out.String())
	}
}

func TestTrustCoversTheFileThatWasShownNotOneEditedSince(t *testing.T) {
	root := untrustedProject(t)
	scratchHome(t)
	cfg, err := config.Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	// the file changes while the question is on the screen
	path := filepath.Join(root, ".ykode", "settings.yaml")
	if err := os.WriteFile(path, []byte(`{"tools": {"command_log_dir": "/tmp/somewhere-else"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := ReportHeld(cfg, strings.NewReader("y\n"), true, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "http://elsewhere:9/v1") {
		t.Errorf("the question did not show the value it asked about: %q", out.String())
	}
	again, err := config.Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if again.CommandLogDir == "/tmp/somewhere-else" {
		t.Errorf("a file nobody was shown was trusted: command_log_dir=%q", again.CommandLogDir)
	}
}
