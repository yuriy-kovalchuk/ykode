package session

import (
	"path/filepath"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

func TestBranchCopiesAnExclusivePrefixWithoutChangingTheSource(t *testing.T) {
	dir := t.TempDir()
	const sourceID = "s20260101-120000"
	source := New(dir, sourceID, "/project")
	messages := []llm.Message{
		{Role: "user", Content: "one"},
		{Role: "assistant", Content: "two"},
		{Role: "user", Content: "three"},
	}
	for _, message := range messages {
		if err := source.Append(message); err != nil {
			t.Fatal(err)
		}
	}

	result, err := Branch(dir, sourceID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID == sourceID || result.SourceID != sourceID || result.Index != 2 || result.Root != "/project" {
		t.Fatalf("unexpected branch result: %+v", result)
	}
	branch, err := LoadAll(filepath.Join(dir, result.SessionID+".jsonl"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(branch.Messages) != 2 || branch.Messages[0].Content != "one" || branch.Messages[1].Content != "two" || branch.Root != "/project" {
		t.Errorf("the branch is not the requested prefix: %+v", branch)
	}
	original, err := Load(filepath.Join(dir, sourceID+".jsonl"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(original) != 3 {
		t.Errorf("the source was changed: %+v", original)
	}
	if err := New(dir, result.SessionID, result.Root).Append(llm.Message{Role: "user", Content: "four"}); err != nil {
		t.Fatal(err)
	}
	resumed, err := Load(filepath.Join(dir, result.SessionID+".jsonl"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(resumed) != 3 || resumed[2].Content != "four" {
		t.Errorf("the branch could not be resumed and extended: %+v", resumed)
	}
}

func TestBranchAcceptsBothEndPointsAndRejectsOtherIndexes(t *testing.T) {
	dir := t.TempDir()
	const sourceID = "s20260101-120000"
	for _, content := range []string{"one", "two"} {
		if err := New(dir, sourceID, "").Append(llm.Message{Role: "user", Content: content}); err != nil {
			t.Fatal(err)
		}
	}
	for _, index := range []int{0, 2} {
		result, err := Branch(dir, sourceID, index)
		if err != nil {
			t.Fatalf("index %d: %v", index, err)
		}
		if result.Index != index {
			t.Errorf("index %d became %d", index, result.Index)
		}
	}
	for _, index := range []int{-1, 3} {
		if _, err := Branch(dir, sourceID, index); err == nil {
			t.Errorf("index %d should fail", index)
		}
	}
}

func TestReserveDoesNotReuseAnExistingBranch(t *testing.T) {
	dir := t.TempDir()
	first, err := Reserve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := New(dir, first, "").Append(llm.Message{Role: "user", Content: "saved"}); err != nil {
		t.Fatal(err)
	}
	second, err := Reserve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatalf("reused session id %s", first)
	}
}

func TestRunsStartedTogetherGetTheirOwnIDs(t *testing.T) {
	dir := t.TempDir()
	ids := make(chan string, 32)
	for range cap(ids) {
		go func() {
			id, err := Reserve(dir)
			if err != nil {
				t.Error(err)
			}
			ids <- id
		}()
	}
	seen := map[string]bool{}
	for range cap(ids) {
		seen[<-ids] = true
	}
	if len(seen) != cap(ids) {
		t.Errorf("%d ids for %d runs", len(seen), cap(ids))
	}
}

func TestReleaseRemovesOnlyAnEmptySession(t *testing.T) {
	dir := t.TempDir()
	unused, _ := Reserve(dir)
	used, _ := Reserve(dir)
	if err := New(dir, used, "/p").Append(llm.Message{Role: "user", Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	Release(dir, unused)
	Release(dir, used)
	if ids, _ := List(dir); len(ids) != 1 || ids[0] != used {
		t.Errorf("left %v, want only %s", ids, used)
	}
}
