package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/home"
)

func TestAStoredAPIKeyTakesPrecedenceOverTheEnvironment(t *testing.T) {
	dir := fakeHome(t)
	t.Setenv("LOCAL_LLM_API_KEY", "sk-environment")
	body := `{"litellm":{"type":"api_key","key":"sk-stored"}}`
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "sk-stored" {
		t.Error("the user-level credential did not take precedence over the environment")
	}
}

func TestSaveAPIKeyWritesOnlyAProtectedUserCredentialFile(t *testing.T) {
	dir := fakeHome(t)
	authPath := filepath.Join(dir, "auth.json")
	other := `{"type":"api_key","key":"other-provider"}`
	if err := os.WriteFile(authPath, []byte(`{"other":`+other+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()

	if err := SaveAPIKey(root, "", "sk-entered"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(authPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("auth.json permissions = %o, want 600", got)
	}
	raw, err := os.ReadFile(authPath)
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	var credential authCredential
	if err := json.Unmarshal(entries[litellmCredential], &credential); err != nil {
		t.Fatal(err)
	}
	if credential.Type != "api_key" || credential.Key != "sk-entered" {
		t.Error("the LiteLLM credential was not saved in the expected shape")
	}
	var preserved map[string]any
	if err := json.Unmarshal(entries["other"], &preserved); err != nil {
		t.Fatal(err)
	}
	if preserved["key"] != "other-provider" {
		t.Error("saving one provider removed another provider's credential")
	}
	if _, err := os.Stat(filepath.Join(root, ".ykode", "auth.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the credential was written inside the project")
	}
}

func TestSaveAPIKeyRefusesTheProjectCredentialFolder(t *testing.T) {
	root := t.TempDir()
	t.Setenv("YKODE_HOME", filepath.Join(root, ".ykode"))
	home.Reset()
	t.Cleanup(home.Reset)

	err := SaveAPIKey(root, "", "sk-test")
	if err == nil || !strings.Contains(err.Error(), "project's .ykode") {
		t.Fatalf("SaveAPIKey() error = %v, want a project-path refusal", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".ykode", "auth.json")); !errors.Is(statErr, os.ErrNotExist) {
		t.Error("a refused save created the project credential file")
	}
}

func TestMalformedAuthFileDoesNotEchoTheCredential(t *testing.T) {
	dir := fakeHome(t)
	const secret = "sk-should-not-appear"
	body := `{"litellm":{"type":"api_key","key":"` + secret + `"`
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(nil)
	if err == nil {
		t.Fatal("a malformed auth.json was accepted")
	}
	if strings.Contains(err.Error(), secret) {
		t.Error("a malformed credential file echoed its contents")
	}
}

func TestASavedKeyGoesOnlyToItsServer(t *testing.T) {
	fakeHome(t)
	t.Setenv("LOCAL_LLM_API_KEY", "")
	if err := SaveAPIKey(t.TempDir(), "https://proxy.example/v1", "sk-proxy"); err != nil {
		t.Fatal(err)
	}
	for url, want := range map[string]Secret{
		"https://proxy.example/v1": "sk-proxy", "https://PROXY.example:443": "sk-proxy",
		"http://proxy.example/v1": "", "https://proxy.example.evil/v1": "", "http://127.0.0.1:8080/v1": "",
	} {
		cfg, err := Load([]string{"--base-url", url})
		if err != nil {
			t.Fatal(err)
		}
		if cfg.APIKey != want {
			t.Errorf("%s: key %v, want %v", url, cfg.APIKey, want)
		}
	}
}

func TestAnOlderKeyStaysWithTheServerItWasUsedWith(t *testing.T) {
	dir := fakeHome(t)
	writeSettings(t, filepath.Join(dir, "auth.json"), `{"litellm":{"type":"api_key","key":"sk-old"}}`)
	if key, err := APIKeyFor("http://a:1/v1"); err != nil || key != "sk-old" {
		t.Fatalf("an older key no longer works: %v, %v", key, err)
	}
	if err := BindStoredKey("http://a:1/v1"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCAL_LLM_API_KEY", "")
	if a, _ := APIKeyFor("http://a:1"); a != "sk-old" {
		t.Error("the key was lost to its own server")
	}
	if b, _ := APIKeyFor("http://b:1"); b != "" {
		t.Error("the key follows the run to another server")
	}
}
