package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAWriteDoesNotReplaceAFileWhoseOldContentsCannotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the permission this test relies on")
	}
	root, dir := treeFixture(t, map[string]string{"note.txt": "original secret"})
	name := filepath.Join(dir, "note.txt")
	if err := os.Chmod(name, 0o200); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(name, 0o600)

	tool := NewWriteFile(root, dir)
	_, err := tool.Run(context.Background(), json.RawMessage(`{"path":"note.txt","content":"replacement"}`))
	if err == nil {
		t.Fatal("a write proceeded after the pre-write read failed")
	}
	if err := os.Chmod(name, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original secret" {
		t.Errorf("the original file was lost: %q", data)
	}
}

func TestAWriteWithNoChangeDoesNotReportAnEarlierWrite(t *testing.T) {
	root, dir := treeFixture(t, map[string]string{"note.txt": "one\n"})
	tool := NewWriteFile(root, dir)
	ctx := context.Background()

	write := func(content string) {
		t.Helper()
		args, err := json.Marshal(map[string]string{"path": "note.txt", "content": content})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tool.Run(ctx, args); err != nil {
			t.Fatal(err)
		}
	}

	write("two\n")
	if tool.LastDetail().Change == "" {
		t.Fatal("a write that changed the file left no change to show the screen")
	}
	write("two\n") // same text: nothing changed, so nothing is worth logging
	if tool.LastDetail().Change != "" {
		t.Errorf("the unchanged write reports an earlier write's change:\n%s", tool.LastDetail().Change)
	}
}
