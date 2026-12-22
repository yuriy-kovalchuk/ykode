package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

func TestSearchFindsTextAcrossSavedConversations(t *testing.T) {
	dir := t.TempDir()
	first := New(dir, "s20260101-120000", "/one")
	for _, message := range []llm.Message{
		{Role: "user", Content: "Needle in the first conversation"},
		{Role: "assistant", Content: "nothing here"},
	} {
		if err := first.Append(message); err != nil {
			t.Fatal(err)
		}
	}
	second := New(dir, "s20260102-120000", "/two")
	for _, message := range []llm.Message{
		{Role: "user", Content: "inspect it"},
		{Role: "assistant", ToolCalls: []llm.ToolCall{{Function: llm.FunctionCall{
			Name: "read_file", Arguments: json.RawMessage(`{"path":"needle.txt"}`),
		}}}},
	} {
		if err := second.Append(message); err != nil {
			t.Fatal(err)
		}
	}

	matches, _, err := Search(dir, "NEEDLE")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("got %d matches, want 2: %+v", len(matches), matches)
	}
	if matches[0].SessionID != "s20260102-120000" || matches[0].Root != "/two" || matches[0].Message != 1 {
		t.Errorf("the tool-call match lost its coordinates: %+v", matches[0])
	}
	if !strings.Contains(matches[0].Text, "needle.txt") || !strings.Contains(matches[1].Text, "Needle") {
		t.Errorf("search did not return the matching text: %+v", matches)
	}
}

func TestSearchUsesTheReconstructedConversation(t *testing.T) {
	dir := t.TempDir()
	log := New(dir, "s20260101-120000", "")
	if err := log.Append(llm.Message{Role: "user", Content: "before repair"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Revised(0, llm.Message{Role: "user", Content: "after repair"}); err != nil {
		t.Fatal(err)
	}
	matches, _, err := Search(dir, "after")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Text != "after repair" {
		t.Fatalf("search did not use the revised message: %+v", matches)
	}
	if matches, _, err = Search(dir, "before"); err != nil || len(matches) != 0 {
		t.Fatalf("search returned a removed message: %+v, %v", matches, err)
	}
}

func TestSearchSkipsSystemMessagesWithoutRenumbering(t *testing.T) {
	dir := t.TempDir()
	log := New(dir, "s20260101-120000", "")
	for _, message := range []llm.Message{
		{Role: "system", Content: "needle in the system prompt"},
		{Role: "user", Content: "needle in the ask"},
	} {
		if err := log.Append(message); err != nil {
			t.Fatal(err)
		}
	}
	matches, _, err := Search(dir, "needle")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Message != 1 || matches[0].Role != "user" {
		t.Fatalf("system message was searched or indexes shifted: %+v", matches)
	}
}

func TestSearchRejectsAnEmptyQuery(t *testing.T) {
	if _, _, err := Search(t.TempDir(), "  "); err == nil {
		t.Fatal("an empty query should fail")
	}
}

func TestOneDamagedConversationDoesNotHideTheOthers(t *testing.T) {
	dir := t.TempDir()
	if err := New(dir, "s20260101-120000", "").Append(llm.Message{Role: "user", Content: "needle"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s20260102-120000.jsonl"), []byte("{broken\n{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	matches, skipped, err := Search(dir, "needle")
	if err != nil || len(matches) != 1 || len(skipped) != 1 {
		t.Errorf("search: %d matches, skipped %v, err %v", len(matches), skipped, err)
	}
	documents, skipped, err := ExportAll(dir)
	if err != nil || len(documents) != 1 || len(skipped) != 1 {
		t.Errorf("export: %d documents, skipped %v, err %v", len(documents), skipped, err)
	}
}
