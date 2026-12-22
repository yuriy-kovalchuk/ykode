package session

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

func TestExportUsesTheReconstructedMessagesAndKeepsTheirRoot(t *testing.T) {
	dir := t.TempDir()
	log := New(dir, "s20260101-120000", "/project")
	for _, message := range []llm.Message{
		{Role: "user", Content: "before"},
		{Role: "assistant", Content: "after"},
	} {
		if err := log.Append(message); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Revised(0, llm.Message{Role: "user", Content: "repaired"}); err != nil {
		t.Fatal(err)
	}
	document, err := Export(dir, "s20260101-120000")
	if err != nil {
		t.Fatal(err)
	}
	if document.SessionID != "s20260101-120000" || document.Root != "/project" || len(document.Messages) != 2 || document.Messages[0].Content != "repaired" {
		t.Fatalf("unexpected export: %+v", document)
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["session_id"] != "s20260101-120000" || decoded["root"] != "/project" {
		t.Errorf("export JSON lost its identity: %s", raw)
	}
}

func TestExportAllSkipsEmptyConversationsAndReturnsAnArray(t *testing.T) {
	dir := t.TempDir()
	if err := New(dir, "s20260101-120000", "").Append(llm.Message{Role: "user", Content: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := New(dir, "s20260102-120000", "").Append(llm.Message{Role: "user", Content: "two"}); err != nil {
		t.Fatal(err)
	}
	if err := New(dir, "s20260103-120000", "").Cleared(); err != nil {
		t.Fatal(err)
	}
	documents, _, err := ExportAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 2 || documents[0].SessionID != "s20260102-120000" || documents[1].SessionID != "s20260101-120000" {
		t.Fatalf("unexpected export-all result: %+v", documents)
	}
	raw, err := json.Marshal(documents)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded) != 2 {
		t.Fatalf("export-all is not a JSON array: %s, %v", raw, err)
	}
}

func TestExportOfAnEmptySessionHasAnEmptyMessageArray(t *testing.T) {
	dir := t.TempDir()
	if err := New(dir, "s20260101-120000", "").Cleared(); err != nil {
		t.Fatal(err)
	}
	document, err := Export(dir, "s20260101-120000")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Messages == nil || len(decoded.Messages) != 0 {
		t.Errorf("messages should be [] rather than null: %s", raw)
	}
	if _, err := Load(filepath.Join(dir, "s20260101-120000.jsonl"), ""); err != nil {
		t.Fatal(err)
	}
}
