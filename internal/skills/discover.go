package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Catalog is the skills visible to one run; warnings do not prevent other skills from loading.
type Catalog struct {
	Skills   []Skill
	Warnings []error
}

// Load discovers skills below $YKODE_HOME/skills. Projects opt in by invoking one explicitly.
func Load(globalDir string) Catalog {
	var catalog Catalog
	if globalDir == "" {
		return catalog
	}
	base, err := filepath.Abs(globalDir)
	if err != nil {
		catalog.Warnings = append(catalog.Warnings, fmt.Errorf("%s: %w", globalDir, err))
		return catalog
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			catalog.Warnings = append(catalog.Warnings, fmt.Errorf("%s: %w", base, err))
		}
		return catalog
	}
	defer func() { _ = root.Close() }()
	catalog.walk(root, "skills", base, make(map[string]string))
	return catalog
}

// walk reads one directory, treating a SKILL.md as the root and not descending into that skill.
func (c *Catalog) walk(root *os.Root, dir, base string, seen map[string]string) {
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			c.warn(filepath.Join(base, filepath.FromSlash(dir)), err)
		}
		return
	}
	skillPath := path.Join(dir, "SKILL.md")
	if info, err := root.Lstat(skillPath); err == nil {
		if info.Mode().IsRegular() {
			c.read(root, skillPath, base, seen)
			return
		}
		if !info.IsDir() {
			// a link could lead anywhere, so it is not followed; the skills below it still load
			c.warn(filepath.Join(base, filepath.FromSlash(skillPath)), errors.New("not a regular file, so it was skipped"))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		c.warn(filepath.Join(base, filepath.FromSlash(skillPath)), err)
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		name := entry.Name()
		if name == "SKILL.md" || strings.HasPrefix(name, ".") || name == "node_modules" ||
			entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		child := path.Join(dir, name)
		if entry.IsDir() {
			c.walk(root, child, base, seen)
			continue
		}
		if dir == "skills" && entry.Type().IsRegular() && strings.HasSuffix(name, ".md") {
			c.read(root, child, base, seen)
		}
	}
}

// read parses one file and keeps the first skill with a given name.
func (c *Catalog) read(root *os.Root, name, base string, seen map[string]string) {
	display := filepath.Join(base, filepath.FromSlash(name))
	raw, err := root.ReadFile(name)
	if err != nil {
		c.warn(display, err)
		return
	}
	skill, err := parse(raw, display)
	if err != nil {
		c.Warnings = append(c.Warnings, err)
		return
	}
	if previous, exists := seen[skill.Name]; exists {
		c.Warnings = append(c.Warnings,
			fmt.Errorf("%s: skill %q collides with %s; keeping the first", display, skill.Name, previous))
		return
	}
	seen[skill.Name] = display
	c.Skills = append(c.Skills, skill)
}

func (c *Catalog) warn(path string, err error) {
	c.Warnings = append(c.Warnings, fmt.Errorf("%s: %w", path, err))
}
