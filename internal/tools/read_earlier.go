package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// ReadEarlier lets the model read what left its context: words, thinking, calls and their results
type ReadEarlier struct {
	past   Earlier
	budget int // bytes one result may use; 0 means defaultResultBytes
}

// PastEntry is one thing that happened earlier, numbered so a later call can go on from it
type PastEntry struct {
	Number int
	Kind   string // user, thought, answer, call or result
	Text   string
}

// Earlier hands over what the conversation has let go of, oldest first
type Earlier interface {
	Earlier() ([]PastEntry, error)
}

const (
	earlierExcerpt = 1200 // bytes of an entry a search shows around the first match
	earlierNotes   = 256  // room for the opening line and the one saying where to go on
	earlierHead    = 32   // what an entry's own number and kind cost
)

func NewReadEarlier(past Earlier, budget int) *ReadEarlier {
	return &ReadEarlier{past: past, budget: budget}
}

func (*ReadEarlier) Name() string { return "read_earlier" }
func (*ReadEarlier) Class() Class { return ClassReads }

func (*ReadEarlier) Description() string {
	return "Read the part of this conversation that a summary replaced or that was dropped for room: messages, your own thinking, calls and results. Use it when the summary lacks a detail you need."
}

func (*ReadEarlier) Schema() json.RawMessage {
	return json.RawMessage(`{
	  "type": "object",
	  "properties": {
	    "search": {"type": "string", "description": "words an entry must all contain; leave out to read in order"},
	    "from": {"type": "integer", "description": "entry number to start at"}
	  }
	}`)
}

type earlierInput struct {
	Search string `json:"search"`
	From   int    `json:"from"`
}

func (t *ReadEarlier) Run(ctx context.Context, args json.RawMessage) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var in earlierInput
	if err := decodeArgs(args, &in); err != nil {
		return "", err
	}
	var all []PastEntry
	if t.past != nil {
		var err error
		if all, err = t.past.Earlier(); err != nil {
			return "", fmt.Errorf("read_earlier: %w", err)
		}
	}
	if len(all) == 0 {
		return "nothing earlier is saved for this conversation beyond what is in your context", nil
	}
	room := max(resultCap(t.budget)-earlierNotes, minAimBytes)
	words := strings.Fields(strings.ToLower(in.Search))
	var b strings.Builder
	for _, e := range all {
		if e.Number < in.From || !holdsAll(e.Text, words) {
			continue
		}
		text := excerpt(e.Text, words, room-earlierHead)
		if b.Len() > 0 && b.Len()+len(text)+earlierHead > room {
			fmt.Fprintf(&b, "\n[there is more; continue with from=%d]", e.Number)
			break
		}
		fmt.Fprintf(&b, "\n%d. %s: %s\n", e.Number, e.Kind, text)
	}
	if b.Len() == 0 {
		return "no earlier entry fits; try other or fewer words, or leave out search to read in order", nil
	}
	return "from earlier in this conversation, as it was then:\n" + b.String(), nil
}

func holdsAll(text string, words []string) bool {
	if len(words) == 0 {
		return true
	}
	lower := strings.ToLower(text)
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(lower, w) })
}

// excerpt is an entry cut to its room: around the first word searched for, else from its beginning
func excerpt(text string, words []string, room int) string {
	at := 0
	if len(words) > 0 {
		at, room = strings.Index(strings.ToLower(text), words[0]), min(room, earlierExcerpt)
	}
	if len(text) <= room {
		return text
	}
	// lower case can differ in length, so the place found is held inside the text
	start := min(max(at-room/3, 0), len(text)-room)
	cut := strings.ToValidUTF8(text[start:start+room], "")
	return fmt.Sprintf("%s\n[bytes %d-%d of %d; search for words in it to read another part]", cut, start+1, start+room, len(text))
}

// earlierShape words a look back for a row: what was searched for, and where it started
func earlierShape(in earlierInput) string {
	var parts []string
	if search := strings.TrimSpace(in.Search); search != "" {
		parts = append(parts, fmt.Sprintf("%q", verbatimLine(search, describeChars)))
	}
	if in.From > 1 {
		parts = append(parts, fmt.Sprintf("from %d", in.From))
	}
	if len(parts) == 0 {
		return "from the start"
	}
	return strings.Join(parts, " · ")
}
