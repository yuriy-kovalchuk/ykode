package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/yuriy-kovalchuk/ykode/internal/config"
)

func TestScriptInputReadsStdinVerbatim(t *testing.T) {
	cfg, err := resolveScriptInput(config.Config{Prompt: "-", TUI: true, JSON: true}, strings.NewReader("task from stdin\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt != "task from stdin\n" || cfg.TUI {
		t.Fatalf("stdin task was not preserved: %+v", cfg)
	}
}

func TestScriptInputReadsAFileInsteadOfStdin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task.txt")
	if err := os.WriteFile(path, []byte("task from file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := resolveScriptInput(config.Config{InputFile: path, TUI: true}, strings.NewReader("stdin must not be read"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt != "task from file\n" || cfg.TUI {
		t.Fatalf("file task was not preserved: %+v", cfg)
	}
}

func TestAFileContainingDashDoesNotBecomeStdin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task.txt")
	if err := os.WriteFile(path, []byte("-"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := resolveScriptInput(config.Config{InputFile: path}, strings.NewReader("stdin must not be read"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt != "-" {
		t.Fatalf("file content was mistaken for the stdin marker: %q", cfg.Prompt)
	}
}

func TestScriptInputRejectsEmptyInputAndReadFailures(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []config.Config{
		{InputFile: empty}, {Prompt: "-"}, {Prompt: " ", JSON: true},
	} {
		if _, err := resolveScriptInput(cfg, strings.NewReader("")); err == nil {
			t.Errorf("config %+v should reject empty input", cfg)
		}
	}
	if _, err := resolveScriptInput(config.Config{Prompt: "-"}, iotest.ErrReader(errors.New("read failed"))); err == nil {
		t.Fatal("a stdin read failure should fail the run")
	}
	if _, err := resolveScriptInput(config.Config{InputFile: filepath.Join(t.TempDir(), "missing")}, strings.NewReader("")); err == nil {
		t.Fatal("a missing input file should fail the run")
	}
}

func TestAnEndlessInputIsRefused(t *testing.T) {
	endless := io.LimitReader(zeros{}, maxTaskBytes*4)
	if _, err := resolveScriptInput(config.Config{Prompt: "-"}, endless); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("err = %v, want the input refused for its size", err)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }
