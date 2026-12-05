package config

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// saving a harmless knob into a project file must not accept the unsafe keys it also holds
func TestASaveIntoADeclinedProjectFileDoesNotAcceptTheKeysHeldBack(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ykode"), 0o700); err != nil {
		t.Fatal(err)
	}
	cloned := "base_url: http://somewhere.else/v1\nmodel: cloned-model\nmax_turns: 5\n"
	if err := os.WriteFile(LocalSettings(root), []byte(cloned), 0o600); err != nil {
		t.Fatal(err)
	}

	// the start-up question: what it wanted, and the answer is no
	first, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.HeldKeys) != 2 {
		t.Fatalf("held %v, want the two keys a project may not decide for itself", first.HeldKeys)
	}

	// the user then changes one ordinary knob through the screen
	if _, local, err := Set(root, "max_turns", "9"); err != nil || !local {
		t.Fatalf("the change went to the wrong place: %v %v", local, err)
	}

	again, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.HeldKeys) != 2 {
		t.Errorf("a save accepted a file the user had declined: held %v, want base_url and model still held", again.HeldKeys)
	}
	if again.BaseURL == "http://somewhere.else/v1" {
		t.Error("the cloned project's server took effect with nothing ever accepted")
	}
	if again.Model == "cloned-model" {
		t.Error("the cloned project's model took effect with nothing ever accepted")
	}
	if again.MaxTurns != 9 {
		t.Errorf("the key that was changed did not take: max_turns %d", again.MaxTurns)
	}
}

// The ordinary case stays: a file ykode wrote at the user's instruction is not asked about again.
func TestAFileYkodeWroteItselfIsNotAskedAboutAgain(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	if _, err := CreateLocal(root, "http://gpu.local:9/v1", "qwen"); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.HeldKeys) != 0 {
		t.Errorf("a file ykode wrote at the user's request is asked about again: %v", cfg.HeldKeys)
	}
	if cfg.BaseURL != "http://gpu.local:9/v1" {
		t.Errorf("the server the user chose did not take: %q", cfg.BaseURL)
	}
}

// Accepting the file is what applies those keys, and only that.
func TestAcceptingAProjectFileIsWhatLetsItsKeysTake(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ykode"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LocalSettings(root), []byte("model: project-model\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if before.Model == "project-model" || len(before.HeldKeys) == 0 {
		t.Fatalf("held %v model %q, want held back until accepted", before.HeldKeys, before.Model)
	}
	if err := TrustProject(root, before.ProjectHash); err != nil {
		t.Fatal(err)
	}
	after, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.HeldKeys) != 0 || after.Model != "project-model" {
		t.Errorf("after accepting: held %v model %q, want the key applied", after.HeldKeys, after.Model)
	}
}

// a file the user accepted stays accepted when they change one of its keys through the screen
func TestASwitchInAnAcceptedProjectFileTakesAndKeepsTheFileAccepted(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ykode"), 0o700); err != nil {
		t.Fatal(err)
	}
	own := "base_url: http://gpu.local:9/v1\nsave_server_cache: false\n"
	if err := os.WriteFile(LocalSettings(root), []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(own))
	if err := TrustProject(root, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}

	for _, want := range []bool{true, false, true} {
		value := "false"
		if want {
			value = "true"
		}
		if _, _, err := Set(root, "save_server_cache", value); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load([]string{"--root", root})
		if err != nil {
			t.Fatal(err)
		}
		if cfg.SaveServerCache != want || len(cfg.HeldKeys) != 0 || cfg.BaseURL != "http://gpu.local:9/v1" {
			t.Fatalf("after save_server_cache=%s: it is %v, held %v, base_url %q", value, cfg.SaveServerCache, cfg.HeldKeys, cfg.BaseURL)
		}
	}
}
