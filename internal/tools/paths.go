package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// resolveTarget makes a model-supplied path absolute, and says whether it left the project root.
func resolveTarget(raw, root string) (abs string, outside bool) {
	p := strings.TrimSpace(raw)
	switch {
	case p == "" || p == ".":
		abs = root
	case filepath.IsAbs(p):
		abs = filepath.Clean(p)
	case rootWithoutSlash(p, root):
		// a model copying the root from its environment sometimes drops the leading slash
		abs = filepath.Clean(string(filepath.Separator) + p)
	default:
		abs = filepath.Clean(filepath.Join(root, p))
	}
	return abs, !within(root, abs)
}

// rootWithoutSlash says p is the absolute root, or a path under it, written without its leading slash.
func rootWithoutSlash(p, root string) bool {
	if !filepath.IsAbs(root) {
		return false
	}
	bare := strings.TrimPrefix(filepath.Clean(root), string(filepath.Separator))
	if bare == "" {
		return false // the root is "/" itself: every relative path would match
	}
	return p == bare || strings.HasPrefix(p, bare+string(filepath.Separator))
}

func within(root, path string) bool {
	if path == root {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(root, sep) {
		root += sep
	}
	return strings.HasPrefix(path, root)
}

// scope is the file handle the file tools share: the one Root they may not leave.
type scope struct {
	root   *os.Root
	dir    string // absolute project root
	budget int    // bytes one result may use; 0 means defaultResultBytes
}

// aim leaves room for the note that explains a cut, by way of the one arithmetic every caller uses.
func (s scope) aim() int { return resultCap(s.budget) }

// handle addresses one file as a name inside the project Root.
type handle struct {
	root *os.Root
	name string
}

// close is here so a caller's defer reads the same whatever the handle holds; there is nothing to release.
func (h handle) close() {}

// shown is the handle's own path as the model should repeat it, project-relative.
func (h handle) shown() string { return h.name }

// throughRealRoot reads a path under the root's real location, which pwd prints when the root is a symlink
func (s scope) throughRealRoot(abs string) (string, bool) {
	real, err := filepath.EvalSymlinks(s.dir)
	if err != nil || !within(real, abs) {
		return abs, true
	}
	return filepath.Join(s.dir, strings.TrimPrefix(abs, real)), false
}

// open resolves raw into a name inside the Root; a path outside the project is refused, not asked about.
func (s scope) open(_ context.Context, raw string) (handle, error) {
	abs, outside := resolveTarget(raw, s.dir)
	if outside {
		abs, outside = s.throughRealRoot(abs)
	}
	if outside {
		return handle{}, fmt.Errorf("%q is outside the project root (%s); file tools stay inside it, "+
			"and a path the model must reach belongs in the project or in exec_command", abs, s.dir)
	}
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil {
		return handle{}, fmt.Errorf("path %q: %w", raw, err)
	}
	return handle{root: s.root, name: rel}, nil
}
