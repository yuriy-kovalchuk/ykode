package agent

import (
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// callLoopLines is how many lines in a row must be old news: a real file repeats lines, but not only them
const callLoopLines = 200

// callRepeats catches arguments stuck in a loop, more patiently than an answer: files hold repeated lines
type callRepeats struct {
	partial strings.Builder
	seen    map[string]int
	streak  int
	last    byte
}

// add takes the next piece of one call's arguments, whose newlines arrive as the two characters \n
func (w *callRepeats) add(piece string) bool {
	split := w.last == '\\' && strings.HasPrefix(piece, "n") // the escape arrived in two pieces
	w.partial.WriteString(piece)
	if piece != "" {
		w.last = piece[len(piece)-1]
	}
	if !split && !strings.Contains(piece, `\n`) && !strings.Contains(piece, "\n") {
		return false // no line ended, so a long one costs nothing to wait for
	}
	lines := strings.Split(strings.ReplaceAll(w.partial.String(), `\n`, "\n"), "\n")
	w.partial.Reset()
	w.partial.WriteString(lines[len(lines)-1])
	for _, line := range lines[:len(lines)-1] {
		line = strings.TrimSpace(line)
		if len(line) < stuckLineMin {
			continue
		}
		w.seen[line]++
		if w.seen[line] <= stuckLineLimit {
			w.streak = 0
			continue
		}
		if w.streak++; w.streak >= callLoopLines {
			return true
		}
	}
	return false
}

// callLoops feeds a piece to the watch of the call it belongs to.
func callLoops(watches map[int]*callRepeats, piece *llm.CallDelta) bool {
	if piece == nil || piece.Args == "" {
		return false
	}
	w := watches[piece.Index]
	if w == nil {
		w = &callRepeats{seen: map[string]int{}}
		watches[piece.Index] = w
	}
	return w.add(piece.Args)
}
