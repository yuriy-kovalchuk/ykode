package tui

import (
	"math"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	multiClick = 400 * time.Millisecond // a second press this soon on the same place is a double click
	driftEvery = 50 * time.Millisecond  // how often a drag held past the session's edge scrolls it a row
	reverseOn  = "\x1b[7m"              // a marked cell is drawn reversed, which reads in every palette
	reverseOff = "\x1b[27m"             // the end of it, leaving every other attribute as it was
	wordMarks  = "_-./:~@#%+=?&$\\"     // what a double click keeps inside a word, so a path or URL is one
)

// spot is a cell of the session: a row of the transcript and a column along it
type spot struct{ row, col int }

// before orders two spots the way they are read.
func (s spot) before(o spot) bool { return s.row < o.row || s.row == o.row && s.col < o.col }

// selection is what the pointer marked, held in transcript rows so scrolling carries it along
type selection struct {
	anchor, focus spot // where the marking started and where it reaches now, both inclusive
	from, to      spot // the cell, word or row the press took, which a drag grows from
	unit          int  // 1 marks characters, 2 words, 3 whole rows
	at            spot // the cell the last press landed on, which a quick next press counts from
	dragged       bool // the pointer left that cell, so the press was a drag and the next one starts afresh
	held          bool // the button is down, so the focus follows the pointer
	shown         bool // something is marked, drawn reversed until a press elsewhere, esc or a resize
	drifting      bool // a tick is due that scrolls the session under a drag held past its edge
	x, y          int  // the pointer's last place on the screen
	pressed       time.Time
}

// driftMsg scrolls the session a row under a drag held past its top or bottom.
type driftMsg struct{}

// pointer answers a mouse report: the wheel scrolls, the left button marks text in the session
func (m *model) pointer(msg tea.MouseMsg) tea.Cmd {
	at := msg.Mouse()
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		m.wheel(msg)
		if m.sel.held {
			return m.dragTo(m.sel.x, m.sel.y) // the session moved under a pointer held still
		}
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft && !m.overlaid() {
			m.press(at.X, at.Y)
		}
	case tea.MouseMotionMsg:
		if m.sel.held {
			return m.dragTo(at.X, at.Y)
		}
	case tea.MouseReleaseMsg:
		if m.sel.held {
			return m.release(at.X, at.Y)
		}
	}
	return nil
}

// spotAt is the session's cell under a screen place, held to the rows shown; over says it is on one
func (m *model) spotAt(x, y int) (spot, bool) {
	shown := min(m.view.height, len(m.view.rows)-m.view.at)
	if shown <= 0 {
		return spot{}, false
	}
	switch r := y - topRows; {
	case r < 0:
		return spot{row: m.view.at, col: 0}, false
	case r >= shown:
		return spot{row: m.view.at + shown - 1, col: m.width}, false
	default:
		return spot{row: m.view.at + r, col: max(x, 0)}, x >= 0
	}
}

// press starts marking at the cell under the pointer; a quick second or third press takes words, rows
func (m *model) press(x, y int) {
	at, over := m.spotAt(x, y)
	if !over {
		m.sel = selection{} // a press outside the session lets go of what was marked
		return
	}
	unit, now := 1, time.Now()
	if m.sel.unit > 0 && !m.sel.dragged && now.Sub(m.sel.pressed) < multiClick && near(m.sel.at, at) {
		unit = m.sel.unit%3 + 1
	}
	from, to := m.unitAt(at, unit)
	m.sel = selection{anchor: from, focus: to, from: from, to: to, at: at, unit: unit, held: true,
		shown: unit > 1, x: x, y: y, pressed: now}
}

// near says a press landed where the one before it did, give or take the cell a hand drifts.
func near(a, b spot) bool { return a.row == b.row && a.col-b.col <= 1 && b.col-a.col <= 1 }

// dragTo grows the marking to the pointer, by the unit the press chose, and drifts past an edge
func (m *model) dragTo(x, y int) tea.Cmd {
	m.sel.x, m.sel.y = x, y
	at, _ := m.spotAt(x, y)
	m.sel.dragged = m.sel.dragged || at != m.sel.at
	from, to := m.unitAt(at, m.sel.unit)
	if from.before(m.sel.from) {
		m.sel.anchor, m.sel.focus = m.sel.to, from
	} else {
		m.sel.anchor, m.sel.focus = m.sel.from, to
	}
	m.sel.shown = m.sel.unit > 1 || m.sel.anchor != m.sel.focus
	if m.sel.drifting || m.edge() == 0 {
		return nil
	}
	m.sel.drifting = true
	return tea.Tick(driftEvery, func(time.Time) tea.Msg { return driftMsg{} })
}

// edge says which way a held pointer lies off the session: -1 above it, 1 below, 0 over it
func (m *model) edge() int {
	switch r := m.sel.y - topRows; {
	case r < 0:
		return -1
	case r >= m.view.height:
		return 1
	}
	return 0
}

// drift scrolls a row towards a pointer held off the session's edge, and marks what came into view.
func (m *model) drift() tea.Cmd {
	m.sel.drifting = false
	dir := m.edge()
	if !m.sel.held || dir == 0 {
		return nil
	}
	m.view.scroll(dir)
	m.seenIfAtBottom()
	return m.dragTo(m.sel.x, m.sel.y)
}

// release ends a drag and copies what it marked; a plain click marks nothing and copies nothing
func (m *model) release(x, y int) tea.Cmd {
	m.dragTo(x, y)
	m.sel.held, m.sel.drifting = false, false
	if !m.sel.shown {
		m.turnOver(m.sel.at.row) // a click that marked nothing opens or folds the call it landed on
		return nil
	}
	text := m.selectedText()
	if text == "" {
		return nil
	}
	return m.copyOut(text)
}

// unitAt is the stretch a press of a unit takes at a cell: the cell, its word, or its whole row
func (m *model) unitAt(at spot, unit int) (spot, spot) {
	if unit == 1 || at.row >= len(m.view.rows) {
		return at, at
	}
	row := m.view.rows[at.row]
	if unit == 3 {
		return spot{at.row, 0}, spot{at.row, max(ansi.StringWidth(row)-1, 0)}
	}
	type cell struct {
		col, width int
		word       bool
	}
	var cells []cell
	hit := -1
	eachCell(row, func(text string, col, width int) {
		if width == 0 {
			return
		}
		if col <= at.col && at.col < col+width {
			hit = len(cells)
		}
		cells = append(cells, cell{col, width, isWordCell(text)})
	})
	if hit < 0 || !cells[hit].word {
		return at, at // a space or a mark is a word of its own
	}
	lo, hi := hit, hit
	for lo > 0 && cells[lo-1].word {
		lo--
	}
	for hi < len(cells)-1 && cells[hi+1].word {
		hi++
	}
	return spot{at.row, cells[lo].col}, spot{at.row, cells[hi].col + cells[hi].width - 1}
}

// isWordCell says a character belongs to a word: letters, digits and what joins a path or URL.
func isWordCell(text string) bool {
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(wordMarks, r) {
			return false
		}
	}
	return true
}

// bounds is the marked stretch in reading order, both ends inclusive; false when nothing is marked
func (s *selection) bounds() (spot, spot, bool) {
	if !s.shown {
		return spot{}, spot{}, false
	}
	a, b := s.anchor, s.focus
	if b.before(a) {
		a, b = b, a
	}
	return a, b, true
}

// columns is the part of a row the selection covers, end exclusive; false when it covers none
func (s *selection) columns(row int) (int, int, bool) {
	a, b, ok := s.bounds()
	if !ok || row < a.row || row > b.row {
		return 0, 0, false
	}
	lo, hi := 0, math.MaxInt
	if row == a.row {
		lo = a.col
	}
	if row == b.row {
		hi = b.col + 1
	}
	return lo, hi, true
}

// paint draws a row with its marked cells reversed; reverse is set again after every style inside
func (s *selection) paint(row int, line string) string {
	lo, hi, ok := s.columns(row)
	if !ok {
		return line
	}
	var out strings.Builder
	col, on, state := 0, false, byte(0)
	for rest := line; rest != ""; {
		seq, width, n, next := ansi.DecodeSequence(rest, state, nil)
		if inside := col >= lo && col < hi; width > 0 && inside != on {
			on = inside
			if on {
				out.WriteString(reverseOn)
			} else {
				out.WriteString(reverseOff)
			}
		}
		out.WriteString(seq)
		if on && width == 0 && strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
			out.WriteString(reverseOn) // a reset inside the stretch would end the marking with it
		}
		col += width
		rest, state = rest[n:], next
	}
	if on {
		out.WriteString(reverseOff)
	}
	return out.String()
}

// eachCell walks a drawn row's characters with the column each starts at; styles are skipped, tabs kept
func eachCell(row string, visit func(text string, col, width int)) {
	col, state := 0, byte(0)
	for row != "" {
		seq, width, n, next := ansi.DecodeSequence(row, state, nil)
		if width > 0 || seq == "\t" {
			visit(seq, col, width)
		}
		col += width
		row, state = row[n:], next
	}
}

// selectedText is what the marked stretch says, without the cards, gutters and margins drawn round it
func (m *model) selectedText() string {
	a, b, ok := m.sel.bounds()
	if !ok {
		return ""
	}
	var lines []string
	var starts []int // the column its row's text starts at, or -1 for a line marked from further in
	for row := a.row; row <= b.row && row < len(m.view.rows); row++ {
		drawn := m.view.rows[row]
		lo, hi, _ := m.sel.columns(row)
		plain := ansi.Strip(drawn)
		from, to, keep := textColumns(plain)
		if !keep {
			continue
		}
		text := cellText(drawn, max(lo, from), min(hi, to))
		if lo == 0 && strings.HasPrefix(plain, answerMark+" ") {
			text = strings.Replace(text, answerMark, " ", 1) // an answer's mark is drawn in its margin
		}
		lines = append(lines, strings.TrimRight(text, " "))
		if lo > from {
			from = -1
		}
		starts = append(starts, from)
	}
	return strings.Trim(dedent(lines, starts), "\n")
}

// textColumns is where a drawn row's text lies, end exclusive: a card's sides and a gutter are drawing
func textColumns(plain string) (int, int, bool) {
	width := ansi.StringWidth(plain)
	trimmed := strings.TrimLeft(plain, " ")
	lead := len(plain) - len(trimmed)
	switch {
	case strings.HasPrefix(plain, "╭─"), strings.HasPrefix(plain, "╰─"):
		return 0, 0, false // a card's top or bottom edge: its title and hour are not what was said
	case strings.HasPrefix(plain, messageLead+headMark):
		return 0, 0, false // the name over thinking or a recap
	case strings.HasPrefix(plain, messageLead+doneLead):
		return lead + 3, ansi.StringWidth(strings.TrimRight(plain, "─ ")), true // a turn's end, without its rule
	case strings.HasPrefix(plain, "│ ") && strings.HasSuffix(plain, " │"):
		return 2, width - 2, true // a row inside the ask's card
	case strings.HasSuffix(strings.TrimRight(trimmed, " "), "│"):
		return 0, width, true // a table's row keeps its rules, which are what make it a table
	}
	for _, bar := range []string{"│ ", "┃ ", "┊ ", "· "} {
		if strings.HasPrefix(trimmed, bar) {
			return lead + 2, width, true // thinking's, an output's, a quote's, a call's or a notice's lead
		}
	}
	return 0, width, true
}

// cellText is a drawn row's text between two columns; a drawn tab copies back as the tab it was
func cellText(row string, lo, hi int) string {
	var out strings.Builder
	padLeft := 0 // the cells drawn for a tab already copied as one
	eachCell(row, func(text string, col, width int) {
		switch {
		case col < lo || col >= hi:
		case text == "\t":
			out.WriteString(text)
			padLeft = len(codeTab)
		case padLeft > 0 && text == " ":
			padLeft--
		default:
			padLeft = 0
			out.WriteString(text)
		}
	})
	return out.String()
}

// dedent takes off the margin that rows of one kind share, so a copied block keeps only its own indent
func dedent(lines []string, starts []int) string {
	margins := map[int]int{}
	for i, line := range lines {
		if starts[i] >= 0 && strings.TrimSpace(line) != "" {
			lead := len(line) - len(strings.TrimLeft(line, " "))
			if margin, seen := margins[starts[i]]; !seen || lead < margin {
				margins[starts[i]] = lead
			}
		}
	}
	for i, line := range lines {
		if margin := margins[starts[i]]; starts[i] >= 0 && margin > 0 {
			lines[i] = line[min(margin, len(line)-len(strings.TrimLeft(line, " "))):]
		}
	}
	return strings.Join(lines, "\n")
}
