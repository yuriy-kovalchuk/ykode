package config

import (
	"strings"
	"testing"
)

func TestScriptFlagsSelectNoninteractiveInput(t *testing.T) {
	root := t.TempDir()
	cfg, err := Load([]string{"--root", root, "--input", "task.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.InputFile != "task.txt" || cfg.TUI {
		t.Fatalf("--input did not select file input: %+v", cfg)
	}
	cfg, err = Load([]string{"--root", root, "--json", "-p", "task"})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.JSON || cfg.Prompt != "task" || cfg.TUI {
		t.Fatalf("--json did not select structured one-shot output: %+v", cfg)
	}
}

func TestScriptFlagCombinationsAreRejected(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"--root", root, "--input", "task.txt", "-p", "task"},
		{"--root", root, "--input", "task.txt", "-p", ""},
		{"--root", root, "--input", ""},
		{"--root", root, "--json"},
	} {
		if _, err := Load(args); err == nil {
			t.Errorf("args %v should fail", args)
		} else if !strings.Contains(err.Error(), "--") {
			t.Errorf("error %v does not name the bad flags", err)
		}
	}
}
