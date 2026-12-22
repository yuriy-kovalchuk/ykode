package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/home"
)

func TestYkodeFlagsNeedNoDoubleDash(t *testing.T) {
	opts, rest, err := parseArgs([]string{"--only", "fix", "--base-url", "http://h/v1", "--repeat=2", "--keep", "--no-think"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.only != "fix" || opts.repeat != 2 || !opts.keep {
		t.Errorf("eval flags = %+v", opts)
	}
	if want := []string{"--base-url", "http://h/v1", "--no-think"}; !slices.Equal(rest, want) {
		t.Errorf("ykode got %v, want %v", rest, want)
	}
}

func TestARepeatBelowOneIsRefused(t *testing.T) {
	if _, _, err := parseArgs([]string{"--repeat", "0"}); err == nil {
		t.Error("--repeat 0 would run nothing and report a pass")
	}
}

func TestFlagsTheEvalWouldIgnoreAreRefused(t *testing.T) {
	for _, args := range [][]string{{"--json"}, {"-p", "task"}, {"--input=f"}, {"--continue", "last"}, {"--version"}} {
		if _, _, err := parseArgs(args); err == nil {
			t.Errorf("%v was accepted and would be ignored", args)
		}
	}
}

func TestIsolationKeepsTheStoredKey(t *testing.T) {
	authFile := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(authFile, []byte(`{"litellm":{"type":"api_key","key":"sk-stored"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YKODE_HOME", t.TempDir())
	t.Setenv("LOCAL_LLM_API_KEY", "")
	home.Reset()
	t.Cleanup(home.Reset)
	if cfg, err := loadConfig(nil, authFile); err != nil || cfg.APIKey != "sk-stored" {
		t.Errorf("key %v, err %v; want the stored one", cfg.APIKey, err)
	}
}
