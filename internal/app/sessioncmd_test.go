package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

func TestSessionCommandSearchesAndBranchesWithJSON(t *testing.T) {
	homeDir, _ := scratchHome(t)
	dir := filepath.Join(homeDir, "sessions")
	log := session.New(dir, "s20260101-120000", "/project")
	for _, content := range []string{"hello needle", "answer"} {
		if err := log.Append(llm.Message{Role: "user", Content: content}); err != nil {
			t.Fatal(err)
		}
	}

	var output bytes.Buffer
	if err := runSessionCommand([]string{"search", "--json", "NEEDLE"}, &output, io.Discard); err != nil {
		t.Fatal(err)
	}
	var matches []session.Match
	if err := json.Unmarshal(output.Bytes(), &matches); err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Message != 0 || matches[0].Root != "/project" {
		t.Fatalf("unexpected search output: %+v", matches)
	}

	output.Reset()
	if err := runSessionCommand([]string{"branch", "--json", "s20260101-120000", "1"}, &output, io.Discard); err != nil {
		t.Fatal(err)
	}
	var branch session.BranchResult
	if err := json.Unmarshal(output.Bytes(), &branch); err != nil {
		t.Fatal(err)
	}
	if branch.SourceID != "s20260101-120000" || branch.Index != 1 || branch.SessionID == branch.SourceID {
		t.Fatalf("unexpected branch output: %+v", branch)
	}
	messages, err := session.Load(filepath.Join(dir, branch.SessionID+".jsonl"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Content != "hello needle" {
		t.Errorf("branch command wrote the wrong prefix: %+v", messages)
	}
	original, err := session.Load(filepath.Join(dir, "s20260101-120000.jsonl"), "")
	if err != nil || len(original) != 2 {
		t.Errorf("branch command changed the source: %+v, %v", original, err)
	}
}

func TestSessionCommandExportsToAPrivateJSONFile(t *testing.T) {
	homeDir, _ := scratchHome(t)
	dir := filepath.Join(homeDir, "sessions")
	if err := session.New(dir, "s20260101-120000", "/project").Append(llm.Message{Role: "user", Content: "hello"}); err != nil {
		t.Fatal(err)
	}
	outputPath := filepath.Join(t.TempDir(), "conversation.json")
	var output bytes.Buffer
	if err := runSessionCommand([]string{"export", "--output", outputPath, "s20260101-120000"}, &output, io.Discard); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Errorf("a file export also wrote stdout: %q", output.String())
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("export mode is %o, want 0600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var document session.ExportDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if document.SessionID != "s20260101-120000" || len(document.Messages) != 1 || document.Messages[0].Content != "hello" {
		t.Errorf("unexpected exported document: %+v", document)
	}
}

func TestSessionExportRefusesToOverwriteSavedLog(t *testing.T) {
	homeDir, _ := scratchHome(t)
	dir := filepath.Join(homeDir, "sessions")
	const id = "s20260101-120000"
	path := filepath.Join(dir, id+".jsonl")
	if err := session.New(dir, id, "").Append(llm.Message{Role: "user", Content: "keep me"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := runSessionCommand([]string{"export", "--output", path, id}, &bytes.Buffer{}, io.Discard); err == nil {
		t.Fatal("export overwrote a saved conversation")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("the saved conversation changed")
	}
	link := filepath.Join(t.TempDir(), "linked-export.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := runSessionCommand([]string{"export", "--output", link, id}, &bytes.Buffer{}, io.Discard); err == nil {
		t.Fatal("export overwrote a saved conversation through a symlink")
	}
}

func TestSessionCommandRejectsInvalidArguments(t *testing.T) {
	for _, args := range [][]string{
		{"search"}, {"search", "--output", "x", "query"},
		{"branch", "s1", "not-a-number"}, {"branch", "s1"},
		{"export", "one", "two"}, {"export", "--output="}, {"unknown"},
	} {
		if err := runSessionCommand(args, &bytes.Buffer{}, io.Discard); err == nil {
			t.Errorf("args %v should fail", args)
		}
	}
}

// a link that appears after the check must be replaced, never written through
func TestAnExportDoesNotFollowALink(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(target, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeSessionExport(io.Discard, link, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	if kept, _ := os.ReadFile(target); string(kept) != "keep me" {
		t.Errorf("the export wrote through the link: %q", kept)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".ykode-export-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
