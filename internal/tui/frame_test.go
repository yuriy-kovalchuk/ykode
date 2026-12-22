package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// a panel is the terminal's size exactly, however long its words are and however small the terminal
func TestAPanelFitsAnyTerminal(t *testing.T) {
	long := strings.Repeat("words ", 60)
	for _, size := range [][2]int{{30, 8}, {46, 12}, {63, 23}, {80, 24}, {200, 70}} {
		drawn := panel(size[0], size[1], "a title", long, []string{long, styleAccent.Render(long)}, "↑/↓ moves · enter picks · esc closes")
		rows := strings.Split(drawn, "\n")
		if len(rows) != size[1] {
			t.Errorf("%v: %d rows", size, len(rows))
		}
		for _, row := range rows {
			if got := lipgloss.Width(row); got > size[0] {
				t.Errorf("%v: a row of %d columns: %q", size, got, stripCodes(row))
			}
		}
		if !strings.Contains(stripCodes(drawn), "esc closes") {
			t.Errorf("%v: the panel does not say how to leave", size)
		}
	}
}

// the bar is at the top at the start, at the bottom at the end, and absent when nothing is hidden
func TestTheScrollBarFollowsTheRows(t *testing.T) {
	bars := func(at, total int) string {
		out := ""
		for _, row := range withBar([]string{"a", "b", "c", "d"}, 10, at, total) {
			out += strings.TrimLeft(stripCodes(row), "abcd ")
		}
		return out
	}
	for _, c := range []struct {
		at, total int
		want      string
	}{{0, 16, "┃│││"}, {12, 16, "│││┃"}, {0, 4, ""}} {
		if got := bars(c.at, c.total); got != c.want {
			t.Errorf("at %d of %d the bar is %q, want %q", c.at, c.total, got, c.want)
		}
	}
}
