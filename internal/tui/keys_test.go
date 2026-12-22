package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// typedKeys is text typed at the keyboard, arriving as the one press a terminal reports for it
func typedKeys(s string) tea.KeyPressMsg {
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

func TestCtrlCCancelsARunBeforeItQuits(t *testing.T) {
	m := newTestModel()
	m.running = true
	var cancelled bool
	turnCtx, cancel := context.WithCancel(context.Background())
	_ = turnCtx
	m.cancel = func() { cancelled = true; cancel() }

	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); cmd != nil {
		t.Error("ctrl+c quit while a run was going")
	}
	if !cancelled {
		t.Error("ctrl+c did not cancel the run")
	}

	m.running = false
	if m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); !m.quitAsked {
		t.Error("ctrl+c should offer to quit once nothing is running")
	}
}

// ctrl+p and ctrl+n walk the sent prompts, with the unsent one waiting at the end of the walk
func TestCtrlPWalksOlderPromptsAndKeepsWhatWasTyped(t *testing.T) {
	m := newTestModel()
	m.history = []string{"first question", "second question"}
	m.histIdx = len(m.history)

	m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if m.input.Value() != "second question" {
		t.Errorf("ctrl+p gave %q", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	m.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if m.input.Value() != "second question" {
		t.Errorf("ctrl+n gave %q", m.input.Value())
	}

	m.histIdx = len(m.history) // as it sits after a prompt was sent
	m.input.SetValue("typing")
	m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	m.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if m.input.Value() != "typing" {
		t.Errorf("walking back past the end lost the line being typed: %q", m.input.Value())
	}
}

// a trackpad scroll arrives as the wheel: it moves the session, never writing into the box
func TestAScrollMovesTheSessionNotThePrompt(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	for i := 0; i < 40; i++ {
		m.log.notice(fmt.Sprintf("row %d of a long session", i))
	}
	m.refresh()
	if !m.view.atBottom() {
		t.Fatal("the session did not start at its end")
	}

	for i := 0; i < 4; i++ {
		m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	}
	if m.view.atBottom() {
		t.Error("the wheel did not move the session")
	}
	if m.input.Value() != "" {
		t.Errorf("a scroll wrote into the box: %q", m.input.Value())
	}
	if m.histIdx != len(m.history) {
		t.Errorf("a scroll walked the prompt history to %d", m.histIdx)
	}
}

// the arrows are never a scroll key: they walk the prompt history while the box is empty,
// so no scroll is one keystroke away from being taken over by the box
func TestTheArrowsAreNotAScrollKey(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	for i := 0; i < 40; i++ {
		m.log.notice(fmt.Sprintf("row %d of a long session", i))
	}
	m.refresh()

	at := m.view.at
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.view.at != at {
		t.Errorf("an arrow moved the session from %d to %d", at, m.view.at)
	}
	if m.input.Value() != "" {
		t.Errorf("an arrow wrote into the box: %q", m.input.Value())
	}

	// every scroll key still moves the session however much the box holds
	for _, typed := range []string{"", "one line", "one\ntwo\nthree"} {
		m.input.SetValue(typed)
		m.refresh()
		height := m.view.height
		if m.view.last() <= height {
			t.Fatal("the session is no taller than a page, so a page scroll cannot be measured")
		}
		bottom := m.view.last()

		m.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
		if want := bottom - height; m.view.at != want {
			t.Errorf("pgup with %q in the box left the session at %d, want %d", typed, m.view.at, want)
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		if !m.view.atBottom() {
			t.Errorf("pgdown with %q in the box did not come back to the end", typed)
		}
	}

	// an empty box and end return to the live end; with text, end is the caret's line end, as in pi
	m.input.SetValue("")
	m.refresh()
	m.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if !m.view.atBottom() {
		t.Error("end on an empty box did not return to the end of the session")
	}
}

// an empty box and an arrow walk the sent prompts, the way they do in pi
func TestAnArrowWalksThePromptHistoryWhenTheBoxIsEmpty(t *testing.T) {
	m := newTestModel()
	m.history = []string{"first question", "second question"}
	m.histIdx = len(m.history)

	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != "second question" {
		t.Errorf("up on an empty box gave %q, want the newer prompt", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != "first question" {
		t.Errorf("up again gave %q, want the older prompt", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.input.Value() != "second question" {
		t.Errorf("down gave %q, want the newer prompt back", m.input.Value())
	}
}

// a recalled prompt holding several lines keeps its caret: only an arrow past its first or last line
// walks the history, so a long recalled ask can still be edited line by line
func TestAMultiLineRecalledPromptKeepsItsCaret(t *testing.T) {
	m := newTestModel()
	m.history = []string{"older", "one\ntwo\nthree"}
	m.histIdx = len(m.history)

	m.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // recalls it, the caret on its last line
	if m.input.Value() != "one\ntwo\nthree" {
		t.Fatalf("up did not recall the prompt: %q", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Line() != 1 || m.input.Value() != "one\ntwo\nthree" {
		t.Errorf("up inside the prompt moved the caret to line %d or changed %q",
			m.input.Line(), m.input.Value())
	}

	// at the first line, up walks to the older prompt
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Line() != 0 {
		t.Fatalf("the caret is on line %d, want the prompt's first line", m.input.Line())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != "older" {
		t.Errorf("up at the first line gave %q, want the older prompt", m.input.Value())
	}
}

// with text in the box the arrows are the caret's, and the box never scrolls the session
func TestTheArrowsMoveTheCaretInAMultiLinePrompt(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	for i := 0; i < 40; i++ {
		m.log.notice(fmt.Sprintf("row %d of a long session", i))
	}
	m.refresh()
	m.input.SetValue("one\ntwo")
	m.refresh()
	atBottom := m.view.atBottom()

	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.input.Line() != 1 {
		t.Errorf("the caret is on line %d, want it moved down through the prompt", m.input.Line())
	}
	if m.input.Value() != "one\ntwo" {
		t.Errorf("the box changed: %q", m.input.Value())
	}
	if !m.view.atBottom() || !atBottom {
		t.Errorf("the caret moved the session off its end: %v became %v", atBottom, m.view.atBottom())
	}
}

// the caret stays in view in a box taller than the screen's room for it
func TestTheCaretStaysInViewInATallBox(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	var lines []string
	for i := range 30 {
		lines = append(lines, fmt.Sprintf("line %d of a long prompt", i))
	}
	m.input.SetValue(strings.Join(lines, "\n"))
	m.refresh()
	if m.input.Height() >= m.input.LineCount() {
		t.Fatal("the box is tall enough to show every line, so scrolling cannot be measured")
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	line, top, height := m.input.Line(), m.input.ScrollYOffset(), m.input.Height()
	if line < top || line >= top+height {
		t.Errorf("the caret on line %d is outside the box's rows %d-%d",
			line, top, top+height-1)
	}
}

// growing the box while reading the end of the session keeps the end on screen
func TestGrowingTheBoxKeepsTheEndOfTheSession(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	for i := 0; i < 40; i++ {
		m.log.notice(fmt.Sprintf("row %d of a long session", i))
	}
	m.refresh()

	m.input.SetValue("one\ntwo")
	m.refresh()
	if !m.view.atBottom() {
		t.Errorf("the session lifted off its end as the box grew: scrolled to %.0f%%", m.view.percent()*100)
	}
}

func TestATypedEnterSendsOneLine(t *testing.T) {
	w := newWiredModel(t, "already fixed")
	w.m.Update(typedKeys("fix the bug"))
	w.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(w.m.history) != 1 || w.m.history[0] != "fix the bug" {
		t.Fatalf("typed keys did not make a prompt: %v", w.m.history)
	}
}

func TestCtrlJStartsANewLineInsteadOfSending(t *testing.T) {
	for _, newline := range []tea.KeyPressMsg{{Code: 'j', Mod: tea.ModCtrl}, {Code: tea.KeyEnter, Mod: tea.ModAlt}} {
		w := newWiredModel(t, "ran them")
		w.m.Update(typedKeys("go test ./..."))
		w.m.Update(newline)
		if len(w.m.history) != 0 {
			t.Fatalf("%s sent the prompt", newline)
		}
		w.m.Update(typedKeys("run the ones that fail"))
		w.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if len(w.m.history) != 1 {
			t.Fatalf("%s: nothing was sent afterwards", newline)
		}
		if !strings.Contains(w.m.history[0], "\n") || !strings.Contains(w.m.history[0], "run the ones that fail") {
			t.Errorf("%s lost the second line: %q", newline, w.m.history[0])
		}
	}
}

func TestAPasteKeepsItsOwnNewlines(t *testing.T) {
	m := newTestModel()
	m.Update(tea.PasteMsg{Content: "func main() {\n\tprintln(1)\n}"})
	if got := m.input.Value(); strings.Count(got, "\n") != 2 {
		t.Errorf("the paste lost its shape: %q", got)
	}
	if len(m.history) != 0 {
		t.Error("a paste submitted the prompt")
	}
}

func TestPastingTheWordEnterDoesNotSend(t *testing.T) {
	m := newTestModel()
	m.Update(tea.PasteMsg{Content: "enter"})
	if len(m.history) != 0 {
		t.Error(`pasting the word "enter" sent the prompt`)
	}
	if m.input.Value() != "enter" {
		t.Errorf("the pasted word vanished: %q", m.input.Value())
	}
}

// the list of keys has to open while a prompt is half typed, which ? cannot do
func TestCtrlSlashShowsTheKeysOverATypedPrompt(t *testing.T) {
	m := newTestModel()
	m.input.SetValue("count the lines")
	m.Update(tea.KeyPressMsg{Code: '_', Mod: tea.ModCtrl})
	if !m.showKeys {
		t.Fatal("ctrl+? over typed text did not open the list")
	}
	m.Update(tea.KeyPressMsg{Code: '_', Mod: tea.ModCtrl})
	if m.showKeys {
		t.Fatal("ctrl+? again did not hide the list")
	}
}

// the box is a readline box: ctrl+a and ctrl+e move within the caret's line, not the prompt
func TestCtrlAAndCtrlEMoveTheCaretWithinTheirLine(t *testing.T) {
	m := inputModel(40)
	typeText(m, "one")
	m.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	typeText(m, "two three")

	m.Update(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	typeText(m, "X")
	if got := m.input.Value(); got != "one\nXtwo three" {
		t.Fatalf("ctrl+a put the caret somewhere else: %q", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	typeText(m, "Y")
	if got := m.input.Value(); got != "one\nXtwo threeY" {
		t.Errorf("ctrl+e put the caret somewhere else: %q", got)
	}
}

// ctrl+k kills the line ahead of the caret, ctrl+w the word before it
func TestCtrlKAndCtrlWKillWhatTheyPointAt(t *testing.T) {
	m := inputModel(40)
	typeText(m, "one two three")

	m.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	typeText(m, "!")
	if got := m.input.Value(); got != "one two !" {
		t.Errorf("ctrl+w left %q, want the word before the caret gone", got)
	}

	m.Update(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	m.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	if got := m.input.Value(); got != "" {
		t.Errorf("ctrl+k left %q, want the line ahead of the caret killed", got)
	}
}

// with text in the box ctrl+u and ctrl+d edit it as a shell does; on an empty box they still scroll
func TestCtrlUEditsAPromptBeingWritten(t *testing.T) {
	m := longSession(t)
	before := m.view.at
	typeText(m, "beta gamma")
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if got := m.input.Value(); got != "" || m.view.at != before {
		t.Errorf("ctrl+u left %q and moved the session from %d to %d", got, before, m.view.at)
	}
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if m.view.at != before-m.pageRows(true) {
		t.Errorf("ctrl+u on an empty box left the session at %d, want half a page up from %d", m.view.at, before)
	}
}

// one ctrl+c at an idle prompt only asks; another key, or time, takes the asking back
func TestQuittingTakesTwoCtrlCInARow(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	typeText(m, "a draft")
	m.Update(ctrlC)
	if !m.quitAsked || !strings.Contains(stripCodes(m.render()), "ctrl+c again quits") || m.input.Value() != "a draft" {
		t.Fatalf("the first ctrl+c did not ask, or lost the draft:\n%s", stripCodes(m.render()))
	}
	m.Update(typedKeys("x"))
	if m.quitAsked {
		t.Error("typing on did not take the asking back")
	}
	m.Update(ctrlC)
	old := quitLapsedMsg{gen: m.quitGen - 1}
	if m.Update(old); !m.quitAsked {
		t.Error("an earlier press's timer took back a later one")
	}
	if m.Update(quitLapsedMsg{gen: m.quitGen}); m.quitAsked {
		t.Error("the asking never lapses")
	}
	m.Update(ctrlC)
	_, cmd := m.Update(ctrlC)
	if cmd == nil {
		t.Fatal("the second ctrl+c did nothing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("the second ctrl+c did not quit")
	}
}

// the key is on the list ? shows, and pressing it is what turns the whole commands on and off
func TestCtrlRShowsTheCommandsWhole(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if !m.log.whole {
		t.Fatal("ctrl+r did not show the commands whole")
	}
	m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if m.log.whole {
		t.Error("a second ctrl+r did not fold them back")
	}
	if !strings.Contains(fmt.Sprint(keyGroups), "expand commands") {
		t.Error("? does not list ctrl+r")
	}
}

// ctrl+z hands the terminal back to the shell from the prompt and from over a screen alike
func TestCtrlZSuspendsFromAnyScreen(t *testing.T) {
	m := newTestModel()
	m.width, m.height = 80, 24
	for _, opened := range []bool{false, true} {
		if opened {
			m.openHelp()
		}
		_, cmd := m.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
		if cmd == nil {
			t.Fatalf("ctrl+z did nothing (help open: %v)", opened)
		}
		if _, ok := cmd().(tea.SuspendMsg); !ok {
			t.Errorf("ctrl+z did not suspend (help open: %v)", opened)
		}
	}
	if m.input.Value() != "" {
		t.Errorf("ctrl+z typed %q into the box", m.input.Value())
	}
}

// up at the top of a prompt being written takes the caret to its start, then walks the history; down
// comes back to the prompt as it was left, so the box's edges are never a dead key
func TestTheArrowsAtADraftsEdgesHaveSomewhereToGo(t *testing.T) {
	m := newTestModel()
	m.history, m.histIdx = []string{"older"}, 1
	m.input.SetValue("a draft")

	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != "a draft" || m.input.Column() != 0 {
		t.Fatalf("up on the draft's only line gave %q at column %d, want its start", m.input.Value(), m.input.Column())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != "older" {
		t.Fatalf("up at the draft's start gave %q, want the older prompt", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.input.Value() != "a draft" {
		t.Errorf("down from the history gave %q, want the draft back", m.input.Value())
	}

	m.input.SetCursorColumn(2)
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.input.Value() != "a draft" || m.input.Column() != len("a draft") {
		t.Errorf("down on the draft's last line gave %q at column %d, want its end", m.input.Value(), m.input.Column())
	}
}

// a line wrapped over two rows has a row above the caret: up climbs it rather than leaving the prompt
func TestUpOnAWrappedLineClimbsItsRows(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 24})
	recalled := strings.Repeat("word ", 12)
	m.history, m.histIdx = []string{"older", recalled}, 2

	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != recalled || m.input.LineInfo().RowOffset == 0 {
		t.Fatalf("the recalled prompt does not wrap with the caret on a later row: %q, row %d",
			m.input.Value(), m.input.LineInfo().RowOffset)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.input.Value() != recalled {
		t.Errorf("up on a wrapped row left the prompt for %q", m.input.Value())
	}
}
