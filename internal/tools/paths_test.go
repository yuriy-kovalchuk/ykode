package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) (root *os.Root, dir string) {
	t.Helper()
	return treeFixture(t, map[string]string{"inside.txt": "inside\n"})
}

func TestResolveTarget(t *testing.T) {
	root := "/home/u/project"
	cases := []struct {
		raw      string
		resolved string
		outside  bool
	}{
		{"", "/home/u/project", false},
		{".", "/home/u/project", false},
		{"src/main.go", "/home/u/project/src/main.go", false},
		{"./src/main.go", "/home/u/project/src/main.go", false},
		{"src/../main.go", "/home/u/project/main.go", false},
		{"../notes.md", "/home/u/notes.md", true},
		{"src/../../notes.md", "/home/u/notes.md", true},
		{"/home/u/project/x", "/home/u/project/x", false},
		{"/etc/hosts", "/etc/hosts", true},
		{"..", "/home/u", true},
	}
	for _, c := range cases {
		got, outside := resolveTarget(c.raw, root)
		if got != c.resolved || outside != c.outside {
			t.Errorf("%q: got (%s, outside=%v), want (%s, outside=%v)",
				c.raw, got, outside, c.resolved, c.outside)
		}
	}
}

func TestAReadInsideTheRootWorks(t *testing.T) {
	root, dir := setup(t)
	read := NewReadFile(root, dir)
	out, err := read.Run(context.Background(), json.RawMessage(`{"path":"inside.txt"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "inside") {
		t.Fatalf("result = %q", out)
	}
}

// a file tool never leaves the project root, and says so rather than asking
func TestAReadOutsideTheRootIsRefused(t *testing.T) {
	root, dir := setup(t)
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.txt"), []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := NewReadFile(root, dir)
	if _, err := read.Run(context.Background(), json.RawMessage(`{"path":"../outside.txt"}`)); err == nil ||
		!strings.Contains(err.Error(), "outside the project root") {
		t.Fatalf("error = %v, want it to say the path is outside the root", err)
	}
}

func TestAWriteOutsideTheRootIsRefused(t *testing.T) {
	root, dir := setup(t)
	write := NewWriteFile(root, dir)
	args, err := json.Marshal(map[string]string{"path": "../outside.md", "content": "written\n"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write.Run(context.Background(), args); err == nil ||
		!strings.Contains(err.Error(), "outside the project root") {
		t.Fatalf("error = %v, want it to say the path is outside the root", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "outside.md")); err == nil {
		t.Error("a refused write created the file anyway")
	}
}

func TestInProjectSymlinkCannotEscape(t *testing.T) {
	root, dir := setup(t)
	if err := os.Symlink(filepath.Join(filepath.Dir(dir), "secret.txt"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	read := NewReadFile(root, dir)
	if _, err := read.Run(context.Background(), json.RawMessage(`{"path":"link"}`)); err == nil {
		t.Fatal("a symlink inside the root pointed outside it and the read succeeded")
	}
}

func TestFileResultsShowPathsTheModelCanReuse(t *testing.T) {
	root, dir := treeFixture(t, map[string]string{"src/a.txt": "one\ntwo\n"})
	edited := runTool(t, NewEditFile(root, dir), `{"path":"src/a.txt","edits":[{"old_text":"two","new_text":"THREE"}]}`)
	wrote := runTool(t, NewWriteFile(root, dir), `{"path":"src/a.txt","content":"four\n"}`)
	for _, got := range []string{edited, wrote} {
		if !strings.Contains(got, "src/a.txt") {
			t.Errorf("result must name the project-relative path the next call takes:\n%s", got)
		}
		if strings.Contains(got, dir) {
			t.Errorf("a path under the root must not be printed as an absolute one:\n%s", got)
		}
	}
}

// read as written, a slashless root path would nest a copy of the root inside the project
func TestARootPathWithoutItsLeadingSlashIsTheRoot(t *testing.T) {
	root := "/private/var/folders/xy/T/run-1/project"
	for raw, want := range map[string]string{
		"private/var/folders/xy/T/run-1/project/index.html": root + "/index.html",
		"private/var/folders/xy/T/run-1/project":            root,
		"index.html":                                        root + "/index.html",
		"private/notes.txt":                                 root + "/private/notes.txt", // a real folder that only starts the same way
	} {
		got, outside := resolveTarget(raw, root)
		if got != want || outside {
			t.Errorf("resolveTarget(%q) = %q (outside %v), want %q inside", raw, got, outside, want)
		}
	}
	if got, _ := resolveTarget("etc/passwd", "/"); got != "/etc/passwd" {
		t.Errorf("a root of / changed how a relative path reads: %q", got)
	}
}

// end to end: the slip lands the file in the project, where the user asked for it
func TestAWriteToTheRootWithoutItsSlashLandsInTheProject(t *testing.T) {
	root, dir := treeFixture(t, map[string]string{})
	out, err := NewWriteFile(root, dir).Run(context.Background(),
		[]byte(`{"path":"`+strings.TrimPrefix(dir, "/")+`/index.html","content":"<p>hi</p>"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		t.Errorf("index.html is not at the project root (%v); the tool said: %s", err, out)
	}
	if !strings.Contains(out, "created index.html") {
		t.Errorf("the reply does not name the project-relative path: %s", out)
	}
}

// a root reached through a symlink has a second name, the one pwd prints, and both mean the project
func TestAPathUnderTheRootsRealLocationIsInside(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, link := filepath.Join(base, "real"), filepath.Join(base, "link")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{filepath.Join(real, "in.txt"): "inside\n", filepath.Join(base, "out.txt"): "outside\n"} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(link)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	read := NewReadFile(root, link)
	if out := runTool(t, read, `{"path":"`+filepath.Join(real, "in.txt")+`"}`); !strings.Contains(out, "inside") {
		t.Errorf("read %q", out)
	}
	if _, err := read.Run(context.Background(), json.RawMessage(`{"path":"`+filepath.Join(base, "out.txt")+`"}`)); err == nil {
		t.Error("a file beside the project was read")
	}
}
