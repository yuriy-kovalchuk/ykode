package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/theme"
)

// boxOf is the prompt box as drawn on a terminal width columns wide, after set has put it in a state
func boxOf(width int, set func(m *model)) (*model, string) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
	set(m)
	return m, m.promptLines()
}

// the box says what it is for now, and which keys matter there
func TestTheBoxSaysWhatItIsFor(t *testing.T) {
	for name, c := range map[string]struct {
		set  func(m *model)
		want []string
	}{
		"empty":   {func(*model) {}, []string{"ask", "what should we work on?", "/ commands"}},
		"typing":  {func(m *model) { typeText(m, "hello") }, []string{"ask", "hello", "enter sends", "shift+enter new line"}},
		"command": {func(m *model) { typeText(m, "/jobs") }, []string{"command", "tab completes", "enter runs it"}},
		"skill":   {func(m *model) { typeText(m, "/skill:x") }, []string{"skill", "enter sends"}},
		"working": {func(m *model) { m.running = true }, []string{"working", "esc stops", "enter queues", "ctrl+enter sends now"}},
		"waiting": {func(m *model) { m.running = true; m.agent.Steer("next") }, []string{"working", "enter sends it now"}},
		"folding": {func(m *model) { m.running, m.compacting = true, true }, []string{"summarising", "enter queues"}},
		"question": {func(m *model) {
			m.running = true
			m.pending = []*question{{text: "which?", words: make(chan string, 1)}}
		}, []string{"answer", "enter answers"}},
	} {
		_, drawn := boxOf(100, c.set)
		for _, want := range c.want {
			if !strings.Contains(stripCodes(drawn), want) {
				t.Errorf("%s: the box does not say %q:\n%s", name, want, stripCodes(drawn))
			}
		}
	}
}

// every row is the terminal's width in every state, theme and place of the light, so nothing beside it moves
func TestTheBoxKeepsItsWidth(t *testing.T) {
	t.Cleanup(func() { usePalette(theme.For(true)) })
	for _, name := range []string{"ykode-dark", "terminal"} {
		for _, width := range []int{6, 12, 23, 24, 36, 45, 80, 200} {
			for _, ago := range []time.Duration{-1, 0, 700 * time.Millisecond, 3 * time.Second, time.Hour} {
				m, _ := boxOf(width, func(m *model) { m.useTheme(name) })
				m.running, m.started = ago >= 0, time.Now().Add(-ago)
				for _, row := range strings.Split(m.promptLines(), "\n") {
					if got := lipgloss.Width(row); got != width {
						t.Fatalf("%s, %d columns, %v into a run: a row of %d: %q", name, width, ago, got, stripCodes(row))
					}
				}
			}
		}
	}
}

// the light moves while the model works, and an idle box draws the same every time
func TestTheLightRunsOnlyWhileTheModelWorks(t *testing.T) {
	m, idle := boxOf(80, func(*model) {})
	m.started = time.Now().Add(-time.Second)
	if m.promptLines() != idle {
		t.Error("an idle box changed with the clock")
	}
	m.running = true
	first := m.promptLines()
	m.started = m.started.Add(-time.Second)
	if m.promptLines() == first {
		t.Error("a second later the light has not moved")
	}
}

// a prompt says what it carries: its pictures, and a held paste at its whole length
func TestTheBoxSaysHowMuchAPromptCarries(t *testing.T) {
	m, drawn := boxOf(100, func(m *model) { typeText(m, "short") })
	if strings.Contains(stripCodes(drawn), "tokens") {
		t.Errorf("a short prompt is measured:\n%s", stripCodes(drawn))
	}
	typeText(m, " @a.png ")
	m.Update(tea.PasteMsg{Content: strings.Repeat("a line of a log\n", 200)})
	for _, want := range []string{"1 picture", "201 lines", "tokens"} {
		if drawn = stripCodes(m.promptLines()); !strings.Contains(drawn, want) {
			t.Errorf("the box does not say %q:\n%s", want, drawn)
		}
	}
	m.input.Reset()
	if drawn = stripCodes(m.promptLines()); strings.Contains(drawn, "tokens") {
		t.Errorf("an emptied box still says how much it held:\n%s", drawn)
	}
}

// colouring a token changes none of its text and never covers the cursor
func TestInkingATokenKeepsTheTextAndTheCursor(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	typeText(m, "/jobs 日本 @shot.png end")
	for range len("end") + 4 { // into the middle of the path
		m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	}
	plain, inked := m.input.View(), inkTokens(m.input.View(), true)
	if stripCodes(plain) != stripCodes(inked) {
		t.Errorf("the text changed from %q to %q", stripCodes(plain), stripCodes(inked))
	}
	if inked == plain {
		t.Error("nothing was coloured")
	}
	if !strings.Contains(inked, cursorCode) {
		t.Errorf("the cursor is gone: %q", inked)
	}
}

// BenchmarkTheBoxWhileWorking is what the moving edge adds to a frame
func BenchmarkTheBoxWhileWorking(b *testing.B) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m.running, m.started = true, time.Now()
	for b.Loop() {
		m.promptLines()
	}
}
