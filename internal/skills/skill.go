// Package skills loads the user's markdown skill catalog.
package skills

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	maxNameLength        = 64
	maxDescriptionLength = 1024
)

// Skill is one markdown skill, with its body captured when the catalog is loaded.
type Skill struct {
	Name        string
	Description string
	Path        string
	Body        string
}

type frontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// parse reads the portable name and description fields and keeps the markdown body for explicit invocation.
func parse(raw []byte, path string) (Skill, error) {
	front, body, err := splitFrontmatter(string(raw))
	if err != nil {
		return Skill{}, fmt.Errorf("%s: %w", path, err)
	}
	var meta frontmatter
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		return Skill{}, fmt.Errorf("%s: invalid YAML frontmatter", path)
	}
	name := strings.TrimSpace(meta.Name)
	if name == "" {
		base := filepath.Base(path)
		if base == "SKILL.md" {
			name = filepath.Base(filepath.Dir(path))
		} else {
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
	}
	description := strings.TrimSpace(meta.Description)
	if description == "" {
		return Skill{}, fmt.Errorf("%s: description is required", path)
	}
	if err := validateName(name); err != nil {
		return Skill{}, fmt.Errorf("%s: %w", path, err)
	}
	if utf8.RuneCountInString(description) > maxDescriptionLength {
		return Skill{}, fmt.Errorf("%s: description exceeds %d characters", path, maxDescriptionLength)
	}
	return Skill{
		Name:        name,
		Description: description,
		Path:        path,
		Body:        body,
	}, nil
}

// splitFrontmatter separates YAML metadata from the markdown body.
func splitFrontmatter(raw string) (string, string, error) {
	raw = strings.TrimPrefix(raw, "\uFEFF")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return "", "", errors.New("missing YAML frontmatter")
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] != "---" && lines[i] != "..." {
			continue
		}
		front := strings.Join(lines[1:i], "\n")
		body := strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
		return front, body, nil
	}
	return "", "", errors.New("unterminated YAML frontmatter")
}

// validateName applies the portable Agent Skills name rules.
func validateName(name string) error {
	if name == "" {
		return errors.New("name is required")
	}
	if len(name) > maxNameLength {
		return fmt.Errorf("name exceeds %d characters", maxNameLength)
	}
	if strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") || strings.Contains(name, "--") {
		return errors.New("name must not start or end with a hyphen or contain consecutive hyphens")
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return errors.New("name must contain only lowercase letters, numbers, and hyphens")
		}
	}
	return nil
}
