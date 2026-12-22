package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// longList is a list of n entries drawn once, so it knows how tall a page is
func longList(n int) *chooser {
	c := newChooser("things", "things", "esc closes")
	rows := make([]listRow, n)
	for i := range rows {
		rows[i] = listRow{id: fmt.Sprint(i), text: fmt.Sprintf("login key %d", i), hay: fmt.Sprintf("login key %d", i)}
	}
	c.load(rows)
	c.view(120, 30, func(string) []string { return nil })
	return &c
}

// the letters that once moved the cursor are typed: a search for login is not one for loin
func TestEveryLetterNarrowsAList(t *testing.T) {
	c := longList(40)
	for _, letter := range "login key" {
		c.keys(typedKeys(string(letter)), nil)
	}
	if got := c.filter.Value(); got != "login key" || len(c.rows) != 40 || c.at != 0 {
		t.Errorf("typed %q, %d rows left, cursor on %d", got, len(c.rows), c.at)
	}
}

// a page is what is on the screen, and home and end are the ends
func TestPageKeysMoveAListByAPage(t *testing.T) {
	c := longList(100)
	for _, step := range []struct {
		key  rune
		want int
	}{{tea.KeyPgDown, c.page - 1}, {tea.KeyPgUp, 0}, {tea.KeyEnd, 99}, {tea.KeyHome, 0}} {
		c.keys(tea.KeyPressMsg{Code: step.key}, nil)
		if c.at != step.want {
			t.Errorf("%s put the cursor on %d, want %d", tea.KeyPressMsg{Code: step.key}, c.at, step.want)
		}
	}
	if c.page < 10 {
		t.Errorf("a 30 row terminal shows %d rows of the list", c.page)
	}
}

// a list read again keeps the cursor on the entry it was on, wherever that moved to
func TestAListReadAgainKeepsItsPlace(t *testing.T) {
	c := longList(5)
	c.move(3)
	c.reload(append([]listRow{{id: "new", text: "new"}}, c.all...))
	if got := c.shown(); got != "3" {
		t.Errorf("the cursor went to %q", got)
	}
}
