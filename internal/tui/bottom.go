package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	promptMark    = "❯ "
	maxInputLines = 10   // the input grows with what is typed, up to this
	maxInputRows  = 5000 // what the box holds at all, in wrapped rows: a pasted file still fits
	bottomGap     = ""   // a blank row so the cursor does not sit against the bottom of the terminal

	// reportRows is what the bottom holds under the box: the two report rows and the edge gap
	reportRows = 3
	boxEdges   = 2 // the input card's top and bottom edges
)

// keyGroup is one row of what ? shows: what the keys are for, then each key and what it does
type keyGroup struct {
	name string
	keys [][2]string
}

// keyGroups is what ? shows, grouped by what a reader is doing: writing, editing, reading, steering
var keyGroups = []keyGroup{
	{"prompt", [][2]string{{"enter", "send"}, {"ctrl+j alt/ctrl+enter", "newline"},
		{"tab", "complete a /command"}, {"↑ ↓ ctrl+p ctrl+n", "history"}}},
	{"edit", [][2]string{{"ctrl+a ctrl+e", "line start, end"},
		{"ctrl+k", "kill the line"}, {"ctrl+w", "kill a word"}, {"ctrl+v", "paste a picture"}}},
	{"scroll", [][2]string{{"pgup pgdn", "scroll a page"}, {"ctrl+u ctrl+d", "half a page"},
		{"end / ctrl+end", "jump to end"}, {"ctrl+r", "commands whole"}}},
	{"mouse", [][2]string{{"wheel", "scroll"}, {"drag", "mark and copy"}, {"double click", "a word"},
		{"triple click", "a row"}}},
	{"session", [][2]string{{"esc", "stop the run"}, {"ctrl+c", "stop the run, or quit"},
		{"ctrl+o", "fold the plan"}, {"ctrl+z", "suspend"}, {"ctrl+/", "this list"}}},
}

// keyLabels is the column the group names take, the longest name and a space
const keyLabels = len("session") + 2

// bottomArea is everything under the transcript: keys, queue, question, prompt card, then the report
func (m *model) bottomArea() string {
	var rows []string
	if m.showKeys {
		rows = append(rows, m.keysHelp())
	}
	rows = append(rows, m.planRows()...)
	rows = append(rows, m.waitingRows()...)
	// the candidates take the rows the screen can spare, less what stands above and follows them
	under := m.input.Height() + boxEdges + reportRows + blankRowsBelow // the box and the report are spaced apart
	if m.err != "" {
		under++
	}
	// a question takes the rows left after the session keeps its least, cutting choices to the screen
	ask := ""
	if len(m.pending) > 0 {
		ask = m.modelQuestion(m.height - topRows - minTranscriptRows - len(rows) - under)
		under += lipgloss.Height(ask)
	}
	rows = append(rows, m.suggestRows(m.height-len(rows)-under-topRows-minTranscriptRows)...)
	if ask != "" {
		rows = append(rows, ask)
	}
	rows = append(rows, m.promptLines())
	s := m.status()
	rows = append(rows, sessionLine(s), statusLine(s))
	if m.err != "" {
		rows = append(rows, styleBad.Render(screenRow(m.err, max(m.width-2, 1))))
	}
	return strings.Join(append(rows, bottomGap), "\n")
}

const (
	waitingMark = "… " // an ask that has not reached the model yet
	waitingLead = "waits for the next round-trip (enter sends now): "
)

// waitingRows keep what was typed into a running turn, where a transcript notice would scroll off
func (m *model) waitingRows() []string {
	var rows []string
	for _, ask := range m.agent.Waiting() {
		room := m.width - lipgloss.Width("  "+waitingMark+waitingLead) - 2
		rows = append(rows, "  "+styleDim.Render(waitingMark+waitingLead)+screenRow(ask, max(room, 1)))
	}
	return rows
}

// askBar runs down the left of a question, so it reads as one thing apart from the prompt under it.
const (
	blankRowsBelow = 2 // the gap under the box and the one under the report
	askBar         = "▎ "
)

// promptLines is the input in its card, the mark on the first line; the edge marks the scroll
func (m *model) promptLines() string {
	mark := styleAccent.Render(promptMark)
	if m.running {
		mark = styleDim.Render(promptMark) // typing still works; it waits for the turn
	}
	lines := strings.Split(m.boxView(), "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = mark + lines[i]
		} else {
			lines[i] = strings.Repeat(" ", lipgloss.Width(promptMark)) + lines[i]
		}
	}
	title := styleAccent.Render("ask")
	if m.running {
		title = styleWorking.Render("working")
	}
	label := ""
	if mark := m.scrollMark(); mark != "" {
		label = styleWarn.Render(mark)
	}
	return strings.Join(card(title, label, lines, m.width), "\n")
}

// boxLook is everything the typing box's drawing depends on, so an unchanged box is not drawn again
type boxLook struct {
	value                            string
	width, height, line, column, top int
	focused                          bool
	palette                          int
}

// boxView is the box as drawn: a streamed reply redraws the session thirty times a second, not the box
func (m *model) boxView() string {
	look := boxLook{value: m.input.Value(), width: m.input.Width(), height: m.input.Height(), line: m.input.Line(),
		column: m.input.Column(), top: m.input.ScrollYOffset(), focused: m.input.Focused(), palette: paletteGen}
	if look != m.boxLook || m.boxDrawn == "" {
		m.boxLook, m.boxDrawn = look, m.input.View()
	}
	return m.boxDrawn
}

// fitInput keeps the box, which grows by itself to ten rows, from pushing the session past its minimum
func (m *model) fitInput() {
	if room := max(m.height-topRows-m.otherRows()-minTranscriptRows, 1); m.input.Height() > room {
		m.input.SetHeight(room)
		m.bottom = "" // the box changed, so the rows under the session changed with it
	}
}

// otherRows is the bottom area apart from the box itself: the rule, the report, the gaps.
func (m *model) otherRows() int {
	return lipgloss.Height(m.screenBottom()) - m.input.Height()
}

// minTranscriptRows is the least the session keeps on screen however long the prompt is.
const minTranscriptRows = 3

// keysHelp lists the keys a group to a row, its name in a column; a narrow screen puts the name above
func (m *model) keysHelp() string {
	beside := m.width-keyLabels >= widestKey()
	var rows []string
	for _, g := range keyGroups {
		label := styleAccent.Render(g.name)
		if !beside {
			rows = append(rows, label)
			rows = append(rows, keyRows(g.keys, m.width)...)
			continue
		}
		for i, row := range keyRows(g.keys, m.width-keyLabels) {
			lead := strings.Repeat(" ", keyLabels)
			if i == 0 {
				lead = label + strings.Repeat(" ", keyLabels-len(g.name))
			}
			rows = append(rows, lead+row)
		}
	}
	return strings.Join(rows, "\n")
}

// keyRows lays entries in as few rows of width as they need, the same count on each, so none is a stub
func keyRows(keys [][2]string, width int) []string {
	lines := flowKeys(keys, width)
	per := (len(keys) + len(lines) - 1) / len(lines)
	var even [][][2]string
	for at := 0; at < len(keys); at += per {
		chunk := keys[at:min(at+per, len(keys))]
		if keysWidth(chunk) > width {
			even = lines // an even split would overflow a row: the plain flow stands
			break
		}
		even = append(even, chunk)
	}
	rows := make([]string, 0, len(even))
	for _, line := range even {
		row := ""
		for i, k := range line {
			if i > 0 {
				row += styleDim.Render(" · ")
			}
			row += styleKey.Render(k[0]) + " " + styleDim.Render(k[1])
		}
		rows = append(rows, row)
	}
	return rows
}

// flowKeys fills each row before starting the next, breaking between entries, never inside one
func flowKeys(keys [][2]string, width int) [][][2]string {
	lines := [][][2]string{nil}
	for _, k := range keys {
		last := len(lines) - 1
		if len(lines[last]) > 0 && keysWidth(append(lines[last][:len(lines[last]):len(lines[last])], k)) > width {
			lines = append(lines, nil)
			last++
		}
		lines[last] = append(lines[last], k)
	}
	return lines
}

// keysWidth is the columns a row of entries takes, counted as shown: the arrows take more bytes
func keysWidth(keys [][2]string) int {
	width := 3 * max(len(keys)-1, 0)
	for _, k := range keys {
		width += lipgloss.Width(k[0] + " " + k[1])
	}
	return width
}

// widestKey is the widest single entry, which the column beside the names must hold
func widestKey() int {
	widest := 0
	for _, g := range keyGroups {
		for _, k := range g.keys {
			widest = max(widest, lipgloss.Width(k[0]+" "+k[1]))
		}
	}
	return widest
}
