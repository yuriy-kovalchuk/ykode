package tui

import (
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
)

// a command its row had to cut says so, and which key shows it whole
const (
	expandMark = " ▸ ctrl+r"
	foldMark   = " ▾ ctrl+r"
)

// isWhole says a call is shown whole: as ctrl+r has them all, unless a click turned this one over
func (t *transcript) isWhole(e *entry) bool { return t.whole != e.turned }

// hides says a finished or running call has more to show than its rows do
func (t *transcript) hides(e *entry, width int) bool {
	return e.who == whoTool && (fullRows(e.call, t.root, width) != nil || strings.Count(e.call.tail, "\n") >= tailShown)
}

// callRows is a call: its row, then the command and the failure it cut when they are asked for whole
func (t *transcript) callRows(e *entry, width int) []string {
	whole, mark := t.isWhole(e), ""
	if t.hides(e, width) {
		mark = expandMark
		if whole {
			mark = foldMark
		}
	}
	rows := []string{toolRow(*e, width-lipgloss.Width(mark)) + styleKey.Render(mark)}
	shown := tailShown
	if whole {
		rows, shown = append(rows, fullRows(e.call, t.root, width)...), tailKept
	}
	rows = append(rows, changeRows(e.call.change, 0, width)...)
	return append(rows, tailRows(e.call.tail, e.call.note, width, shown)...)
}

// entryAt is the entry whose first row is drawn at row; false is any other row
func (t *transcript) entryAt(row int) (int, bool) {
	at := sort.SearchInts(t.rowStart, row)
	return at, at < len(t.rowStart) && t.rowStart[at] == row
}

// turnOver opens or folds the one call whose row was clicked, which stays under the pointer
func (m *model) turnOver(row int) {
	at, ok := m.log.entryAt(row)
	inner := max(m.width-lipgloss.Width(messageLead)-messageRight, 1)
	if !ok || !m.log.hides(&m.log.entries[at], inner) {
		return
	}
	m.log.entries[at].turned = !m.log.entries[at].turned
	m.log.mark(at)
	m.sel = selection{} // the rows under a marking move
	top := m.view.at
	m.log.rows(m.width) // drawn now, so a reader scrolled up is not told of new output
	m.refresh()
	m.view.at = min(top, m.view.last())
}
