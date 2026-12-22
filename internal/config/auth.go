package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/home"
)

const litellmCredential = "litellm"

type authCredential struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// credentialFor is the entry one server's key is kept under, so it is never sent to another
func credentialFor(baseURL string) string {
	if baseURL == "" {
		return litellmCredential
	}
	return litellmCredential + "@" + serverOf(baseURL)
}

// serverOf is the scheme, host and port of a URL: what a key belongs to, whatever path follows
func serverOf(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" {
		return strings.TrimSuffix(baseURL, "/")
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(u.Scheme)]
	}
	return strings.ToLower(u.Scheme) + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// SameServer says two base URLs name one server, so a key for the first may go to the second
func SameServer(a, b string) bool { return serverOf(a) == serverOf(b) }

// applyAuth gives a stored credential for this server precedence over the environment fallback.
func (c *Config) applyAuth() error {
	key, err := StoredAPIKey(home.AuthFile(), c.BaseURL)
	if err == nil && key != "" {
		c.APIKey = key
	}
	return err
}

// APIKeyFor is what a run at this server would send: its stored key, else the environment's
func APIKeyFor(baseURL string) (Secret, error) {
	key, err := StoredAPIKey(home.AuthFile(), baseURL)
	if err != nil || key != "" {
		return key, err
	}
	return Secret(os.Getenv("LOCAL_LLM_API_KEY")), nil
}

// StoredAPIKey reads a server's key from a credential file; one saved before keys named a server fits any
func StoredAPIKey(path, baseURL string) (Secret, error) {
	entries, err := readAuthEntries(path)
	if err != nil {
		return "", err
	}
	raw, ok := entries[credentialFor(baseURL)]
	if !ok {
		raw, ok = entries[litellmCredential]
	}
	if !ok {
		return "", nil
	}
	var credential authCredential
	if err := json.Unmarshal(raw, &credential); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if credential.Type != "api_key" {
		return "", fmt.Errorf("read %s: litellm credential must have type api_key", path)
	}
	return Secret(credential.Key), nil
}

// BindStoredKey ties a key that names no server to the one it was used with, before a run moves to another
func BindStoredKey(baseURL string) error {
	entries, err := readAuthEntries(home.AuthFile())
	if err != nil {
		return err
	}
	raw, unbound := entries[litellmCredential]
	if !unbound {
		return nil
	}
	if _, taken := entries[credentialFor(baseURL)]; !taken {
		entries[credentialFor(baseURL)] = raw
	}
	delete(entries, litellmCredential)
	return writeAuthEntries(entries)
}

// readAuthEntries reads user-level credentials without resolving any secret values.
func readAuthEntries(path string) (map[string]json.RawMessage, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if entries == nil {
		return nil, fmt.Errorf("parse %s: expected a JSON object", path)
	}
	return entries, nil
}

// SaveAPIKey stores one server's key in the user-level auth file, never in the project.
func SaveAPIKey(root, baseURL, key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("API key is empty")
	}
	if err := refuseProjectAuth(root); err != nil {
		return err
	}
	entries, err := readAuthEntries(home.AuthFile())
	if err != nil {
		return err
	}
	if entries == nil {
		entries = make(map[string]json.RawMessage)
	}
	credential, err := json.Marshal(authCredential{Type: "api_key", Key: key})
	if err != nil {
		return err
	}
	delete(entries, litellmCredential) // a key that fits any server is replaced, as it always was
	entries[credentialFor(baseURL)] = credential
	return writeAuthEntries(entries)
}

func writeAuthEntries(entries map[string]json.RawMessage) error {
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return writeAuthFile(raw)
}

// refuseProjectAuth keeps a custom YKODE_HOME from turning the project folder into a credential store.
func refuseProjectAuth(root string) error {
	project, err := filepath.Abs(filepath.Join(root, ".ykode"))
	if err != nil {
		return err
	}
	auth, err := filepath.Abs(home.AuthFile())
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(project, auth)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil
	}
	return errors.New("refusing to save an API key in the project's .ykode folder")
}

// writeAuthFile replaces the credential file atomically with owner-only permissions.
func writeAuthFile(raw []byte) error {
	path := home.AuthFile()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".auth-*.tmp")
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("protect %s: %w", name, err)
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
