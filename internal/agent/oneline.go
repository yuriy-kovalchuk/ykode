package agent

import "strings"

// oneLine squashes s onto one short line, cut to max runes: the notice and listing cutter
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "..."
	}
	return s
}
