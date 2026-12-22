package tui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

const (
	fadeSteps    = 12                    // the shades an edge fades through, each drawn as one run
	cometCells   = 18                    // how long the light running along a working box's edge is
	cometStep    = 40 * time.Millisecond // how long it takes over one cell
	placeholdMin = 44                    // the box width from which an empty one says what it is for
	hintMin      = 24                    // the box width from which its lower edge names the keys
	measureMin   = 40                    // the tokens from which a prompt's size is worth saying
)

// boxMood is what the prompt box is for right now: its colour, its name, and the keys that matter
type boxMood struct {
	title, hint, placeholder string
	ink                      string // a theme colour
	moving                   bool   // the model is at work, so a light runs along the edge
}

// mood reads the box's state: a question comes first, then a command being typed, then the run
func (m *model) mood() boxMood {
	typed, p := m.input.Value(), m.painted
	switch {
	case m.awaitingWords():
		return boxMood{title: "answer", ink: p.Warn, hint: "esc stops the run · enter answers"}
	case strings.HasPrefix(typed, "/skill:"):
		return boxMood{title: "skill", ink: p.Cyan, moving: m.running, hint: "tab completes · enter sends"}
	case strings.HasPrefix(typed, "/"):
		return boxMood{title: "command", ink: p.Cyan, moving: m.running, hint: "tab completes · enter runs it"}
	case m.compacting:
		return boxMood{title: "summarising", ink: p.Tool, moving: true, placeholder: "what you type goes when the summary is written",
			hint: "esc stops · enter queues"}
	case m.running && typed == "" && len(m.agent.Waiting()) > 0:
		return boxMood{title: "working", ink: p.Tool, moving: true, hint: "esc stops · enter sends it now"}
	case m.running:
		return boxMood{title: "working", ink: p.Tool, moving: true, placeholder: "add to the run, or change its course",
			hint: "esc stops · enter queues · ctrl+enter sends now"}
	case typed == "":
		return boxMood{title: "ask", ink: p.Accent, placeholder: "what should we work on?",
			hint: "↑ history · @ picture · / commands"}
	}
	return boxMood{title: "ask", ink: p.Accent, hint: "shift+enter new line · enter sends"}
}

// promptLines is the input in its box: the mark on the first line, its size or the scroll above, the keys below
func (m *model) promptLines() string {
	mood, inner := m.mood(), m.width-4
	m.input.Placeholder = ""
	if inner >= placeholdMin {
		m.input.Placeholder = mood.placeholder
	}
	ink := lipgloss.NewStyle().Foreground(colour(mood.ink))
	lines := strings.Split(m.boxView(), "\n")
	for i := range lines {
		lead := strings.Repeat(" ", lipgloss.Width(promptMark))
		if i == 0 {
			lead = ink.Bold(true).Render(promptMark)
		}
		lines[i] = lead + lines[i]
	}
	if inner < 1 {
		return strings.Join(lines, "\n")
	}
	label := ""
	if said := m.measure(); said != "" {
		label = styleDim.Render(said)
	}
	if mark := m.scrollMark(); mark != "" {
		label = styleWarn.Render(mark)
	}
	hint := ""
	if m.width >= hintMin {
		hint = hintLine(mood.hint, m.width-8)
	}
	shades, light := m.fade(mood.ink), -1
	if mood.moving {
		light = int(time.Since(m.started) / cometStep)
	}
	rows := []string{boxEdge("╭─", "─╮", ink.Bold(true).Render(mood.title), label, m.width, shades, light)}
	left, right := ink.Render("│"), shades[len(shades)-1].Render("│")
	if len(shades) < fadeSteps && !mood.moving {
		right = left // an edge that does not fade ends in the colour it began in
	}
	for _, line := range lines {
		rows = append(rows, left+" "+padTo(cutToWidth(line, inner), inner)+" "+right)
	}
	if light >= 0 {
		light += m.width // the light goes round the box: it is on the lower edge while it is off the upper one
	}
	return strings.Join(append(rows, boxEdge("╰─", "─╯", "", hint, m.width, shades, light)), "\n")
}

// boxEdge is one edge of the box, its line fading from left to right, with words near either end
func boxEdge(open, end, title, label string, width int, shades []lipgloss.Style, light int) string {
	line := []rune(open + strings.Repeat("─", max(width-lipgloss.Width(open)-lipgloss.Width(end), 0)) + end)
	if len(line) > width {
		line = line[:max(width, 0)]
	}
	var words []placed
	free := 3
	if title != "" {
		words = append(words, placed{at: 2, text: " " + title + " "})
		free += lipgloss.Width(title) + 2
	}
	if w := lipgloss.Width(label) + 2; label != "" && free+w+2 < width {
		words = append(words, placed{at: width - w - 2, text: " " + label + " "})
	}
	var out strings.Builder
	at, back := 0, title == "" // the lower edge has no title
	for _, word := range words {
		out.WriteString(shadeRun(line, at, word.at, shades, light, back))
		out.WriteString(word.text)
		at = word.at + lipgloss.Width(word.text)
	}
	out.WriteString(shadeRun(line, at, len(line), shades, light, back))
	return cutToWidth(out.String(), max(width, 2))
}

// placed is words on an edge and the cell they start at
type placed struct {
	at   int
	text string
}

// shadeRun draws cells from..to of an edge, neighbours of one shade as one run; back has the light run leftwards
func shadeRun(line []rune, from, to int, shades []lipgloss.Style, light int, back bool) string {
	var out strings.Builder
	shadeAt := func(cell int) int {
		if light >= 0 {
			if back {
				cell = len(line) - 1 - cell
			}
			if behind := light%(2*len(line)) - cell; behind >= 0 && behind < cometCells {
				return behind * (len(shades) - 1) / cometCells
			}
			return len(shades) - 1
		}
		if len(shades) < fadeSteps {
			return 0 // two flat colours do not fade: the edge is the first of them
		}
		return cell * len(shades) / max(len(line), 1)
	}
	for at := from; at < min(to, len(line)); {
		shade, end := shadeAt(at), at+1
		for end < min(to, len(line)) && shadeAt(end) == shade {
			end++
		}
		out.WriteString(shades[shade].Render(string(line[at:end])))
		at = end
	}
	return out.String()
}

// boxFade is the shades of an edge as last mixed, and what they were mixed for
type boxFade struct {
	ink    string
	gen    int
	shades []lipgloss.Style
}

// fade is an edge's shades from a mood's colour to the border's, mixed once for each mood and theme
func (m *model) fade(ink string) []lipgloss.Style {
	if m.boxFade.ink == ink && m.boxFade.gen == paletteGen && len(m.boxFade.shades) > 0 {
		return m.boxFade.shades
	}
	shades := shadesOf(ink, m.painted.Border)
	m.boxFade = boxFade{ink: ink, gen: paletteGen, shades: shades}
	return shades
}

// shadesOf mixes the way from one theme colour to another; the terminal's own colours do not mix, so they stay two
func shadesOf(ink, border string) []lipgloss.Style {
	if !strings.HasPrefix(ink, "#") || !strings.HasPrefix(border, "#") {
		return []lipgloss.Style{lipgloss.NewStyle().Foreground(colour(ink)), lipgloss.NewStyle().Foreground(colour(border))}
	}
	var shades []lipgloss.Style
	for _, c := range lipgloss.Blend1D(fadeSteps, colour(ink), colour(border)) {
		shades = append(shades, lipgloss.NewStyle().Foreground(c))
	}
	return shades
}

// boxSize is what a prompt was last measured at, kept because a held paste may be megabytes
type boxSize struct{ value, said string }

// measure says how much a prompt carries, pastes counted whole; a short one says nothing
func (m *model) measure() string {
	value := m.input.Value()
	if value == m.boxSize.value {
		return m.boxSize.said
	}
	var said []string
	if n := agent.PicturesNamed(value); n > 0 {
		said = append(said, plural(n, "picture"))
	}
	whole := m.pastes.expand(value)
	if lines := strings.Count(whole, "\n") + 1; lines > 1 {
		said = append(said, groupDigits(lines)+" lines")
	}
	if tokens := int(float64(len(whole)) / max(m.agent.Usage().BytesPerTok, 1)); tokens >= measureMin {
		said = append(said, fmt.Sprintf("~%s tokens", tokCount(tokens)))
	}
	m.boxSize = boxSize{value: value, said: strings.Join(said, " · ")}
	return m.boxSize.said
}

// boxToken is what stands out in a prompt: a picture's path, and a paste held out of the box
var boxToken = regexp.MustCompile(`(?i)@"[^"]+"|@\S+\.(?:png|jpe?g|gif|webp)\b|\[Pasted text #\d+[^\]]*\]`)

// boxCommand is the command a prompt opens with
var boxCommand = regexp.MustCompile(`^/[\w:.-]+`)

// cursorCode is how the box draws its cursor, which a colour laid over it would hide
const cursorCode = "\x1b[7"

// inkTokens colours the command, pictures and pastes in the box as drawn, leaving the cursor's cell alone
func inkTokens(drawn string, opensWithCommand bool) string {
	rows := strings.Split(drawn, "\n")
	for i, row := range rows {
		plain := ansi.Strip(row)
		found := boxToken.FindAllStringIndex(plain, -1)
		if i == 0 && opensWithCommand {
			found = append(boxCommand.FindAllStringIndex(plain, 1), found...)
		}
		if len(found) == 0 {
			continue
		}
		cursor := -1
		if at := strings.Index(row, cursorCode); at >= 0 {
			cursor = ansi.StringWidth(row[:at])
		}
		var ranges []lipgloss.Range
		for _, f := range found {
			from, to := ansi.StringWidth(plain[:f[0]]), ansi.StringWidth(plain[:f[1]])
			if cursor >= from && cursor < to {
				ranges = append(ranges, lipgloss.NewRange(from, cursor, styleCode))
				from = cursor + 1
			}
			if from < to {
				ranges = append(ranges, lipgloss.NewRange(from, to, styleCode))
			}
		}
		rows[i] = lipgloss.StyleRanges(row, ranges...)
	}
	return strings.Join(rows, "\n")
}
