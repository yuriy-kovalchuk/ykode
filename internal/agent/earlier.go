package agent

import (
	"errors"
	"os"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// earlierTool is the tool that reads what a fold replaced
const earlierTool = "read_earlier"

// saidBefore is how read_earlier reaches the saved conversation, which keeps what the window let go
type saidBefore struct{ a *Agent }

func (s saidBefore) Earlier() ([]tools.PastEntry, error) {
	path := s.a.opts.Session.Path()
	if path == "" {
		return nil, nil // nothing is saved, so nothing can be read back
	}
	past, err := session.Record(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return entriesOf(past), nil
}

// entriesOf lists what is gone; numbers count what is still there too, so a later fold moves none
func entriesOf(past []session.Past) []tools.PastEntry {
	var gone []tools.PastEntry
	number := 0
	looks := map[string]bool{} // a look back only repeats the record, so it is no part of it
	for _, p := range past {
		add := func(kind, text string) {
			if text = strings.TrimSpace(text); text == "" {
				return
			}
			number++
			if p.Gone {
				gone = append(gone, tools.PastEntry{Number: number, Kind: kind, Text: text})
			}
		}
		m := p.Message
		switch m.Role {
		case "user":
			add("user", session.WithoutEnvironment(m.Content))
		case "tool":
			if !looks[m.ToolCallID] {
				add("result", m.Content)
			}
		case "assistant":
			add("thought", m.Reasoning)
			add("answer", m.Content)
			clear(looks) // servers may reuse an id, which names a call only until the next reply
			for _, call := range m.ToolCalls {
				if call.Function.Name == earlierTool {
					looks[call.ID] = true
					continue
				}
				add("call", callWords(call))
			}
		}
	}
	return gone
}

func callWords(call llm.ToolCall) string {
	return call.Function.Name + " " + string(call.Function.Arguments)
}

// earlierOpen starts the line that tells a model where the folded turns can still be read
const (
	earlierOpen = "<earlier>"
	earlierNote = "\n\n" + earlierOpen + "\nThe turns this summary replaced, your thinking included, can still be read with read_earlier.\n</earlier>"
)

// earlierBlock ends a recap with that line, when there is a saved conversation and the tool to read it
func (a *Agent) earlierBlock() string {
	if _, offered := a.tools.Get(earlierTool); !offered || a.opts.Session.Path() == "" {
		return ""
	}
	return earlierNote
}
