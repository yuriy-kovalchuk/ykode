package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	panelWide   = 150 // past this a row is too long to read across
	panelTall   = 50  // past this the eye travels further than the text is worth
	panelMargin = 64  // the terminal width from which a panel keeps a margin around itself
	splitMin    = 92  // the inner width from which the details stand beside the list, not under it
	splitGap    = 3   // the rule between two columns and the space on both its sides
)

// panelInner is the columns a panel's text can use: its width less the border and the padding
func panelInner(width int) int { return panelWidth(width) - 4 }

func panelWidth(width int) int {
	if width < panelMargin {
		return width
	}
	return min(width-4, panelWide)
}

// panelRows is the rows a panel's body takes, the same whatever it holds, so nothing jumps
func panelRows(height int) int {
	if height >= defaultHeight {
		height -= 2
	}
	return max(min(height, panelTall)-2, 1)
}

// panel is a screen of its own over the session: title and label in the top edge, keys in the bottom one
func panel(width, height int, title, label string, body []string, hint string) string {
	rows := panelRows(height)
	for len(body) < rows {
		body = append(body, "")
	}
	return centred(width, height, frame(title, label, body[:rows], hint, panelWidth(width)))
}

// dialog is a small panel as tall as what it says
func dialog(width, height int, title, label string, body []string, hint string) string {
	return centred(width, height, frame(title, label, body, hint, boxWidth(width)))
}

func centred(width, height int, rows []string) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, strings.Join(rows, "\n"))
}

// frame draws rows inside a rounded border of exactly width columns
func frame(title, label string, body []string, hint string, width int) []string {
	inner := max(width-4, 1)
	rows := []string{edge("╭─ ", "─╮", setupTitle.Render(title), label, width)}
	side := styleKey.Render("│")
	for _, line := range body {
		rows = append(rows, side+" "+padTo(cutToWidth(line, inner), inner)+" "+side)
	}
	return append(rows, edge("╰─ ", "─╯", hintLine(hint, max(width-6, 1)), "", width))
}

// edge is a border row with words in it; the label on the right is what gives way
func edge(open, end, words, label string, width int) string {
	left := styleKey.Render(open) + words + " "
	room := width - lipgloss.Width(left) - lipgloss.Width(end)
	right := ""
	if label != "" && room > 12 {
		right = " " + cutToWidth(label, room-4) + " "
	}
	fill := max(room-lipgloss.Width(right), 0)
	return left + styleKey.Render(strings.Repeat("─", fill)) + right + styleKey.Render(end)
}

// hintLine colours each key in a hint and dims what it does
func hintLine(hint string, width int) string {
	parts := strings.Split(shortenHint(hint, width), " · ")
	for i, part := range parts {
		key, does, _ := strings.Cut(part, " ")
		parts[i] = styleKey.Render(key) + " " + styleDim.Render(does)
	}
	return strings.Join(parts, styleDim.Render(" · "))
}

// columns stands two blocks side by side with a rule between them, rows tall
func columns(left []string, leftWidth int, right []string, rightWidth, rows int) []string {
	rule := " " + styleBorder.Render("│") + " "
	out := make([]string, rows)
	for i := range out {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = padTo(cutToWidth(l, leftWidth), leftWidth) + rule + cutToWidth(r, rightWidth)
	}
	return out
}

// splitWidths shares a panel between its list and its details; false says it is too narrow for both
func splitWidths(inner, least, most int) (list, details int, split bool) {
	if inner < splitMin {
		return inner, inner, false
	}
	list = min(max(inner*3/8, least), most)
	return list, inner - list - splitGap, true
}

// withBar puts a scroll bar down the right of the rows in view; everything in view needs no bar
func withBar(seen []string, width, at, total int) []string {
	shown := len(seen)
	if shown == 0 || total <= shown {
		return seen
	}
	size := max(shown*shown/total, 1)
	from := at * (shown - size) / max(total-shown, 1)
	out := make([]string, shown)
	for i, row := range seen {
		mark := styleBorder.Render("│")
		if i >= from && i < from+size {
			mark = styleKey.Render("┃")
		}
		out[i] = padTo(cutToWidth(row, width-2), width-1) + mark
	}
	return out
}

// keepInView is the first line of a window of rows that keeps the line at the cursor in sight
func keepInView(top, cursor, rows, total int) int {
	if cursor < top {
		top = cursor
	} else if cursor >= top+rows {
		top = cursor - rows + 1
	}
	return min(max(top, 0), max(total-rows, 0))
}

// pickedRow is the row under the cursor on a ground of its own; its own colours give way to it
func pickedRow(row string, width int) string {
	return stylePicked.Render(padTo(cutToWidth(ansi.Strip(row), width), width))
}
