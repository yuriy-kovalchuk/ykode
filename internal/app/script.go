package app

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/config"
)

// resolveScriptInput reads a task before startup can offer an interactive trust question.
func resolveScriptInput(cfg config.Config, stdin io.Reader) (config.Config, error) {
	fromFile := cfg.InputFile != ""
	fromStdin := !fromFile && cfg.Prompt == "-"
	if fromFile && cfg.Prompt != "" {
		return cfg, fmt.Errorf("--input and -p cannot be used together")
	}
	if fromFile {
		raw, err := readTaskFile(cfg.InputFile)
		if err != nil {
			return cfg, fmt.Errorf("read task input %q: %w", cfg.InputFile, err)
		}
		cfg.Prompt = string(raw)
	} else if fromStdin {
		raw, err := readTask(stdin)
		if err != nil {
			return cfg, fmt.Errorf("read task from stdin: %w", err)
		}
		cfg.Prompt = string(raw)
	}
	if (fromFile || fromStdin) && strings.TrimSpace(cfg.Prompt) == "" {
		return cfg, fmt.Errorf("task input is empty")
	}
	if cfg.JSON && strings.TrimSpace(cfg.Prompt) == "" {
		return cfg, fmt.Errorf("--json requires a non-empty task")
	}
	if cfg.Prompt != "" || fromFile || fromStdin {
		cfg.TUI = false
	}
	return cfg, nil
}

// maxTaskBytes is far more than any window holds; past it the input is a mistake, not a task
const maxTaskBytes = 16 << 20

func readTaskFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // only read from
	return readTask(f)
}

func readTask(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxTaskBytes+1))
	if err == nil && len(raw) > maxTaskBytes {
		err = fmt.Errorf("it is larger than %d MB", maxTaskBytes>>20)
	}
	return raw, err
}
