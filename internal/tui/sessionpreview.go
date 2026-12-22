package tui

import (
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

const (
	previewWait = 120 * time.Millisecond // a cursor passing over a conversation does not have it read
	previewMin  = 5                      // the fewest rows worth showing the end of a conversation in
	previewTail = 8                      // the messages the end is drawn from
)

// preview is one saved conversation as read from its file: its end for the pane, all of it for the reader
type preview struct {
	id    string
	err   error
	end   transcript
	whole transcript
}

// peekMsg says the cursor has rested on a conversation long enough to read it
type peekMsg struct{ id string }

// peekedMsg is that conversation, read beside the screen because a long one takes a while
type peekedMsg struct {
	id       string
	messages []llm.Message
	err      error
}

// peek asks for the conversation under the cursor, once the cursor has stayed there for wait
func (s *sessionsScreen) peek(wait time.Duration) tea.Cmd {
	id := s.shown()
	if id == "" || id == s.preview.id {
		return nil
	}
	if wait == 0 {
		return s.readFile(id)
	}
	return tea.Tick(wait, func(time.Time) tea.Msg { return peekMsg{id: id} })
}

func (s *sessionsScreen) readFile(id string) tea.Cmd {
	path := filepath.Join(s.dir, id+".jsonl")
	return func() tea.Msg {
		saved, err := session.LoadAll(path, "")
		return peekedMsg{id: id, messages: saved.Messages, err: err}
	}
}

// peeked keeps what was read, unless the cursor has moved on since
func (s *sessionsScreen) peeked(msg peekedMsg) {
	if msg.id != s.shown() {
		return
	}
	root := s.conversation(msg.id).Root
	s.preview = preview{id: msg.id, err: msg.err, end: transcript{root: root}, whole: transcript{root: root}}
	s.preview.whole.replay(msg.messages)
	s.preview.end.replay(lastMessages(msg.messages, previewTail))
}

// lastMessages is the end of a conversation, never opening on an answer whose call was left out
func lastMessages(messages []llm.Message, keep int) []llm.Message {
	from := max(len(messages)-keep, 0)
	for from > 0 && messages[from].Role == "tool" {
		from--
	}
	return messages[from:]
}

// stopped is the end of a conversation in rows, under a heading that says so
func (s *sessionsScreen) stopped(c session.Conversation, width, rows int) []string {
	title := "── where it stopped "
	head := styleBorder.Render(title + strings.Repeat("─", max(width-len([]rune(title)), 0)))
	switch {
	case s.preview.id != c.ID:
		return []string{head, styleDim.Render("reading…")}
	case s.preview.err != nil:
		return append([]string{head}, wrap(s.preview.err.Error(), width)...)
	}
	drawn := trimBlank(s.preview.end.rows(width))
	return append([]string{head}, drawn[max(len(drawn)-(rows-1), 0):]...)
}

// whole is every message of a conversation, drawn as the session draws them
func (s *sessionsScreen) whole(id string, width int) []string {
	switch {
	case s.preview.id != id:
		return []string{styleDim.Render("reading…")}
	case s.preview.err != nil:
		return wrap(s.preview.err.Error(), width)
	}
	return trimBlank(s.preview.whole.rows(width))
}

// trimBlank leaves out the blank rows a transcript ends on
func trimBlank(rows []string) []string {
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}
