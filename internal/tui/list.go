package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// the lists that answer commands share filter, cursor, row window and box, held here once

// chooser is such a list: the rows typing leaves, where the cursor is, and what was refused.
type chooser struct {
	title, subtitle string
	hint            string // what the keys do while the list is looked through
	readHint        string // what they do while one entry is being read in full
	filter          textinput.Model
	all, rows       []listRow
	at, top, page   int    // the cursor's row, the first line in view, and how many lines are
	inner, room     int    // the columns and rows the details last had, so they can be worded to fit
	beside          bool   // the details stand beside the list, which then says less on its rows
	chosen          string // the row enter was pressed on
	note            string // said below the list instead of in the transcript, because the screen answers the command
	roomy           bool   // the details are worth half the screen even when they stand under the list

	// read is an entry in full, wrapped to width; nil is a list whose details already say everything
	read     func(id string, width int) []string
	expanded bool   // an entry is being read, over the whole panel
	follow   bool   // the reader stays at the end as the entry grows, as a log does
	reader   window // the rows of that entry in sight
}

// listRow is one entry: id, kind, a few fixed-width facts, what it was about, and the heading it is under
type listRow struct {
	id, mark, lead, text, hay, group string
	cells                            []listCell
}

// listCell is one of those facts, which the details say too: wide needs a wide row, alone needs one with no details beside it
type listCell struct {
	text        string
	wide, alone bool
}

const (
	listLeadW  = 5  // the column every list starts its facts in
	listDetail = 4  // rows the details keep under a list, when the terminal has them
	listWide   = 72 // the row width from which the wide cells are shown
	listRowMin = 40 // the fewest characters a row keeps for what it was about
	listFloor  = 2  // rows a list keeps when there are that many to show, however short the terminal
)

// newChooser is an empty list with its filter ready to be typed into.
func newChooser(title, subtitle, hint string) chooser {
	return chooser{title: title, subtitle: subtitle, hint: hint, filter: newFilter("type to narrow")}
}

// newFilter is the search box a list or the settings are narrowed with
func newFilter(placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt, in.Placeholder = "", placeholder
	styles := in.Styles()
	styles.Focused.Placeholder = styleDim
	in.SetStyles(styles)
	in.Focus()
	return in
}

// load puts the rows in: all of them, and what the filter leaves, which is everything to start with.
func (c *chooser) load(rows []listRow) {
	c.all = rows
	c.filterRows()
}

// reload swaps the rows for newer ones and keeps the cursor on the entry it was on
func (c *chooser) reload(rows []listRow) {
	on := c.shown()
	c.load(rows)
	for i, r := range c.rows {
		if r.id == on {
			c.at = i
		}
	}
}

// keys answers every list alike: esc goes back, arrows move, typing narrows, tab reads, enter chooses
func (c *chooser) keys(msg tea.Msg, choose func(id string) (tea.Cmd, overlayNext)) (tea.Cmd, overlayNext, bool) {
	if _, pasted := msg.(tea.PasteMsg); pasted && !c.expanded {
		return c.narrow(msg), stayOpen, true // a paste narrows the list as typing it would
	}
	key, isKey := msg.(tea.KeyMsg)
	if !isKey {
		return nil, stayOpen, false
	}
	if key.String() == "enter" {
		if len(c.rows) == 0 {
			return nil, stayOpen, true
		}
		c.chosen = c.rows[c.at].id
		cmd, next := choose(c.chosen)
		return cmd, next, true
	}
	if c.expanded {
		c.readKey(key.String())
		return nil, stayOpen, true
	}
	switch key.String() {
	case "esc", "ctrl+c":
		return nil, closeOverlay, true
	case "tab":
		c.open()
	case "up":
		c.move(-1)
	case "down":
		c.move(1)
	case "pgup":
		c.move(-max(c.page-1, 1))
	case "pgdown":
		c.move(max(c.page-1, 1))
	case "home":
		c.move(-len(c.rows))
	case "end":
		c.move(len(c.rows))
	default:
		return c.narrow(msg), stayOpen, true
	}
	return nil, stayOpen, true
}

// narrow gives the search box what was typed: letters narrow the list, backspace widens it again
func (c *chooser) narrow(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	c.filter, cmd = c.filter.Update(msg)
	c.filterRows()
	return cmd
}

// open reads the entry under the cursor over the whole panel
func (c *chooser) open() {
	if c.read != nil && len(c.rows) > 0 {
		c.expanded, c.reader = true, window{}
	}
}

// readKey scrolls the entry being read; the side arrows step to the next one, esc goes back to the list
func (c *chooser) readKey(key string) {
	switch key {
	case "esc", "ctrl+c", "tab":
		c.expanded = false
	case "left":
		c.step(-1)
	case "right":
		c.step(1)
	case "up":
		c.reader.scroll(-1)
	case "down":
		c.reader.scroll(1)
	case "pgup":
		c.reader.scroll(-max(c.reader.height-1, 1))
	case "pgdown":
		c.reader.scroll(max(c.reader.height-1, 1))
	case "home":
		c.reader.at = 0
	case "end":
		c.reader.gotoBottom()
	}
}

// wheel scrolls the entry being read; false leaves the wheel to the session
func (c *chooser) wheel(rows int) bool {
	if c.expanded {
		c.reader.scroll(rows)
	}
	return c.expanded
}

// step moves to the entry before or after the one being read, and starts it afresh
func (c *chooser) step(by int) {
	before := c.at
	if c.move(by); c.at != before {
		c.reader = window{}
	}
}

// filterRows is what typing leaves, and keeps the cursor on the screen.
func (c *chooser) filterRows() {
	needle := strings.ToLower(strings.TrimSpace(c.filter.Value()))
	c.rows = nil
	for _, r := range c.all {
		if needle == "" || strings.Contains(strings.ToLower(r.id+" "+r.hay), needle) {
			c.rows = append(c.rows, r)
		}
	}
	c.at = min(c.at, max(len(c.rows)-1, 0))
}

func (c *chooser) move(by int) {
	at := min(max(c.at+by, 0), max(len(c.rows)-1, 0))
	if at != c.at {
		c.note = "" // what was refused was about the row the cursor left
	}
	c.at = at
}

// shown is the row the details are about, which follows the cursor
func (c *chooser) shown() string {
	if len(c.rows) == 0 {
		return ""
	}
	return c.rows[c.at].id
}

// view is the list with the details beside it, or under it where the terminal is narrow
func (c *chooser) view(width, height int, detail func(id string) []string) string {
	inner, rows := panelInner(width), panelRows(height)
	foot := []string{}
	if c.note != "" {
		foot = wrap(c.note, inner)
		foot = foot[:min(len(foot), max(rows/4, 1))]
		for i, row := range foot {
			foot[i] = styleWarn.Render(row)
		}
	}
	rows = max(rows-len(foot), 1)
	if c.expanded {
		return panel(width, height, "ykode · "+c.title, c.readLabel(), append(c.reading(inner, rows), foot...), c.readHint)
	}
	c.filter.SetWidth(max(inner-4, 1))
	body := []string{styleKey.Render("› ") + c.filter.View()}
	rows--
	list, details, split := splitWidths(inner, 36, 56)
	c.beside = split
	if split {
		c.inner, c.room = details, rows
		body = append(body, columns(c.list(list, rows), list, c.details(detail), details, rows)...)
	} else {
		keep := min(listDetail, rows/2)
		if c.roomy {
			keep = max(rows/2, keep)
		}
		tall := min(len(c.lines()), max(rows-1-keep, listFloor))
		tall = max(min(tall, rows-1), 1)
		c.inner, c.room = inner, max(rows-1-tall, 0)
		body = append(body, c.list(inner, tall)...)
		body = append(append(body, styleBorder.Render(strings.Repeat("─", inner))), c.details(detail)...)
	}
	for len(body) < rows+1 {
		body = append(body, "") // the note keeps to the bottom, where the eye already is
	}
	label := styleDim.Render(fmt.Sprintf("%d %s", len(c.rows), c.subtitle))
	return panel(width, height, "ykode · "+c.title, label, append(body[:rows+1], foot...), c.hint)
}

// reading is the entry in full: which one it is, then its rows with a bar saying how far down they are
func (c *chooser) reading(inner, rows int) []string {
	c.reader.height = max(rows-2, 1)
	full, at := c.read(c.shown(), max(inner-2, 1)), c.reader.at
	if c.follow {
		c.reader.setRows(full)
	} else {
		c.reader.rows, c.reader.at = full, 0
		c.reader.scroll(at)
	}
	seen := strings.Split(c.reader.view(), "\n")
	head := []string{styleBold.Render(screenRow(c.rows[c.at].text, inner)), styleBorder.Render(strings.Repeat("─", inner))}
	return append(head, withBar(seen, inner, c.reader.at, len(full))...)
}

// readLabel says which entry is being read, and how far down the reader is
func (c *chooser) readLabel() string {
	label := fmt.Sprintf("%d of %d", c.at+1, len(c.rows))
	if c.reader.last() > 0 {
		label += fmt.Sprintf(" · %d%%", int(c.reader.percent()*100))
	}
	return styleDim.Render(label)
}

// listLine is one line of a list: a heading, or a row by its index
type listLine struct {
	heading string
	row     int
}

// lines are the rows in order, each group opened by its heading
func (c *chooser) lines() []listLine {
	var out []listLine
	group := ""
	for i, r := range c.rows {
		if r.group != group {
			out, group = append(out, listLine{heading: r.group}), r.group
		}
		out = append(out, listLine{row: i})
	}
	return out
}

// list is the window of rows around the cursor, with a bar when there are more
func (c *chooser) list(width, rows int) []string {
	if len(c.rows) == 0 {
		if len(c.all) == 0 {
			return nil // nothing came yet: the details say what is being waited for
		}
		return []string{styleDim.Render("nothing matches " + c.filter.Value())}
	}
	all := c.lines()
	cursor := slices.IndexFunc(all, func(l listLine) bool { return l.heading == "" && l.row == c.at })
	if cursor > 0 && all[cursor-1].heading != "" && rows > 1 && c.top >= cursor {
		c.top = cursor - 1 // a row at the top of the window keeps the heading it is under
	}
	c.top, c.page = keepInView(c.top, cursor, rows, len(all)), rows
	seen := make([]string, 0, rows)
	inner := width
	if len(all) > rows {
		inner -= 2 // the bar and the space before it
	}
	for _, l := range all[c.top:min(c.top+rows, len(all))] {
		if l.heading != "" {
			seen = append(seen, styleGutter.Render(strings.ToUpper(l.heading)))
			continue
		}
		row := c.line(c.rows[l.row], l.row == c.at, inner)
		if l.row == c.at {
			row = pickedRow(row, inner)
		}
		seen = append(seen, row)
	}
	return withBar(seen, width, c.top, len(all))
}

// line is one row: the cursor, what kind of entry it is, its facts in columns, and what it was about.
func (c *chooser) line(r listRow, on bool, width int) string {
	cursor := " "
	if on {
		cursor = "❯"
	}
	head := cursor + " " + orSpace(r.mark)
	if r.lead != "" {
		head += " " + styleDim.Render(padTo(r.lead, listLeadW))
	}
	for _, cell := range r.cells {
		if (cell.wide && width < listWide) || (c.beside && (cell.wide || cell.alone)) {
			continue // the details say it instead
		}
		head += " " + styleDim.Render(cell.text)
	}
	room := max(width-lipgloss.Width(head)-1, listRowMin) // the row's own words take whatever the columns leave
	return cutToWidth(head+" "+screenRow(r.text, room), width)
}

// details is what the list knows about the row under the cursor, cut to the rows there are for it
func (c *chooser) details(detail func(id string) []string) []string {
	if c.room < 1 {
		return nil
	}
	var rows []string
	for _, line := range detail(c.shown()) {
		// wrapKept, not wrap: a value over one row hangs under itself instead of starting anew
		rows = append(rows, wrapKept(line, c.inner)...)
	}
	if len(rows) > c.room {
		// the details ran out of rows mid-sentence: say so, rather than end where the terminal did
		rows = rows[:c.room]
		rows[c.room-1] = styleDim.Render(cutToWidth(ansi.Strip(rows[c.room-1]), max(c.inner-2, 2)) + " …")
	}
	return rows
}

// shortenHint drops the guessable keys from the front, so a narrow screen says how to leave
func shortenHint(full string, inner int) string {
	parts := strings.Split(full, " · ")
	for i := range parts {
		if hint := strings.Join(parts[i:], " · "); lipgloss.Width(hint) <= inner {
			return hint
		}
	}
	return parts[len(parts)-1]
}

func orSpace(mark string) string {
	if mark == "" {
		return " "
	}
	return mark
}
