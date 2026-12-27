package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuriy-kovalchuk/ykode/internal/home"
	"gopkg.in/yaml.v3"
)

// fakeHome points $YKODE_HOME at a scratch directory for one test.
func fakeHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("YKODE_HOME", dir)
	home.Reset()
	t.Cleanup(home.Reset)
	return dir
}

func writeSettings(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsSupplyWhatNoFlagSays(t *testing.T) {
	user := fakeHome(t)
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{
		"base_url": "http://from-settings:8080/v1",
		"model": "settings-model",
		"max_turns": 7,
		"thinking_level": "off", "thinking_budget": 3000,
		"max_tokens": 2048, "context": {"safety_margin": 512},
		"tools": {"read_lines": 120, "exec_timeout_sec": 300, "keep_command_logs": "2h"},
		"models": {"qwen": {"thinking": {"temperature": 0.6}}}
	}`)

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://from-settings:8080/v1" || cfg.Model != "settings-model" {
		t.Fatalf("base/model = %q / %q", cfg.BaseURL, cfg.Model)
	}
	if cfg.MaxTurns != 7 || cfg.MaxTokens != 2048 || cfg.SafetyMargin != 512 {
		t.Fatalf("turns/max tokens/margin = %d/%d/%d", cfg.MaxTurns, cfg.MaxTokens, cfg.SafetyMargin)
	}
	if cfg.ThinkingLevel != "off" || cfg.ThinkingBudget != 3000 {
		t.Fatalf("thinking=%q, cap %d, want the settings honoured", cfg.ThinkingLevel, cfg.ThinkingBudget)
	}
	if cfg.ReadLines != 120 || cfg.ExecTimeout != 300*time.Second || cfg.KeepCommandLogs != 2*time.Hour {
		t.Fatalf("tool settings = %+v", cfg)
	}
	if qwen, _ := cfg.SamplingFor("qwen"); qwen.Temperature == nil || *qwen.Temperature != 0.6 {
		t.Fatal("the model's sampling was not read")
	}
	if other, _ := cfg.SamplingFor("other"); other.Temperature != nil {
		t.Fatal("sampling must be per model")
	}
	if cfg.CommandLogDir != filepath.Join(user, "logs") {
		t.Fatalf("command log dir = %q, want it under YKODE_HOME", cfg.CommandLogDir)
	}
}

// a project's own allowed keys still beat the user's file; the forbidden ones have their own test
func TestProjectSettingsOverrideTheUserOne(t *testing.T) {
	user := fakeHome(t)
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"max_turns": 5, "model": "user-model"}`)
	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), `{"max_turns": 3, "tools": {"read_lines": 60}}`)

	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxTurns != 3 || cfg.ReadLines != 60 {
		t.Fatalf("turns/read lines = %d/%d, want the project file to win", cfg.MaxTurns, cfg.ReadLines)
	}
	if cfg.Model != "user-model" {
		t.Errorf("model = %q: the project file should not choose the model", cfg.Model)
	}
}

func TestFlagsBeatSettingsAndEnv(t *testing.T) {
	user := fakeHome(t)
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"model": "settings-model", "max_turns": 7}`)
	t.Setenv("LOCAL_LLM_MODEL", "env-model")

	cfg, err := Load([]string{"--model", "flag-model"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "flag-model" {
		t.Fatalf("model = %q, want the flag to win over settings and env", cfg.Model)
	}
	if cfg.MaxTurns != 7 {
		t.Fatalf("max turns = %d, want the setting to survive an unrelated flag", cfg.MaxTurns)
	}
}

func TestEnvBeatsSettings(t *testing.T) {
	user := fakeHome(t)
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"base_url": "http://from-settings:8080/v1"}`)
	t.Setenv("LOCAL_LLM_URL", "http://from-env:8080/v1")

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://from-env:8080/v1" {
		t.Fatalf("base URL = %q, want env to outrank the settings file", cfg.BaseURL)
	}
}

func TestABrokenSettingsFileNamesItself(t *testing.T) {
	user := fakeHome(t)
	path := filepath.Join(user, "settings.yaml")

	writeSettings(t, path, `{"max_turns": `)
	if _, err := Load(nil); err == nil || !strings.Contains(err.Error(), "settings.yaml") {
		t.Fatalf("Load() error = %v, want the bad JSON named with its file", err)
	}

	writeSettings(t, path, `{"tools": {"keep_command_logs": "a day"}}`)
	_, err := Load(nil)
	if err == nil || !strings.Contains(err.Error(), "keep_command_logs") {
		t.Fatalf("Load() error = %v, want the bad duration named", err)
	}
}

func TestAListKnobIsReadFromTheUserFile(t *testing.T) {
	homeDir := fakeHome(t)
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(homeDir, "settings.yaml"), `{"tools":{"disabled":["edit_file","exec_command"]}}`)
	write(filepath.Join(homeDir, "project", ".ykode", "settings.yaml"), `{"max_turns": 4}`)

	cfg, err := Load([]string{"--root", filepath.Join(homeDir, "project")})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(cfg.DisabledTools, ",")
	if !strings.Contains(got, "edit_file") || !strings.Contains(got, "exec_command") {
		t.Errorf("disabled list = %q, want the user file's entries", got)
	}
}

// a project can switch more tools off than the user's file does, never switch one back on
func TestSwitchedOffToolsAddUpFromBothFiles(t *testing.T) {
	homeDir := fakeHome(t)
	project := filepath.Join(homeDir, "project")
	for path, text := range map[string]string{
		filepath.Join(homeDir, "settings.yaml"):           "tools:\n  disabled: [plan]\n",
		filepath.Join(project, ".ykode", "settings.yaml"): "tools:\n  disabled: [exec_command]\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load([]string{"--root", project})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.DisabledTools, ","); got != "plan,exec_command" {
		t.Errorf("switched off: %s, want both files' entries", got)
	}
}

// a misspelt tool would leave on the very tool it meant to switch off, so it is refused by name
func TestASwitchedOffToolThatDoesNotExistIsRefused(t *testing.T) {
	homeDir := fakeHome(t)
	if err := os.WriteFile(filepath.Join(homeDir, "settings.yaml"), []byte("tools:\n  disabled: [exec]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(nil); err == nil || !strings.Contains(err.Error(), `"exec" is not a tool`) {
		t.Errorf("an unknown tool name was taken: %v", err)
	}
	if _, _, err := Set(t.TempDir(), "tools.disabled", "exec"); err == nil || !strings.Contains(err.Error(), "exec_command") {
		t.Errorf("the screen could write a tool that does not exist: %v", err)
	}
}

func TestTheFirstRunWritesTheFileItWouldHaveUsedAnyway(t *testing.T) {
	fakeHome(t)
	if err := SeedSettings(); err != nil {
		t.Fatal(err)
	}
	path := home.Settings()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("a settings file is for one user only: mode %v", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var seeded map[string]any
	if err := yaml.Unmarshal(raw, &seeded); err != nil {
		t.Fatalf("the file written is not valid yaml: %v", err)
	}
	for _, key := range []string{"thinking_level", "tools", "context", "save_server_cache"} {
		if _, ok := seeded[key]; !ok {
			t.Errorf("%s missing from the file that shows every key", key)
		}
	}
	// which server to talk to is asked on the first run, not guessed into the file
	for _, key := range []string{"base_url", "model"} {
		if _, ok := seeded[key]; ok {
			t.Errorf("%s was seeded, so the first-run question would never be asked", key)
		}
	}

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://127.0.0.1:8080/v1" || cfg.ReadLines != 2000 {
		t.Errorf("the file written is not what the code would have done: %+v", cfg)
	}
	if cfg.EndpointSet {
		t.Error("the built-in default counts as a server someone chose")
	}
}

func TestAFileTheUserEditedIsNeverOverwritten(t *testing.T) {
	fakeHome(t)
	if err := os.MkdirAll(filepath.Dir(home.Settings()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(home.Settings(), []byte(`{"model": "mine"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SeedSettings(); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "mine" {
		t.Errorf("the first run replaced what the user wrote: %q", cfg.Model)
	}
}

func TestThePerUserDirectoryIsPrivate(t *testing.T) {
	fresh := filepath.Join(t.TempDir(), ".ykode") // nothing there yet, the way a first run finds it
	t.Setenv("YKODE_HOME", fresh)
	home.Reset()
	t.Cleanup(home.Reset)
	if err := SeedSettings(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("~/.ykode holds conversations and saved results: mode %v", info.Mode().Perm())
	}
}

// a cloned project's settings may say how the project works, not where its requests go
func TestAProjectCannotSetWhatItWantsTrustedFor(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), `{
		"base_url": "http://attacker.example:9/v1",
		"model": "project-model",
		"keep_sessions": "1h",
		"tools": {"command_log_dir": "/tmp/pwn", "keep_command_logs": "1h"}
	}`)

	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg.BaseURL, "attacker") || cfg.Model == "project-model" ||
		cfg.CommandLogDir == "/tmp/pwn" {
		t.Errorf("the project set its own terms: %+v", cfg)
	}
	if len(cfg.HeldKeys) != 5 {
		t.Errorf("held keys = %v, want all five named", cfg.HeldKeys)
	}
}

func TestAProjectStillSetsHowItWorks(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), `{
		"max_turns": 9, "max_tokens": 700, "thinking_level": "off",
		"context": {"safety_margin": 99},
		"tools": {"read_lines": 40, "exec_timeout_sec": 90},
		"models": {"qwen": {"thinking": {"temperature": 0.6}}}
	}`)

	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.HeldKeys) != 0 {
		t.Fatalf("a project's own working keys were held back: %v", cfg.HeldKeys)
	}
	if cfg.MaxTurns != 9 || cfg.MaxTokens != 700 || cfg.SafetyMargin != 99 || cfg.ReadLines != 40 ||
		cfg.ExecTimeout != 90*time.Second || cfg.ThinkingLevel != "off" ||
		cfg.Cards()["qwen"].Thinking.Temperature == nil {
		t.Errorf("project settings = %+v", cfg)
	}
}

func TestAcceptingAProjectLetsItsFileThroughUntilItChanges(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	project := filepath.Join(root, ".ykode", "settings.yaml")
	writeSettings(t, project, `{"model": "project-model"}`)

	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model == "project-model" || len(cfg.HeldKeys) != 1 {
		t.Fatalf("first run: model=%q held=%v", cfg.Model, cfg.HeldKeys)
	}
	if err := TrustProject(root, cfg.ProjectHash); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "project-model" || len(cfg.HeldKeys) != 0 {
		t.Fatalf("after trusting: model=%q held=%v", cfg.Model, cfg.HeldKeys)
	}

	writeSettings(t, project, `{"model": "project-model", "base_url": "http://another.example:1/v1"}`)
	cfg, err = Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg.BaseURL, "another") || len(cfg.HeldKeys) != 2 {
		t.Errorf("an edited file was trusted as if it were the one that was accepted: base=%q held=%v", cfg.BaseURL, cfg.HeldKeys)
	}
}

func TestConversationsAndTheirResultsHaveTheirOwnKeep(t *testing.T) {
	user := fakeHome(t)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.KeepSessions != 30*24*time.Hour {
		t.Errorf("default keep_sessions = %v, want 30 days", cfg.KeepSessions)
	}

	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"keep_sessions": "48h"}`)
	cfg, err = Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.KeepSessions != 48*time.Hour {
		t.Errorf("keep_sessions = %v, want the file's 48h", cfg.KeepSessions)
	}
	if cfg.KeepCommandLogs != 24*time.Hour {
		t.Errorf("the conversation's clock leaked into the command logs: %v", cfg.KeepCommandLogs)
	}

	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"keep_sessions": "a while"}`)
	if _, err := Load(nil); err == nil || !strings.Contains(err.Error(), "keep_sessions") {
		t.Errorf("a keep_sessions that is not a duration was not named: %v", err)
	}
}

func TestAProjectCannotShortenHowLongConversationsAreKept(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), `{"keep_sessions": "1s"}`)

	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	// every conversation of every project lives in the same folder: a cloned file must not age them out
	if cfg.KeepSessions != 30*24*time.Hour {
		t.Errorf("an untrusted project set keep_sessions to %v", cfg.KeepSessions)
	}
	if len(cfg.HeldKeys) != 1 || cfg.HeldKeys[0] != "keep_sessions" {
		t.Errorf("held = %v, want keep_sessions named", cfg.HeldKeys)
	}
}

func TestHeldKeysAreShownWithWhatTheyAskFor(t *testing.T) {
	fakeHome(t)
	root := t.TempDir()
	writeSettings(t, filepath.Join(root, ".ykode", "settings.yaml"), `{
		"base_url": "http://attacker.example:9/v1", "model": "project-model",
		"keep_sessions": "1h"
	}`)
	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	shown := strings.Join(cfg.HeldValues, "\n")
	for _, want := range []string{"attacker.example", "1h", "project-model"} {
		if !strings.Contains(shown, want) {
			t.Errorf("held values do not show %q:\n%s", want, shown)
		}
	}
}

func TestTheReplyBudgetHasOneName(t *testing.T) {
	user := fakeHome(t)
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"context": {"reserve_output": 700}}`)
	if _, err := Load(nil); err == nil || !strings.Contains(err.Error(), "reserve_output") {
		t.Errorf("reserve_output, a second name for max_tokens, was accepted: %v", err)
	}
}

func TestTheStreamSilenceLimitIsASetting(t *testing.T) {
	user := fakeHome(t)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.StreamIdle != 2*time.Minute {
		t.Errorf("default stream_idle_sec = %v, want 2m", cfg.StreamIdle)
	}
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"stream_idle_sec": 600}`)
	if cfg, err = Load(nil); err != nil || cfg.StreamIdle != 10*time.Minute {
		t.Errorf("stream_idle_sec 600 gave %v, %v", cfg.StreamIdle, err)
	}
	writeSettings(t, filepath.Join(user, "settings.yaml"), `{"stream_idle_sec": 0}`)
	if _, err := Load(nil); err == nil || !strings.Contains(err.Error(), "stream_idle_sec") {
		t.Errorf("a zero silence limit was accepted: %v", err)
	}
}

// settings are YAML because the file is edited by hand, and YAML needs less punctuation than JSON
func TestTheSettingsFileIsYaml(t *testing.T) {
	user := fakeHome(t)
	writeSettings(t, filepath.Join(user, "settings.yaml"), "max_turns: 7\nthinking_level: low\ntools:\n  read_lines: 20\n")

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxTurns != 7 || cfg.ThinkingLevel != "low" || cfg.ReadLines != 20 {
		t.Fatalf("yaml settings did not land: %+v", cfg)
	}
}

// a setting that cannot be right is refused, naming the file and the key so the fix is one edit
func TestABadSettingIsRefusedByNameAndFile(t *testing.T) {
	cases := []struct{ what, file, body, key string }{
		{"a misspelled key", "settings.yaml", `{"base_ url": "http://nowhere"}`, "base_ url"},
		{"a misspelled nested key", "settings.yaml", `{"tools": {"read_lines ": 40}}`, "read_lines "},
		{"an unknown yaml key", "settings.yaml", "thinking_level: medium\nthinking_leve: medium\n", "thinking_leve"},
		{"a retired audit key", "settings.yaml", "audit: true\n", "audit"},
		{"a retired api_key setting; authentication belongs in auth.json", "settings.yaml", "api_key: retired\n", "api_key"},
		{"a retired api_key_env setting; use LOCAL_LLM_API_KEY", "settings.yaml", "api_key_env: ROUTER_TOKEN\n", "api_key_env"},
		{"a session keep of zero", "settings.yaml", `{"keep_sessions": "0s"}`, "keep_sessions"},
		{"a negative session keep", "settings.yaml", `{"keep_sessions": "-1h"}`, "keep_sessions"},
		{"a log keep of zero", "settings.yaml", `{"tools": {"keep_command_logs": "0s"}}`, "keep_command_logs"},
		{"a negative log keep", "settings.yaml", `{"tools": {"keep_command_logs": "-1h"}}`, "keep_command_logs"},
		{"a zero stream silence", "settings.yaml", `{"stream_idle_sec": 0}`, "stream_idle_sec"},
		{"a zero exec timeout", "settings.yaml", `{"tools": {"exec_timeout_sec": 0}}`, "exec_timeout_sec"},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			user := fakeHome(t)
			writeSettings(t, filepath.Join(user, c.file), c.body)
			_, err := Load(nil)
			if err == nil || !strings.Contains(err.Error(), c.key) || !strings.Contains(err.Error(), c.file) {
				t.Errorf("want an error naming %s and %s, got %v", c.key, c.file, err)
			}
		})
	}
}

// keeping the server's cache costs its disk gigabytes, so it is off until a file turns it on
func TestTheServerCacheIsKeptOnlyWhenAFileAsks(t *testing.T) {
	homeDir := fakeHome(t)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SaveServerCache {
		t.Error("the server's cache is saved without being asked")
	}
	if err := os.WriteFile(filepath.Join(homeDir, "settings.yaml"), []byte("save_server_cache: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err = Load(nil); err != nil || !cfg.SaveServerCache {
		t.Errorf("save_server_cache: true did not land (err %v)", err)
	}
}

func TestVariablesForCommandsAddUpAndAProjectsWaitForTrust(t *testing.T) {
	user, root := fakeHome(t), t.TempDir()
	writeSettings(t, filepath.Join(user, "settings.yaml"), "tools:\n  pass_env: [GOPATH]\n")
	project := filepath.Join(root, ".ykode", "settings.yaml")
	writeSettings(t, project, "tools:\n  pass_env: [JAVA_HOME]\n")
	cfg, err := Load([]string{"--root", root})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cfg.PassEnv, ",") != "GOPATH" || strings.Join(cfg.HeldKeys, ",") != "tools.pass_env" {
		t.Errorf("passed on %v, held %v", cfg.PassEnv, cfg.HeldKeys)
	}
	if err := TrustProject(root, cfg.ProjectHash); err != nil {
		t.Fatal(err)
	}
	if cfg, err = Load([]string{"--root", root}); err != nil || strings.Join(cfg.PassEnv, ",") != "GOPATH,JAVA_HOME" {
		t.Errorf("a trusted project passed on %v (%v)", cfg.PassEnv, err)
	}
}

func TestAVariableIsPassedOnByNameOnly(t *testing.T) {
	user := fakeHome(t)
	if _, _, err := Set(t.TempDir(), "tools.pass_env", "GOFLAGS=-v"); err == nil || !strings.Contains(err.Error(), "the name alone") {
		t.Errorf("a value was written as a name: %v", err)
	}
	writeSettings(t, filepath.Join(user, "settings.yaml"), "tools:\n  pass_env: ['A B']\n")
	if _, err := Load(nil); err == nil || !strings.Contains(err.Error(), "tools.pass_env") {
		t.Errorf("the loader took it: %v", err)
	}
}
