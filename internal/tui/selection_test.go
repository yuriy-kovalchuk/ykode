package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

// copying is a session on a sized screen whose clipboard is a string the test reads
func copying(t *testing.T, answer string) (*model, *string) {
	t.Helper()
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m.handle(agent.Event{Kind: agent.Answer, Text: answer})
	m.refresh()
	got := new(string)
	m.copyText = func(_ context.Context, text string) error {
		*got = text
		return nil
	}
	return m, got
}

// cellOf is where a piece of text sits on the screen, as the pointer would report it
func cellOf(t *testing.T, m *model, text string) (int, int) {
	t.Helper()
	for y, row := range strings.Split(m.render(), "\n") {
		plain := stripCodes(row)
		if i := strings.Index(plain, text); i >= 0 {
			return ansi.StringWidth(plain[:i]), y
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, stripCodes(m.render()))
	return 0, 0
}

// drag presses at one place, moves to another and lets go, as a hand would, and runs what that asks
func drag(m *model, fromX, fromY, toX, toY int) {
	m.Update(tea.MouseClickMsg{X: fromX, Y: fromY, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: toX, Y: toY, Button: tea.MouseLeft})
	_, cmd := m.Update(tea.MouseReleaseMsg{X: toX, Y: toY, Button: tea.MouseLeft})
	deliver(m, cmd)
}

// click presses and lets go in one place
func click(m *model, x, y int) {
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	_, cmd := m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	deliver(m, cmd)
}

// deliver runs a command and hands what it says back to the screen, batches included; ticks are not waited for
func deliver(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			deliver(m, c)
		}
	case copiedMsg:
		m.Update(msg)
	}
}

// a drag across an answer copies its words and its code, inset as drawn, without the session's margin
func TestDraggingOverTheSessionCopiesWhatItSays(t *testing.T) {
	m, got := copying(t, "Here is the fix:\n\n```go\nfunc main() {\n\tcount := 3\n}\n```\n\nThat is all.")
	x, y := cellOf(t, m, "Here is")
	toX, toY := cellOf(t, m, "That is all.")
	drag(m, 0, y, toX+len("That is all.")-1, toY)
	want := "Here is the fix:\n\n    go\n    func main() {\n    \tcount := 3\n    }\n\nThat is all."
	if *got != want {
		t.Errorf("the drag copied\n%q\nwant\n%q", *got, want)
	}
	if x != len(messageLead) {
		t.Errorf("the answer starts at column %d, want it inside the margin", x)
	}
}

// a drag that starts inside a row copies from there, and a block keeps only its own indent
func TestADragFromInsideARowCopiesFromThere(t *testing.T) {
	m, got := copying(t, "```go\nfunc main() {\n\tcount := 3\n}\n```")
	x, y := cellOf(t, m, "main()")
	toX, toY := cellOf(t, m, "}")
	drag(m, x, y, toX, toY)
	if want := "main() {\n\tcount := 3\n}"; *got != want {
		t.Errorf("the drag copied %q, want %q: the tab is the source's, the margin is not", *got, want)
	}
}

// a drag going up marks the same text as one going down
func TestADragUpwardsMarksTheSameText(t *testing.T) {
	m, got := copying(t, "first line of it\n\nsecond line of it")
	x, y := cellOf(t, m, "first")
	toX, toY := cellOf(t, m, "second")
	drag(m, toX+len("second")-1, toY, x, y)
	if want := "first line of it\n\nsecond"; *got != want {
		t.Errorf("an upward drag copied %q, want %q", *got, want)
	}
}

// a double click takes a word, a path whole; a third click takes the row
func TestADoubleClickTakesAWordAndATripleClickTheRow(t *testing.T) {
	m, got := copying(t, "open internal/tui/rows.go and read it")
	x, y := cellOf(t, m, "tui")
	click(m, x, y)
	if *got != "" {
		t.Fatalf("a single click copied %q", *got)
	}
	click(m, x, y)
	if *got != "internal/tui/rows.go" {
		t.Errorf("a double click copied %q, want the path", *got)
	}
	click(m, x, y)
	if *got != "open internal/tui/rows.go and read it" {
		t.Errorf("a triple click copied %q, want the row", *got)
	}
}

// presses apart in time are each a first click: nobody double-clicks over half a minute
func TestPressesFarApartAreEachAFirstClick(t *testing.T) {
	m, got := copying(t, "open internal/tui/rows.go and read it")
	x, y := cellOf(t, m, "tui")
	click(m, x, y)
	m.sel.pressed = m.sel.pressed.Add(-time.Minute)
	click(m, x, y)
	if *got != "" {
		t.Errorf("two slow clicks copied %q", *got)
	}
}

// the ask's card and the gutters are drawing: a copy takes what was said
func TestACopyLeavesTheFramesAndGuttersBehind(t *testing.T) {
	m, got := copying(t, "")
	m.log.forget()
	m.log.user("fix the bug\nin two lines", time.Now())
	m.log.thinking("look at the file first")
	m.log.notice("a notice")
	m.refresh()
	_, top := cellOf(t, m, "you")
	x, bottom := cellOf(t, m, "a notice")
	drag(m, 0, top, x+len("a notice")-1, bottom)
	if want := "fix the bug\nin two lines\n\nlook at the file first\n\na notice"; *got != want {
		t.Errorf("the copy carried drawing:\n%q\nwant\n%q", *got, want)
	}
}

// the marked cells are drawn reversed, and the row is as wide as before
func TestTheMarkedTextIsDrawnReversed(t *testing.T) {
	m, _ := copying(t, "some words to mark here")
	x, y := cellOf(t, m, "words")
	before := strings.Split(m.render(), "\n")[y]
	drag(m, x, y, x+len("words")-1, y)
	row := strings.Split(m.render(), "\n")[y]
	if !strings.Contains(row, reverseOn+"words"+reverseOff) {
		t.Errorf("the marked word is not drawn reversed: %q", row)
	}
	if ansi.StringWidth(row) != ansi.StringWidth(before) || stripCodes(row) != stripCodes(before) {
		t.Errorf("marking changed the row:\n%q\n%q", before, row)
	}
}

// a style inside the marked stretch does not end the marking with its reset
func TestAStyleInsideTheMarkingKeepsItReversed(t *testing.T) {
	var s selection
	s.shown, s.anchor, s.focus = true, spot{0, 0}, spot{0, 9}
	got := s.paint(0, "ab\x1b[1mcd\x1b[mef")
	if want := reverseOn + "ab\x1b[1m" + reverseOn + "cd\x1b[m" + reverseOn + "ef" + reverseOff; got != want {
		t.Errorf("painted %q, want %q", got, want)
	}
}

// a click marks nothing and lets go of what was marked; so does esc, before it stops a run
func TestAClickOrEscLetsGoOfTheMarking(t *testing.T) {
	m, got := copying(t, "some words to mark here")
	x, y := cellOf(t, m, "words")
	drag(m, x, y, x+4, y)
	if !m.sel.shown || *got != "words" {
		t.Fatalf("the drag marked nothing: %q", *got)
	}
	click(m, x, y)
	if m.sel.shown {
		t.Error("a click left the marking up")
	}

	drag(m, x, y, x+4, y)
	stopped := false
	m.running, m.cancel = true, func() { stopped = true }
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.sel.shown || stopped {
		t.Errorf("esc: marking shown %v, run stopped %v; want the marking gone and the run going", m.sel.shown, stopped)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !stopped {
		t.Error("the second esc did not stop the run")
	}
}

// the rows are laid out again at a new size, so the marking is let go
func TestAResizeLetsGoOfTheMarking(t *testing.T) {
	m, _ := copying(t, "some words to mark here")
	x, y := cellOf(t, m, "words")
	drag(m, x, y, x+4, y)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	if m.sel.shown {
		t.Error("the marking outlived a resize")
	}
}

// a drag held above the session scrolls it a row a tick, marking what comes into view
func TestADragHeldPastTheTopScrollsTheSession(t *testing.T) {
	m := longSession(t)
	m.Update(tea.MouseClickMsg{X: 5, Y: 10, Button: tea.MouseLeft})
	_, cmd := m.Update(tea.MouseMotionMsg{X: 5, Y: 0, Button: tea.MouseLeft})
	if cmd == nil {
		t.Fatal("a drag past the top asked for no tick")
	}
	before := m.view.at
	m.Update(driftMsg{})
	if m.view.at != before-1 {
		t.Errorf("a drift tick moved the session from %d to %d, want a row up", before, m.view.at)
	}
	if a, _, _ := m.sel.bounds(); a.row != m.view.at {
		t.Errorf("the marking starts at row %d, want the top row in view, %d", a.row, m.view.at)
	}
	m.Update(tea.MouseReleaseMsg{X: 5, Y: 0, Button: tea.MouseLeft})
	m.Update(driftMsg{})
	if m.view.at != before-1 {
		t.Error("the session kept drifting after the button was let go")
	}
}

// the wheel during a drag scrolls, and the marking follows the text now under the pointer
func TestTheWheelDuringADragGrowsTheMarking(t *testing.T) {
	m := longSession(t)
	m.Update(tea.MouseClickMsg{X: 5, Y: 10, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 5, Y: 5, Button: tea.MouseLeft})
	first, _, _ := m.sel.bounds()
	m.Update(wheel(tea.MouseWheelUp))
	if after, _, _ := m.sel.bounds(); after.row != first.row-wheelStep {
		t.Errorf("the marking starts at row %d after the wheel, want %d", after.row, first.row-wheelStep)
	}
}

// a press over an open screen or under the session marks nothing
func TestAPressOffTheSessionMarksNothing(t *testing.T) {
	m, _ := copying(t, "some words")
	_, y := cellOf(t, m, "ask")
	m.Update(tea.MouseClickMsg{X: 4, Y: y, Button: tea.MouseLeft})
	if m.sel.held {
		t.Error("a press on the prompt's card started a marking")
	}
	m.input.SetValue("/settings")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.MouseClickMsg{X: 4, Y: 2, Button: tea.MouseLeft})
	if m.sel.held {
		t.Error("a press over the settings screen started a marking")
	}
}

// the footer says where a copy went, and says so when it did not get there
func TestACopySaysWhereItWent(t *testing.T) {
	failed := errors.New("exit status 1")
	for _, c := range []struct {
		msg  copiedMsg
		want string
		ok   bool
	}{
		{copiedMsg{lines: 1, osc52: true}, "copied 1 line", true},
		{copiedMsg{lines: 3, osc52: true, err: errNoCopier}, "copied 3 lines through the terminal", true},
		{copiedMsg{lines: 2, osc52: true, err: failed}, "copied 2 lines through the terminal; the clipboard program failed: exit status 1", false},
		{copiedMsg{lines: 9, err: errNoCopier}, "not copied: too long for the terminal, and no clipboard program", false},
	} {
		if said, ok := copiedSaid(c.msg); said != c.want || ok != c.ok {
			t.Errorf("%+v said %q (%v), want %q (%v)", c.msg, said, ok, c.want, c.ok)
		}
	}

	m, _ := copying(t, "some words to mark here")
	x, y := cellOf(t, m, "words")
	drag(m, x, y, x+4, y)
	if !strings.Contains(stripCodes(m.render()), "✓ copied 1 line") {
		t.Errorf("the footer does not say the copy happened:\n%s", stripCodes(m.screenBottom()))
	}
	m.Update(flashDoneMsg{gen: m.flashGen - 1})
	if m.flash == "" {
		t.Error("an older flash's timer cleared the newer one")
	}
	m.Update(flashDoneMsg{gen: m.flashGen})
	if strings.Contains(stripCodes(m.render()), "copied") {
		t.Error("the footer still says the copy after its time")
	}
}

// a copy too long for OSC 52 is not handed to the terminal, whose clipboard would refuse or cut it
func TestACopyTooLongForTheTerminalGoesOnlyToTheProgram(t *testing.T) {
	m := newTestModel()
	if _, batched := m.copyOut("short")().(tea.BatchMsg); !batched {
		t.Error("a short copy did not go both ways")
	}
	msg := m.copyOut(strings.Repeat("x", osc52Room+1))()
	if copied, ok := msg.(copiedMsg); !ok || copied.osc52 {
		t.Errorf("a long copy was handed to the terminal: %#v", msg)
	}
}

// a whole answer copies as written, without the mark in its margin, and a turn's end without its rule
func TestACopyLeavesTheMarksBehind(t *testing.T) {
	m, got := copying(t, "first line\n\nsecond line")
	m.log.done(time.Now(), 42*time.Second)
	m.refresh()
	_, top := cellOf(t, m, "first line")
	_, bottom := cellOf(t, m, "done in")
	drag(m, 0, top, m.width-2, bottom)
	if want := "first line\n\nsecond line\n\n✓ done in 42s · " + clock(time.Now()); *got != want {
		t.Errorf("the copy is %q, want %q", *got, want)
	}
}

// thinking copied together with the answer after it: neither keeps the margin it was drawn in
func TestThinkingAndItsAnswerCopyWithoutTheirMargins(t *testing.T) {
	m, got := copying(t, "")
	m.log.forget()
	m.log.thinking("look first")
	m.log.answer("the answer\n\nmore of it")
	m.refresh()
	_, top := cellOf(t, m, "thinking")
	_, bottom := cellOf(t, m, "more of it")
	drag(m, 0, top, m.width-2, bottom)
	if want := "look first\n\nthe answer\n\nmore of it"; *got != want {
		t.Errorf("the copy is %q, want %q", *got, want)
	}
}
