package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fileInfo(t *testing.T, path string) *syscall.Stat_t {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t)
}

func TestAWriteSwapsTheFileInWholeAndKeepsItsMode(t *testing.T) {
	root, dir := treeFixture(t, map[string]string{"run.sh": "old\n"})
	path := filepath.Join(dir, "run.sh")
	if err := os.Chmod(path, 0o750); err != nil {
		t.Fatal(err)
	}
	open, err := os.Open(path) // whoever has the old file open keeps reading the old text
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	before := fileInfo(t, path).Ino
	runTool(t, NewWriteFile(root, dir), `{"path":"run.sh","content":"new\n"}`)

	if data, _ := os.ReadFile(path); string(data) != "new\n" {
		t.Errorf("file = %q", data)
	}
	held := make([]byte, 8)
	if n, _ := open.Read(held); string(held[:n]) != "old\n" || fileInfo(t, path).Ino == before {
		t.Errorf("the old file was written over in place: %q", held[:n])
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o750 {
		t.Errorf("mode = %v, want the old one", info.Mode())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("a temporary file was left behind: %v", entries)
	}
}

func TestAWriteThroughALinkKeepsTheLink(t *testing.T) {
	root, dir := treeFixture(t, map[string]string{"real.txt": "old\n", "first.txt": "old\n"})
	soft, hard := filepath.Join(dir, "soft.txt"), filepath.Join(dir, "second.txt")
	if err := os.Symlink("real.txt", soft); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, "first.txt"), hard); err != nil {
		t.Fatal(err)
	}
	runTool(t, NewWriteFile(root, dir), `{"path":"soft.txt","content":"new\n"}`)
	runTool(t, NewEditFile(root, dir), `{"path":"second.txt","old_string":"old","new_string":"new"}`)

	if fileInfo(t, soft).Mode&syscall.S_IFMT != syscall.S_IFLNK || fileInfo(t, hard).Nlink != 2 {
		t.Error("a write cut a link")
	}
	for _, name := range []string{"real.txt", "first.txt"} {
		if data, _ := os.ReadFile(filepath.Join(dir, name)); string(data) != "new\n" {
			t.Errorf("%s = %q", name, data)
		}
	}
}

func TestAReadOnlyFileIsStillRefused(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anything")
	}
	root, dir := treeFixture(t, map[string]string{"locked.txt": "old\n"})
	path := filepath.Join(dir, "locked.txt")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := NewWriteFile(root, dir).Run(context.Background(), json.RawMessage(`{"path":"locked.txt","content":"new"}`)); err == nil {
		t.Error("a rename went round the file's own permission")
	}
	if data, _ := os.ReadFile(path); string(data) != "old\n" {
		t.Errorf("file = %q", data)
	}
}

func TestAFileInAFolderThatTakesNoNewOnesIsStillWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anything")
	}
	root, dir := treeFixture(t, map[string]string{"sub/a.txt": "old\n"})
	sub := filepath.Join(dir, "sub")
	if err := os.Chmod(sub, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })
	runTool(t, NewWriteFile(root, dir), `{"path":"sub/a.txt","content":"new\n"}`)
	if data, _ := os.ReadFile(filepath.Join(sub, "a.txt")); string(data) != "new\n" {
		t.Errorf("file = %q", data)
	}
}

// opening a pipe waits for its other end, which no cancel reaches
func TestAPipeIsRefusedRatherThanWaitedOn(t *testing.T) {
	root, dir := treeFixture(t, nil)
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for tool, args := range map[Tool]string{
		NewReadFile(root, dir):  `{"path":"pipe"}`,
		NewWriteFile(root, dir): `{"path":"pipe","content":"x"}`,
		NewEditFile(root, dir):  `{"path":"pipe","old_string":"a","new_string":"b"}`,
	} {
		done := make(chan error, 1)
		go func() {
			_, err := tool.Run(context.Background(), json.RawMessage(args))
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), "not a regular file") {
				t.Errorf("%s: %v", tool.Name(), err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s is still waiting on the pipe", tool.Name())
		}
	}
}
