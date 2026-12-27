package session

import (
	"os"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// told writes a record as one line, what is gone in brackets
func told(t *testing.T, log *Log) string {
	t.Helper()
	past, err := Record(log.Path())
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, p := range past {
		if p.Gone {
			words = append(words, "("+p.Message.Content+")")
		} else {
			words = append(words, p.Message.Content)
		}
	}
	return strings.Join(words, " ")
}

func user(text string) llm.Message { return llm.Message{Role: "user", Content: text} }

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestARecordKeepsWhatFoldsAndDropsLetGo(t *testing.T) {
	log := New(t.TempDir(), "s20260101-120000", "/p")
	for _, text := range []string{"a", "b", "c", "d"} {
		ok(t, log.Append(user(text)))
	}
	ok(t, log.Folded(Fold{Kept: []llm.Message{user("summary one"), user("c"), user("d")}}))
	ok(t, log.Append(user("e")))
	if got := told(t, log); got != "(a) (b) c d e" {
		t.Fatalf("after a fold: %s", got)
	}
	ok(t, log.Dropped(1, 2))
	ok(t, log.Folded(Fold{Kept: []llm.Message{user("summary two"), user("e")}}))
	if got := told(t, log); got != "(a) (b) (c) (d) e" {
		t.Errorf("after a drop and a second fold: %s", got)
	}
}

func TestAClearedConversationLeavesNoRecord(t *testing.T) {
	log := New(t.TempDir(), "s20260101-120000", "/p")
	ok(t, log.Append(user("before")))
	ok(t, log.Cleared())
	ok(t, log.Append(user("after")))
	if got := told(t, log); got != "after" {
		t.Errorf("record = %s", got)
	}
}

func TestARecordTakesARevisedMessageInItsPlace(t *testing.T) {
	log := New(t.TempDir(), "s20260101-120000", "/p")
	ok(t, log.Append(user("a")))
	ok(t, log.Append(user("b")))
	ok(t, log.Revised(0, user("a2")))
	ok(t, log.Folded(Fold{Kept: []llm.Message{user("summary"), user("b")}}))
	if got := told(t, log); got != "(a2) b" {
		t.Errorf("record = %s", got)
	}
}

func TestARecordReadsPastACutTail(t *testing.T) {
	log := New(t.TempDir(), "s20260101-120000", "/p")
	ok(t, log.Append(user("whole")))
	f, err := os.OpenFile(log.Path(), os.O_APPEND|os.O_WRONLY, 0)
	ok(t, err)
	_, err = f.WriteString(`{"role":"user","cont`)
	ok(t, err)
	ok(t, f.Close())
	if got := told(t, log); got != "whole" {
		t.Errorf("record = %s", got)
	}
}
