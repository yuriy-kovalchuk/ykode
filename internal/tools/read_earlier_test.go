package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type pastOf []PastEntry

func (p pastOf) Earlier() ([]PastEntry, error) { return p, nil }

type brokenPast struct{}

func (brokenPast) Earlier() ([]PastEntry, error) { return nil, errors.New("the log is damaged") }

func lookBack(t *testing.T, past Earlier, budget int, args string) string {
	t.Helper()
	got, err := NewReadEarlier(past, budget).Run(context.Background(), []byte(args))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestALookBackFindsEntriesHoldingEveryWord(t *testing.T) {
	past := pastOf{{1, "user", "fix the parser"}, {2, "thought", "The Parser loses the last token"}, {5, "answer", "done"}}
	got := lookBack(t, past, 0, `{"search":"parser TOKEN"}`)
	if !strings.Contains(got, "2. thought: The Parser loses the last token") || strings.Contains(got, "1. user") {
		t.Errorf("got %q", got)
	}
	if got := lookBack(t, past, 0, `{"search":"lexer"}`); !strings.Contains(got, "no earlier entry fits") {
		t.Errorf("a search with no match said %q", got)
	}
}

func TestALookBackGoesOnFromTheNumberItNames(t *testing.T) {
	var past pastOf
	for i := 1; i <= 40; i++ {
		past = append(past, PastEntry{i, "result", fmt.Sprintf("entry-%d ", i) + strings.Repeat("x", 300)})
	}
	seen, from := 0, 1
	for range past {
		got := lookBack(t, past, 4000, fmt.Sprintf(`{"from":%d}`, from))
		if len(got) > 4000 {
			t.Fatalf("a page takes %d bytes, over its 4000", len(got))
		}
		seen += strings.Count(got, "entry-")
		_, next, more := strings.Cut(got, "continue with from=")
		if !more {
			break
		}
		if _, err := fmt.Sscanf(next, "%d", &from); err != nil {
			t.Fatal(err)
		}
	}
	if seen != len(past) {
		t.Errorf("paging showed %d entries of %d", seen, len(past))
	}
}

func TestALongEntryIsShownAroundTheMatch(t *testing.T) {
	past := pastOf{{1, "result", strings.Repeat("é", 20000) + " needle " + strings.Repeat("é", 20000)}}
	got := lookBack(t, past, 4000, `{"search":"needle"}`)
	if !strings.Contains(got, "needle") || !strings.Contains(got, "of 80008;") || len(got) > 4000 {
		t.Errorf("%d bytes: %.200q", len(got), got)
	}
}

func TestALookBackWithNothingSavedSaysSo(t *testing.T) {
	for _, past := range []Earlier{nil, pastOf{}} {
		if got := lookBack(t, past, 0, `{}`); !strings.Contains(got, "nothing earlier is saved") {
			t.Errorf("got %q", got)
		}
	}
	if _, err := NewReadEarlier(brokenPast{}, 0).Run(context.Background(), []byte(`{}`)); err == nil {
		t.Error("a log that cannot be read was taken for an empty one")
	}
}

func TestALookBackIsDescribedByWhatItSearches(t *testing.T) {
	if got := Describe("read_earlier", `{"search":"parser","from":7}`); got != `"parser" · from 7` {
		t.Errorf("described as %q", got)
	}
}
