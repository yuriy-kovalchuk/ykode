package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestParseSkillReadsFrontmatterAndBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release", "SKILL.md")
	raw := `---
name: release
description: >-
  Run the release checklist.
  Use when shipping.
---
# Release

Run ./scripts/release.sh
`
	skill, err := parse([]byte(raw), path)
	if err != nil {
		t.Fatal(err)
	}
	if skill.Name != "release" || !strings.Contains(skill.Description, "release checklist") ||
		!strings.Contains(skill.Description, "Use when shipping") {
		t.Fatalf("skill metadata = %+v", skill)
	}
	if skill.Body != "# Release\n\nRun ./scripts/release.sh" {
		t.Errorf("body = %q", skill.Body)
	}
	if skill.Path != path {
		t.Errorf("skill path = %q, want %q", skill.Path, path)
	}
}

func TestParseSkillUsesThePortableNameFallback(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct {
		path string
		want string
	}{
		{filepath.Join(dir, "release", "SKILL.md"), "release"},
		{filepath.Join(dir, "review.md"), "review"},
	} {
		raw := "---\ndescription: A useful skill.\n---\nBody.\n"
		skill, err := parse([]byte(raw), test.path)
		if err != nil {
			t.Fatal(err)
		}
		if skill.Name != test.want {
			t.Errorf("%s name = %q, want %q", test.path, skill.Name, test.want)
		}
	}
}

func TestParseSkillRejectsInvalidFiles(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want string
	}{
		{"missing frontmatter", "# No metadata\n", "frontmatter"},
		{"unterminated frontmatter", "---\nname: release\n", "unterminated"},
		{"missing description", "---\nname: release\n---\nBody\n", "description"},
		{"invalid name", "---\nname: Bad_Name\ndescription: Valid.\n---\nBody\n", "name"},
		{"invalid yaml", "---\nname: [\n---\nBody\n", "frontmatter"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parse([]byte(test.raw), filepath.Join(t.TempDir(), "SKILL.md")); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("parse error = %v, want text %q", err, test.want)
			}
		})
	}
}

func TestParseSkillDoesNotEchoInvalidFrontmatter(t *testing.T) {
	const secret = "sk-should-not-appear"
	raw := "---\ndescription: \"" + secret + "\n---\nBody\n"
	_, err := parse([]byte(raw), filepath.Join(t.TempDir(), "SKILL.md"))
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("parse error disclosed frontmatter content: %v", err)
	}
}

func TestParseSkillEnforcesDescriptionLength(t *testing.T) {
	raw := "---\nname: release\ndescription: " + strings.Repeat("x", maxDescriptionLength+1) + "\n---\nBody\n"
	if _, err := parse([]byte(raw), filepath.Join(t.TempDir(), "SKILL.md")); err == nil ||
		!strings.Contains(err.Error(), "description exceeds") {
		t.Fatalf("parse error = %v, want the description limit", err)
	}
}
