package tools

import "strings"

// outerSpace is the whitespace a loose match leaves off both ends of old_text.
const outerSpace = " \t\r\n"

// fitIndent lays new_text at the file's indentation after a match that ignored the model's own
func fitIndent(current string, start, end int, old, newText string) (int, string) {
	lineStart := strings.LastIndexByte(current[:start], '\n') + 1
	if strings.Trim(current[lineStart:start], " \t") != "" {
		return start, newText // the match begins mid-line: there is no indentation of its own to fit
	}
	lead := old[:len(old)-len(strings.TrimLeft(old, outerSpace))]
	trail := old[len(strings.TrimRight(old, outerSpace)):]
	firstIndent := lead[strings.LastIndexByte(lead, '\n')+1:]
	// the match left old_text's outer whitespace out, so the same outer whitespace leaves new_text
	body := newText
	if trail != "" && strings.HasSuffix(body, trail) {
		body = body[:len(body)-len(trail)]
	}
	if strings.HasPrefix(body, lead) {
		body = body[len(lead)-len(firstIndent):] // leading blank lines go, the first line's indent stays
	}
	oldLines := strings.Split(old[len(lead)-len(firstIndent):len(old)-len(trail)], "\n")
	fileLines := strings.Split(current[lineStart:end], "\n")

	// lines pair up when the match kept old_text's line breaks; otherwise only the first line is known
	paired := len(oldLines) == len(fileLines)
	known := map[string]string{}
	for i := range min(len(oldLines), len(fileLines)) {
		if !paired && i > 0 {
			break
		}
		if strings.TrimSpace(oldLines[i]) == "" {
			continue
		}
		if _, seen := known[indentOf(oldLines[i])]; !seen {
			known[indentOf(oldLines[i])] = indentOf(fileLines[i])
		}
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := indentOf(line)
		if paired && i < len(oldLines) && strings.TrimSpace(oldLines[i]) != "" && indent == indentOf(oldLines[i]) {
			lines[i] = indentOf(fileLines[i]) + line[len(indent):] // the same line, kept where it was
			continue
		}
		if from, ok := longestKnown(known, indent); ok {
			lines[i] = known[from] + line[len(from):]
		}
	}
	return lineStart, strings.Join(lines, "\n")
}

// longestKnown is the longest indentation the match explained that this one starts with
func longestKnown(known map[string]string, indent string) (string, bool) {
	best, found := "", false
	for from := range known {
		if strings.HasPrefix(indent, from) && (!found || len(from) > len(best)) {
			best, found = from, true
		}
	}
	return best, found
}

// indentOf is a line's leading spaces and tabs.
func indentOf(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}
