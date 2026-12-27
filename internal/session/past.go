package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// Past is one message a log ever took, and whether the conversation has since let go of it
type Past struct {
	Message llm.Message
	Gone    bool // folded into a summary or dropped for room: only the log still has it
}

// Record is every message since the conversation last started over, in the order they were said
func Record(path string) ([]Past, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	var r replay
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		var l logLine
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			if !strings.HasSuffix(string(data), line) {
				return nil, fmt.Errorf("session: %s line %d: %w", filepath.Base(path), i+1, err)
			}
			break // the tail was cut short: what is whole still counts
		}
		r.take(l)
	}
	past := make([]Past, len(r.said))
	for i, m := range r.said {
		past[i] = Past{Message: m, Gone: true}
	}
	for _, at := range r.live {
		if at >= 0 {
			past[at].Gone = false
		}
	}
	return past, nil
}

// replay follows a log without forgetting: live says where in said each message of the conversation is
type replay struct {
	said []llm.Message
	live []int // -1 is a summary, which stands for what was said rather than being part of it
}

func (r *replay) take(l logLine) {
	switch {
	case l.isHeader():
	case l.Boundary == boundaryCleared:
		*r = replay{}
	case l.Boundary != "":
		r.keep(l.Kept, l.Boundary == boundaryFolded)
	case l.isChange():
		r.change(l.change)
	case l.Role != "":
		r.add(l.message())
	}
}

func (r *replay) add(m llm.Message) {
	r.live = append(r.live, len(r.said))
	r.said = append(r.said, m)
}

// keep reads a boundary: its messages are copies of ones already said, except the summary or a repair
func (r *replay) keep(kept []record, folded bool) {
	before := r.live
	r.live = nil
	for _, k := range kept {
		m, found := k.message(), false
		for i, at := range before {
			if at >= 0 && sameMessage(r.said[at], m) {
				r.live, before, found = append(r.live, at), before[i+1:], true
				break
			}
		}
		switch {
		case found:
		case folded:
			r.live = append(r.live, -1)
		default:
			r.add(m)
		}
	}
}

// change applies a line by position, passing over one that points outside, as a resume does
func (r *replay) change(c change) {
	if c.Revised != nil && c.Message != nil && *c.Revised >= 0 && *c.Revised < len(r.live) {
		if at := r.live[*c.Revised]; at >= 0 {
			r.said[at] = c.Message.message()
		}
	}
	if len(c.Removed) == 2 && c.Removed[0] >= 0 && c.Removed[0] <= c.Removed[1] && c.Removed[1] <= len(r.live) {
		r.live = append(r.live[:c.Removed[0]:c.Removed[0]], r.live[c.Removed[1]:]...)
	}
}

// sameMessage says two lines of a log hold one message, by what tells a message from its neighbours
func sameMessage(a, b llm.Message) bool {
	return a.Role == b.Role && a.CallID == b.CallID && a.ToolCallID == b.ToolCallID &&
		len(a.ToolCalls) == len(b.ToolCalls) && a.Content == b.Content && a.Reasoning == b.Reasoning
}
