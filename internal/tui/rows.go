package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	noticeChars = 200
	toolRowMark = 7  // the indent, the mark and the gaps around the name and the note
	toolRowArgs = 12 // what the note keeps even on a screen too narrow for it
)

// the session reads inside a margin: two columns left, one off the right edge; the ask spans it
const (
	messageLead  = "  "
	messageRight = 1
)

// what opens each kind of message; selection.go leaves these out of a copy
const (
	answerMark = "◆"
	headMark   = "╭ "
	doneLead   = "╰─ "
)

// rows is the session as one element per row, drawing again only the blocks that changed
func (t *transcript) rows(width int) []string {
	if width != t.width || t.gen != paletteGen {
		t.width, t.gen, t.stale = width, paletteGen, 0
		t.rowsCache, t.rowStart = nil, nil
	}
	if t.stale < len(t.rowStart) {
		// what was redrawn takes a different number of rows, so everything below it moves
		t.rowsCache = t.rowsCache[:t.rowStart[t.stale]]
		t.rowStart = t.rowStart[:t.stale]
	}
	for i := len(t.rowStart); i < len(t.entries); i++ {
		t.rowStart = append(t.rowStart, len(t.rowsCache)) // before the blank row, which is drawn again with its entry
		if i > 0 && t.entries[i-1].who == whoTool && (t.entries[i].who == whoAnswer || t.entries[i].who == whoThink) {
			t.rowsCache = append(t.rowsCache, "") // the calls stand apart from what is said after them
		}
		t.rowsCache = append(t.rowsCache, t.draw(&t.entries[i], width)...)
	}
	t.stale = len(t.entries)
	return t.rowsCache
}

// hasPending says output awaits drawing: a scrolled-up reader sees a mark, not a jump
func (t *transcript) hasPending() bool { return t.stale < len(t.entries) }

// render is the whole session as one string, for reading it back rather than drawing it.
func (t *transcript) render(width int) string {
	return strings.TrimRight(strings.Join(t.rows(width), "\n"), "\n")
}

// draw is one entry as rows plus its trailing blank; all but the ask sits in the margin
func (t *transcript) draw(e *entry, width int) []string {
	inner := max(width-lipgloss.Width(messageLead)-messageRight, 1)
	switch e.who {
	case whoUser:
		return append(promptRows(*e, width), "") // the card: edge to edge
	case whoAnswer:
		rows := append(e.laid.draw(e.text, inner, messageLead), "") // a slice of its own, so the kept rows stay unmarked
		if words, ok := strings.CutPrefix(rows[0], messageLead); ok {
			rows[0] = styleAccent.Render(answerMark) + " " + words
		}
		return rows
	case whoSummary:
		rows := []string{messageLead + styleGutter.Render(headMark) + styleDim.Render("the older turns, folded into this")}
		return append(append(rows, e.laid.draw(e.text, inner, messageLead)...), "")
	case whoThink:
		// the gutter is laid on after the wrap, so the wrap keeps room for it on any screen
		rows := []string{messageLead + styleGutter.Render(headMark+"thinking")}
		return append(append(rows, e.thought.draw(e.text, max(inner-4, 1), thinkingRow)...), "")
	}
	var rows []string
	switch e.who {
	case whoOutput:
		rows = append(indent(wrapKept(e.text, max(inner-2, 1)), "  "), "")
	case whoDone:
		rows = []string{doneRow(e, inner), ""}
	case whoNotice:
		for _, row := range wrap(screenRow(e.text, noticeChars), max(inner-2, 1)) {
			rows = append(rows, styleDim.Render("· "+row))
		}
	case whoTool:
		rows = append(rows, t.callRows(e, inner)...)
	case whoDraft:
		rows = draftRows(drafted(e), t.root, inner)
	}
	for i, row := range rows {
		if row != "" {
			rows[i] = messageLead + row
		}
	}
	return rows
}

// thinkingRow is one row of what the model thought: behind a gutter, in the hand thinking is written in.
func thinkingRow(row string) string {
	return messageLead + gutterMark() + styleThink.Render(row)
}

// promptRows is the ask as a card across the screen; a carried-over ask has no hour
func promptRows(e entry, width int) []string {
	when := ""
	if at := clock(e.at); at != "" {
		when = styleDim.Render(at)
	}
	body := wrap(strings.TrimSpace(e.text), max(width-4, 1))
	if width < 5 {
		return body
	}
	left, right := fadeAsk[0].Render("│"), fadeAsk[len(fadeAsk)-1].Render("│")
	if len(fadeAsk) < fadeSteps {
		right = left // an edge that does not fade ends in the colour it began in
	}
	rows := []string{boxEdge("╭─", "─╮", styleAccent.Render("you"), when, width, fadeAsk, -1)}
	for _, line := range body {
		rows = append(rows, left+" "+padTo(inkTokens(line, false), width-4)+" "+right)
	}
	return append(rows, cutToWidth(shadeRun([]rune("╰"+strings.Repeat("─", width-2)+"╯"), 0, width, fadeAsk, -1, false), width))
}

// doneRow ends a turn: how long it took and when it ended, on a rule fading across the session
func doneRow(e *entry, width int) string {
	said := styleOK.Render("✓ ") + styleBold.Render("done in "+duration(e.took)) + styleDim.Render(" · "+clock(e.at))
	line := []rune(strings.Repeat("─", max(width, 0)))
	from := lipgloss.Width(doneLead) + lipgloss.Width(said) + 1
	return cutToWidth(fadeDone[0].Render(doneLead)+said+" "+shadeRun(line, from, len(line), fadeDone, -1, false), max(width, 1))
}

// toolRow is one call on one row: mark, bold tool name, what it touched, and nothing else
func toolRow(e entry, width int) string {
	mark, ink, rail := "▸", styleWorking, styleRail // asked for, and not answered yet
	switch {
	case e.failed:
		mark, ink, rail = "✗", styleBad, styleBad
	case !e.asked:
		mark, ink, rail = "✓", styleOK, styleBorder
	}
	return callHead(mark, ink, rail, e.tool, e.call.note, width)
}

// callHead is a call's one row: its mark, its name, and a note cut so the row never wraps.
func callHead(mark string, ink, rail lipgloss.Style, tool, note string, width int) string {
	name := padTo(tool, toolNameWidth)
	room := max(width-toolRowMark-lipgloss.Width(name), toolRowArgs)
	note = cutToWidth(screenRow(note, noticeChars), room)
	touched, said, more := strings.Cut(note, " · ")
	if more {
		said = " · " + said
	}
	return rail.Render("┃") + " " + ink.Render(mark) + " " + styleBold.Render(name) + " " + touched + styleDim.Render(said)
}

// toolNameWidth lines the tools' names up in a column: the longest one ykode has, exec_command.
const toolNameWidth = 12

// draftRows is a call being written: its head, then the newest lines of what it writes.
func draftRows(d draft, root string, width int) []string {
	shown, written, bytes := d.preview()
	rows := []string{callHead("✎", styleAccent, styleRail, d.tool, draftHead(shorten(d.target(), root), written, bytes), width)}
	for _, line := range shown {
		rows = append(rows, gutterMark()+styleDim.Render(cutToWidth(line, width-4)))
	}
	return rows
}

// gutterMark leads a row that is not the answer, such as thinking or a call's preview.
func gutterMark() string { return styleGutter.Render("│ ") }
