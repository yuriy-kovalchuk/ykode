package config

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/yuriy-kovalchuk/ykode/internal/home"
	"github.com/yuriy-kovalchuk/ykode/internal/theme"
	"testing"
)

// TestMain keeps the package away from the developer's own ~/.ykode, which would answer every test
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ykode-config-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("YKODE_HOME", dir)
	// the credential fallback must not read the developer's environment
	os.Unsetenv("LOCAL_LLM_API_KEY")
	home.Reset()
	code := m.Run()
	os.RemoveAll(dir)
	home.Reset()
	os.Exit(code)
}

func TestLoadDefaults(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		BaseURL:         defaultBaseURL,
		Root:            cwd,
		MaxTurns:        0, // no limit: the ask runs until the model answers
		MaxTokens:       0, // no cap: the window decides
		SafetyMargin:    defaultSafety,
		ThinkingLevel:   defaultThinkingLevel,
		Theme:           theme.Auto,
		ReadLines:       defaultReadLines,
		ExecTimeout:     defaultExecTimeout,
		StreamIdle:      defaultStreamIdle,
		KeepCommandLogs: defaultLogKeep,
		KeepSessions:    defaultSessionKeep,
		TUI:             true,
	}
	cfg.CommandLogDir = "" // derived from $YKODE_HOME, checked separately
	cfg.SessionDir = ""    // derived from $YKODE_HOME
	cfg.SessionFile = ""   // derived from $YKODE_HOME and the run time
	cfg.Session = ""       // derived from the run time
	cfg.modelSampling = nil
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("cfg = %+v, want %+v", cfg, want)
	}
}

func TestLoadFlagsOverrideEnv(t *testing.T) {
	t.Setenv("LOCAL_LLM_URL", "http://from-env:9/v1")
	t.Setenv("LOCAL_LLM_MODEL", "env-model")
	dir := t.TempDir()

	cfg, err := Load([]string{
		"--base-url", "https://from-flag/v1/",
		"--model", "flag-model",
		"--root", dir,
		"--max-turns", "3",
		"--max-tokens", "1024",
		"--ctx", "8192",
		"--no-think",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://from-flag/v1" {
		t.Fatalf("base URL = %q, want the flag to win and the slash to go", cfg.BaseURL)
	}
	if cfg.Model != "flag-model" {
		t.Fatalf("model = %q", cfg.Model)
	}
	if cfg.Root != dir || !filepath.IsAbs(cfg.Root) {
		t.Fatalf("root = %q, want %q", cfg.Root, dir)
	}
	if cfg.MaxTurns != 3 || cfg.MaxTokens != 1024 || cfg.CtxSize != 8192 {
		t.Fatalf("counts = %+v", cfg)
	}
	if cfg.ThinkingLevel != "off" {
		t.Fatalf("thinking level = %q, want --no-think to mean off", cfg.ThinkingLevel)
	}
}

// a cap of zero is the default and means the window decides where a reply ends
func TestZeroMaxTokensMeansNoCap(t *testing.T) {
	cfg, err := Load([]string{"--root", t.TempDir(), "--max-tokens", "0"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxTokens != 0 {
		t.Errorf("max_tokens = %d, want no cap", cfg.MaxTokens)
	}
}

func TestLoadEnvFallbacks(t *testing.T) {
	t.Setenv("LOCAL_LLM_URL", "http://env-url/v1")
	t.Setenv("LOCAL_LLM_MODEL", "env-model")

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://env-url/v1" || cfg.Model != "env-model" {
		t.Fatalf("cfg = %+v, want both env vars honoured", cfg)
	}
	if cfg.ThinkingLevel == "off" {
		t.Fatalf("thinking level = %q: thinking is on unless --no-think says otherwise", cfg.ThinkingLevel)
	}
}

func TestLoadMakesARelativeRootAbsolute(t *testing.T) {
	dir := t.TempDir()
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(here)

	cfg, err := Load([]string{"--root", "."})
	if err != nil {
		t.Fatal(err)
	}
	// Getwd is the resolved absolute form, which is what --root . must produce.
	where, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Root != where {
		t.Fatalf("root = %q, want %q", cfg.Root, where)
	}
}

func TestLoadRejectsBadSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"negative turns", []string{"--max-turns", "-1"}, "--max-turns must be 0 (no limit)"},
		{"negative cap", []string{"--max-tokens", "-1"}, "--max-tokens must be 0 (no cap)"},
		{"negative thinking cap", []string{"--thinking-budget", "-1"}, "--thinking-budget must be 0 (no cap)"},
		{"negative ctx", []string{"--ctx", "-5"}, "--ctx must be 0 (auto) or a positive token count"},
		{"invented thinking level", []string{"--thinking", "enormous"}, "want one of off, minimal, low, medium, high, xhigh, max"},
		{"missing root", []string{"--root", filepath.Join(t.TempDir(), "nope")}, "nope"},
		{"root is a file", []string{"--root", file}, "not a directory"},
		{"unknown flag", []string{"--nope"}, "flag provided but not defined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestLoadReportsHelp(t *testing.T) {
	if _, err := Load([]string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("error = %v, want flag.ErrHelp", err)
	}
}

func TestTheOneShotFlags(t *testing.T) {
	cfg, err := Load([]string{"-p", "fix the flaky test"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt != "fix the flaky test" || cfg.TUI {
		t.Fatalf("Prompt=%q TUI=%v", cfg.Prompt, cfg.TUI)
	}
	cfg, err = Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt != "" || !cfg.TUI {
		t.Fatal("without -p ykode opens a session")
	}
}

// a small window cost a round-trip per page; the byte budget, not the line count, bounds a read
func TestTheDefaultReadWindowIsPis(t *testing.T) {
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ReadLines != 2000 {
		t.Errorf("ReadLines = %d, want pi's 2000", cfg.ReadLines)
	}
}

func TestTheRunFileIsNamedForThisRun(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("YKODE_HOME", homeDir)
	home.Reset()
	t.Cleanup(home.Reset)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sessionIDPattern.MatchString(strings.TrimSuffix(filepath.Base(cfg.SessionFile), ".jsonl")) {
		t.Fatalf("run file %q is not stamped like s20060102-150405.000", cfg.SessionFile)
	}
}

func tempHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("YKODE_HOME", dir)
	home.Reset()
	t.Cleanup(home.Reset)
	return dir
}

func TestContinueLastPicksTheNewestConversation(t *testing.T) {
	homeDir := tempHome(t)
	sessions := filepath.Join(homeDir, "sessions")
	if err := os.MkdirAll(sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"s20260101-120000", "s20260103-090000"} {
		if err := os.WriteFile(filepath.Join(sessions, id+".jsonl"), []byte(`{"role":"user","content":"hi"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load([]string{"--continue", "last"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session != "s20260103-090000" {
		t.Errorf("resuming %q, want the newest conversation", cfg.Session)
	}
	if cfg.SessionFile != filepath.Join(sessions, "s20260103-090000.jsonl") {
		t.Errorf("session file is %q", cfg.SessionFile)
	}
}

func TestContinueWithNothingSavedSaysWhereItLooked(t *testing.T) {
	homeDir := tempHome(t)
	if _, err := Load([]string{"--continue", "last"}); err == nil || !strings.Contains(err.Error(), filepath.Join(homeDir, "sessions")) {
		t.Fatalf("want the empty directory named, got %v", err)
	}
}

func TestContinueRejectsAnythingThatIsNotAnID(t *testing.T) {
	tempHome(t)
	for _, want := range []string{"../../etc/passwd", "latest"} {
		if _, err := Load([]string{"--continue", want}); err == nil || !strings.Contains(err.Error(), "not a session id") {
			t.Errorf("--continue %q: want it rejected as an id, got %v", want, err)
		}
	}
	if _, err := Load([]string{"--continue", "s20060102-150405"}); err == nil || !strings.Contains(err.Error(), "no such conversation") {
		t.Errorf("an unknown but well-formed id: %v", err)
	}
}

func TestTwoRunsInTheSameSecondGetTheirOwnConversation(t *testing.T) {
	user := fakeHome(t)
	first, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sessionIDPattern.MatchString(first.Session) || !strings.Contains(first.Session, ".") {
		t.Fatalf("session id %q carries no milliseconds", first.Session)
	}
	// an id from before milliseconds still resumes
	if err := os.MkdirAll(filepath.Join(user, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(user, "sessions", "s20260101-000000.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load([]string{"--continue", "s20260101-000000"}); err != nil {
		t.Errorf("an old id no longer resumes: %v", err)
	}
}

func TestEveryFlagReachesItsSetting(t *testing.T) {
	tempHome(t)
	cfg, err := Load([]string{"--base-url", "http://h/v1/", "--model", "m", "--max-turns", "3",
		"--max-tokens", "99", "--ctx", "5000", "--no-think",
		"-p", "task", "--version"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://h/v1" || cfg.Model != "m" || cfg.MaxTurns != 3 ||
		cfg.MaxTokens != 99 || cfg.CtxSize != 5000 || cfg.ThinkingLevel != "off" ||
		cfg.Prompt != "task" || !cfg.Version {
		t.Errorf("flags did not all land: %+v", cfg)
	}
	off, err := Load([]string{"--no-think=false"})
	if err != nil {
		t.Fatal(err)
	}
	if off.ThinkingLevel == "off" {
		t.Errorf("a flag given as false switched its setting: thinking=%v", off.ThinkingLevel)
	}
}

// thinking is a depth, not a switch: the same names pi uses
func TestTheThinkingLevelSetsTheDepth(t *testing.T) {
	cfg, err := Load([]string{"--root", t.TempDir(), "--thinking", "low"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ThinkingLevel != "low" {
		t.Errorf("thinking level = %q, want low", cfg.ThinkingLevel)
	}
}

func TestNoThinkIsShorthandForTheOffLevel(t *testing.T) {
	cfg, err := Load([]string{"--root", t.TempDir(), "--no-think"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ThinkingLevel != "off" {
		t.Errorf("thinking level = %q, want off", cfg.ThinkingLevel)
	}
}

// the full-screen session is the default; -p asks for one task on stdout instead
func TestTheFullScreenSessionIsTheDefault(t *testing.T) {
	tempHome(t)
	for args, want := range map[string]bool{"": true, "-p task": false} {
		cfg, err := Load(strings.Fields(args))
		if err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		if cfg.TUI != want {
			t.Errorf("ykode %s: TUI = %v, want %v", args, cfg.TUI, want)
		}
	}
	if _, err := Load([]string{"--tui"}); err == nil {
		t.Error("--tui is still accepted though it is the default now")
	}
}

// a theme the file names is the one the screen gets, and one ykode does not have stops the start
func TestAThemeFromTheFileIsTakenAndAnUnknownOneRefused(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), "theme: nord\n")
	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "nord" {
		t.Errorf("theme = %q, want nord", cfg.Theme)
	}
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), "theme: neon\n")
	if _, err := Load([]string{"--root", root}); err == nil || !strings.Contains(err.Error(), "dracula") {
		t.Errorf("an unknown theme gave %v; want it refused with the choices", err)
	}
}

func TestTheDefaultsKeepThinkingOn(t *testing.T) {
	fakeHome(t)
	if err := SeedSettings(); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ThinkingLevel != defaultThinkingLevel {
		t.Errorf("the written defaults set thinking to %q, want %q", cfg.ThinkingLevel, defaultThinkingLevel)
	}

	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), `{"thinking_level": "off"}`)
	cfg, err = Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ThinkingLevel != "off" {
		t.Errorf("a file turning thinking off did not take: %q", cfg.ThinkingLevel)
	}
}

// the cap is a setting of its own, so a flag moves it without touching the level
func TestTheThinkingCapFlagLeavesTheLevelAlone(t *testing.T) {
	fakeHome(t)
	cfg, err := Load([]string{"--root", t.TempDir(), "--thinking", "high", "--thinking-budget", "4096"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ThinkingLevel != "high" || cfg.ThinkingBudget != 4096 {
		t.Errorf("level %q, cap %d: want high and 4096", cfg.ThinkingLevel, cfg.ThinkingBudget)
	}
}

// /reset leaves an empty conversation behind, and going on with "nothing" is not what last means
func TestContinueLastPassesOverWhatCannotBeContinued(t *testing.T) {
	homeDir, root := tempHome(t), t.TempDir()
	const said = `{"role":"user","content":"hi"}` + "\n"
	for id, body := range map[string]string{
		"s20260101-120000": `{"root":"` + root + `","format":2}` + "\n" + said,
		"s20260102-120000": `{"root":"` + root + `","format":2}` + "\n" + said + `{"boundary":"cleared"}` + "\n",
		"s20260103-120000": `{"root":"/another/project","format":2}` + "\n" + said,
		"s20260104-120000": "{broken\n" + said,
	} {
		path := filepath.Join(homeDir, "sessions", id+".jsonl")
		writeSettings(t, path, body)
		at, err := time.Parse("s20060102-150405", id) // used last when it was started
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load([]string{"--root", root, "--continue", "last"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session != "s20260101-120000" || len(cfg.Notices) != 1 {
		t.Errorf("picked %s with notices %q", cfg.Session, cfg.Notices)
	}
	// a running session re-reads its settings after its conversation was cleared
	if err := os.Remove(cfg.SessionFile); err != nil {
		t.Fatal(err)
	}
	if again, err := cfg.Reload(); err != nil || again.Session != cfg.Session {
		t.Errorf("reload: session %q, err %v", again.Session, err)
	}
}
