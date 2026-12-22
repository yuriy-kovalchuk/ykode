package tui

import (
	"fmt"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

// sessionsScreen is /sessions: this project's saved conversations, and choosing one for this run
type sessionsScreen struct {
	chooser
	conversations []session.Conversation
	root          string // which project's conversations this run may take over
	current       string // the conversation this run is in, so the marks do not lie after a switch
	now           time.Time
	waiting       bool                  // the saved conversations are still being read
	take          func(id string) error // what the run does with a chosen conversation: continue it
	dir           string
	preview       preview // the conversation under the cursor, read from its file
}

// sessionLimit is how many conversations the list reads, newest first; --continue takes an id
const sessionLimit = 100

// sessionsFoundMsg is the saved conversations, read beside the screen: a hundred long ones take a second
type sessionsFoundMsg struct {
	list []session.Conversation
	err  error
}

// openSessions puts an empty list on the screen and returns what reads the saved conversations
func (m *model) openSessions() tea.Cmd {
	s := &sessionsScreen{
		chooser: newChooser("sessions", fmt.Sprintf("conversations in %s", shortenHome(m.cfg.SessionDir)),
			"type to narrow · ↑/↓ moves · tab reads it · enter continues it here · esc closes"),
		root:    m.cfg.Root,
		current: m.cfg.Session,
		waiting: true,
		take:    m.continueWith,
		dir:     m.cfg.SessionDir,
	}
	s.readHint = "↑/↓ scrolls · ←/→ another one · enter continues it here · esc goes back"
	s.read, s.roomy = s.whole, true
	m.picker = s
	dir := m.cfg.SessionDir
	return func() tea.Msg {
		list, err := session.Describe(dir, sessionLimit)
		return sessionsFoundMsg{list: list, err: err}
	}
}

// sessionsFound fills the list where it stands, or closes it with the reason there is none
func (m *model) sessionsFound(msg sessionsFoundMsg) tea.Cmd {
	s, open := m.picker.(*sessionsScreen)
	if !open {
		return nil // esc closed it before the reading ended
	}
	if msg.err != nil || len(msg.list) == 0 {
		m.picker = nil
		if msg.err != nil {
			m.log.notice("sessions: " + msg.err.Error())
			return nil
		}
		m.log.notice("nothing saved yet for this project: a conversation starts being saved at its first message")
		return nil
	}
	s.conversations, s.now, s.waiting = msg.list, time.Now(), false
	s.load(s.sessionRows())
	return s.peek(0)
}

// keys is the list's, with this screen's choice in it; a cursor that moved has its conversation read
func (s *sessionsScreen) keys(msg tea.Msg) (tea.Cmd, overlayNext, bool) {
	before := s.shown()
	cmd, next, taken := s.chooser.keys(msg, s.pick)
	if next == stayOpen && s.shown() != before {
		cmd = tea.Batch(cmd, s.peek(previewWait))
	}
	return cmd, next, taken
}

// view is the list with the chosen conversation's details below it.
func (s *sessionsScreen) view(width, height int) string {
	return s.chooser.view(width, height, s.sessionDetail)
}

// sessionRows are the conversations in date order: when, how much, which project, what it began
func (s *sessionsScreen) sessionRows() []listRow {
	rows := make([]listRow, len(s.conversations))
	for i, c := range s.conversations {
		rows[i] = listRow{
			id:   c.ID,
			mark: s.markFor(c),
			lead: relTime(s.now.Sub(c.Used)),
			text: c.First,
			hay:  c.Root + " " + c.First,

			group: dayGroup(s.now, c.Used),
			cells: []listCell{{text: padTo(fmt.Sprintf("%d msgs", c.Messages), 9), alone: true},
				{text: padTo(trimProject(c.Root), 12), wide: true}},
		}
	}
	return rows
}

// markFor tells this run's, this project's, and another project's conversation apart in one cell.
func (s *sessionsScreen) markFor(c session.Conversation) string {
	switch {
	case c.ID == s.current:
		return "@"
	case c.Root != s.root:
		return "·"
	}
	return "*"
}

// sessionHead says which conversation the details are about and when it was last written
func (s *sessionsScreen) sessionHead(c session.Conversation) string {
	if s.inner < listWide {
		return fmt.Sprintf("%s · %d msgs · %s", c.ID, c.Messages, relTime(s.now.Sub(c.Used)))
	}
	return fmt.Sprintf("%s · %d messages · last written %s", c.ID, c.Messages, c.Used.Format("02 Jan 2006 15:04"))
}

// sessionDetail is the cursor's conversation: its first ask, when and where written, and where it stopped
func (s *sessionsScreen) sessionDetail(id string) []string {
	if s.waiting {
		return []string{"reading the saved conversations…"}
	}
	c := s.conversation(id)
	if c.ID == "" {
		return nil
	}
	var lines []string
	if s.beside {
		lines = append(lines, styleAccent.Render(screenRow(c.First, s.inner)))
	}
	lines = append(lines, styleDim.Render(s.sessionHead(c)), styleDim.Render(shortenHome(c.Root)))
	switch {
	case c.ID == s.current:
		lines = append(lines, styleWarn.Render("this is the conversation this run is in"))
	case c.Root != s.root:
		lines = append(lines, styleWarn.Render("ykode --continue "+c.ID+" --root "+c.Root))
	}
	if room := s.room - len(lines) - 2; room >= previewMin {
		lines = append(append(lines, ""), s.stopped(c, s.inner, room+1)...)
	}
	return lines
}

func (s *sessionsScreen) conversation(id string) session.Conversation {
	for _, c := range s.conversations {
		if c.ID == id {
			return c
		}
	}
	return session.Conversation{}
}

// pick puts the chosen conversation in this run's place, or leaves the reason on the box
func (s *sessionsScreen) pick(id string) (tea.Cmd, overlayNext) {
	c := s.conversation(id)
	switch {
	case id == s.current:
		s.note = "this is the conversation this run is in"
		return nil, stayOpen
	case c.Root != s.root:
		s.note = "that conversation belongs to another project: continue it there"
		return nil, stayOpen
	}
	if err := s.take(id); err != nil {
		s.note = "that conversation could not be continued: " + err.Error()
		return nil, stayOpen
	}
	return nil, closeOverlay
}

// continueWith takes a saved conversation over; the one given up stays whole for the list
func (m *model) continueWith(id string) error {
	if err := m.agent.ContinueFrom(m.cfg.SessionDir, id); err != nil {
		return err
	}
	m.cfg.Session, m.cfg.SessionFile = id, m.agent.SessionFile()

	// the screen holds the conversation that was given up, and the walk-back holds its asks
	m.log.forget()
	m.sel = selection{}
	asks := resume(&m.log, id, m.agent.Conversation())
	m.history, m.histIdx = asks, len(asks)
	m.log.notice("what this run was doing stays saved: it is in the list again")
	return nil
}

// trimProject keeps the last path part: the row has room for the conversation, not the path
func trimProject(root string) string {
	if base := filepath.Base(root); base != "." && base != "/" && base != root {
		return base
	}
	return shortenHome(root)
}

// dayGroup is the heading a conversation is listed under, by how long ago it was written
func dayGroup(now, used time.Time) string {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !used.Before(midnight):
		return "today"
	case !used.Before(midnight.AddDate(0, 0, -1)):
		return "yesterday"
	case !used.Before(midnight.AddDate(0, 0, -6)):
		return "this week"
	}
	return "earlier"
}

// relTime is when a conversation was last written: minutes and hours, then days
func relTime(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// pickerMsg gives the list its key and closes it when it is done.
func (m *model) pickerMsg(msg tea.Msg) (tea.Cmd, bool) {
	cmd, next, taken := m.picker.keys(msg)
	if !taken {
		return nil, false
	}
	if next == closeOverlay {
		m.picker = nil
		m.refresh()
	}
	return cmd, true
}
