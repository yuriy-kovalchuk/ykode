package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

// an empty session says where it is and what to try; the first thing said takes its place
func TestAnEmptySessionWelcomes(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	view := stripCodes(m.render())
	if !strings.Contains(view, "/sessions") || !strings.Contains(view, "test-model") {
		t.Errorf("the empty session says nothing:\n%s", view)
	}
	if got := strings.Count(view, "\n"); got != 29 {
		t.Errorf("the welcome makes the screen %d rows", got+1)
	}
	m.handle(agent.Event{Kind: agent.Answer, Text: "hello"})
	if view = stripCodes(m.render()); strings.Contains(view, "/sessions") {
		t.Errorf("the welcome stayed over the session:\n%s", view)
	}
	small := newTestModel()
	small.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	if small.welcome() != nil {
		t.Error("a small terminal is given a welcome it has no room for")
	}
}

// the start screen draws the icon's letters, and a short terminal keeps the words without them
func TestTheWelcomeDrawsTheIconWhereItFits(t *testing.T) {
	for i, line := range logo {
		if len(line) != len(logo[0]) || len(logo)%2 != 0 {
			t.Fatalf("logo line %d breaks the grid: %q", i, line)
		}
	}
	for height, drawn := range map[int]bool{30: true, 20: false} {
		m := newTestModel()
		m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
		view := stripCodes(strings.Join(m.welcome(), "\n"))
		if !strings.Contains(view, "/sessions") || strings.Contains(view, "██") != drawn {
			t.Errorf("%d rows: want the icon drawn %v:\n%s", height, drawn, view)
		}
	}
}
