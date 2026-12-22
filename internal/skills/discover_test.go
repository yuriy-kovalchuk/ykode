package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFindsNestedAndStandaloneSkills(t *testing.T) {
	global := t.TempDir()
	writeSkill(t, filepath.Join(global, "skills", "nested", "release", "SKILL.md"), `---
name: release
description: Run the release checklist.
---
Release body.
`)
	writeSkill(t, filepath.Join(global, "skills", "review.md"), `---
name: review
description: Review a change.
---
Review body.
`)

	catalog := Load(global)
	if len(catalog.Warnings) != 0 {
		t.Fatalf("Load warnings = %v", catalog.Warnings)
	}
	if len(catalog.Skills) != 2 {
		t.Fatalf("loaded %d skills, want two: %+v", len(catalog.Skills), catalog.Skills)
	}
	byName := make(map[string]Skill)
	for _, skill := range catalog.Skills {
		byName[skill.Name] = skill
	}
	if byName["release"].Body != "Release body." || byName["review"].Body != "Review body." {
		t.Errorf("skill bodies were not captured: %+v", byName)
	}
	for name, skill := range byName {
		if !strings.HasPrefix(skill.Path, filepath.Join(global, "skills")+string(os.PathSeparator)) {
			t.Errorf("%s was loaded from outside the global skills folder: %s", name, skill.Path)
		}
	}
}

func TestLoadDoesNotReadProjectSkillDirectories(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeSkill(t, filepath.Join(project, ".ykode", "skills", "project-only", "SKILL.md"), `---
name: project-only
description: A project-local skill.
---
Project body.
`)

	catalog := Load(global)
	if len(catalog.Skills) != 0 {
		t.Fatalf("project-local skill was loaded: %+v", catalog.Skills)
	}
}

func TestLoadStopsAtASkillRoot(t *testing.T) {
	global := t.TempDir()
	writeSkill(t, filepath.Join(global, "skills", "root", "SKILL.md"), `---
name: root
description: The root skill.
---
Root body.
`)
	writeSkill(t, filepath.Join(global, "skills", "root", "nested", "SKILL.md"), `---
name: nested
description: A nested skill that must not be loaded.
---
Nested body.
`)

	catalog := Load(global)
	if len(catalog.Skills) != 1 || catalog.Skills[0].Name != "root" {
		t.Fatalf("skills = %+v, want only the root skill", catalog.Skills)
	}
}

func TestLoadKeepsTheFirstCollisionAndWarns(t *testing.T) {
	global := t.TempDir()
	writeSkill(t, filepath.Join(global, "skills", "first", "SKILL.md"), `---
name: shared
description: The first skill.
---
First body.
`)
	writeSkill(t, filepath.Join(global, "skills", "second", "SKILL.md"), `---
name: shared
description: The second skill.
---
Second body.
`)
	writeSkill(t, filepath.Join(global, "skills", "invalid", "SKILL.md"), `---
name: invalid
---
No description.
`)

	catalog := Load(global)
	if len(catalog.Skills) != 1 || catalog.Skills[0].Body != "First body." {
		t.Fatalf("skills = %+v, want the first collision winner", catalog.Skills)
	}
	if len(catalog.Warnings) != 2 {
		t.Fatalf("warnings = %v, want collision and invalid-skill warnings", catalog.Warnings)
	}
}

func TestLoadSkipsSymlinks(t *testing.T) {
	global, outside := t.TempDir(), t.TempDir()
	writeSkill(t, filepath.Join(outside, "outside", "SKILL.md"), `---
name: outside
description: Must not be loaded.
---
Outside body.
`)
	if err := os.MkdirAll(filepath.Join(global, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "outside"),
		filepath.Join(global, "skills", "linked")); err != nil {
		t.Fatal(err)
	}

	catalog := Load(global)
	if len(catalog.Skills) != 0 {
		t.Fatalf("a symlinked skill escaped the global folder: %+v", catalog.Skills)
	}
}

func TestLoadDoesNotFollowTheSkillsRootSymlink(t *testing.T) {
	global, outside := t.TempDir(), t.TempDir()
	writeSkill(t, filepath.Join(outside, "skills", "outside", "SKILL.md"), `---
name: outside
description: Must not be loaded.
---
Outside body.
`)
	if err := os.Symlink(filepath.Join(outside, "skills"), filepath.Join(global, "skills")); err != nil {
		t.Fatal(err)
	}

	catalog := Load(global)
	if len(catalog.Skills) != 0 {
		t.Fatalf("the skills root symlink escaped its root: %+v", catalog.Skills)
	}
}

func TestLoadAMissingSkillsFolderIsQuiet(t *testing.T) {
	catalog := Load(t.TempDir())
	if len(catalog.Skills) != 0 || len(catalog.Warnings) != 0 {
		t.Fatalf("missing folder produced %+v", catalog)
	}
}

func TestALinkedSkillFileDoesNotHideTheSkillsBelowIt(t *testing.T) {
	global := t.TempDir()
	writeSkill(t, filepath.Join(global, "skills", "release", "SKILL.md"), "---\nname: release\ndescription: d\n---\nbody\n")
	if err := os.Symlink("nowhere", filepath.Join(global, "skills", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	catalog := Load(global)
	if len(catalog.Skills) != 1 || len(catalog.Warnings) != 1 {
		t.Errorf("%d skills and warnings %v, want the one below and a word about the link", len(catalog.Skills), catalog.Warnings)
	}
}
