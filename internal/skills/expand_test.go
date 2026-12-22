package skills

import (
	"strings"
	"testing"
)

func TestExpandLeavesAnOrdinaryPromptUntouched(t *testing.T) {
	prompt := "please review this change"
	got, err := Expand(prompt, []Skill{{Name: "release", Body: "Release body."}})
	if err != nil || got != prompt {
		t.Fatalf("Expand() = (%q, %v), want the original prompt", got, err)
	}
}

func TestExpandLoadsTheSelectedSkillAndArguments(t *testing.T) {
	catalog := []Skill{{
		Name:        "release",
		Description: "Run the release checklist.",
		Path:        "/home/me/.ykode/skills/release/SKILL.md",
		Body:        "# Release\n\nRun ./scripts/release.sh",
	}}
	got, err := Expand("/skill:release publish report.pdf", catalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<skill name="release" location="/home/me/.ykode/skills/release/SKILL.md">`,
		"# Release\n\nRun ./scripts/release.sh",
		"publish report.pdf",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expanded prompt missing %q:\n%s", want, got)
		}
	}
}

func TestExpandRejectsUnknownAndEmptySkillNames(t *testing.T) {
	catalog := []Skill{{Name: "release", Body: "Release body."}}
	for _, test := range []struct {
		prompt string
		want   string
	}{
		{"/skill:missing", "unknown skill"},
		{"/skill:", "usage"},
	} {
		if _, err := Expand(test.prompt, catalog); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("Expand(%q) error = %v, want %q", test.prompt, err, test.want)
		}
	}
}

func TestListSortsTheCatalogWithoutLoadingBodies(t *testing.T) {
	catalog := []Skill{
		{Name: "zeta", Description: "Last skill.", Body: "do not show this body"},
		{Name: "alpha", Description: "First skill.\nWith details.", Body: "or this one"},
	}
	got := List(catalog)
	if strings.Index(got, "/skill:alpha") > strings.Index(got, "/skill:zeta") {
		t.Errorf("skills are not sorted:\n%s", got)
	}
	if !strings.Contains(got, "First skill. With details.") {
		t.Errorf("description was not flattened for one row:\n%s", got)
	}
	for _, body := range []string{"do not show this body", "or this one"} {
		if strings.Contains(got, body) {
			t.Errorf("List exposed a skill body %q:\n%s", body, got)
		}
	}
	if got := List(nil); got != "skills: none found\n" {
		t.Errorf("empty List() = %q", got)
	}
}
