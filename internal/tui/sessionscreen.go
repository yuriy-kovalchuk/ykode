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
	m.picker = &sessionsScreen{
		chooser: newChooser("sessions", fmt.Sprintf("conversations in %s", shortenHome(m.cfg.SessionDir)),
			"enter continues it here · type to narrow · ↑/↓ moves · esc closes"),
		root:    m.cfg.Root,
		current: m.cfg.Session,
		waiting: true,
		take:    m.continueWith,
	}
	dir := m.cfg.SessionDir
	return func() tea.Msg {
		list, err := session.Describe(dir, sessionLimit)
		return sessionsFoundMsg{list: list, err: err}
	}
}

// sessionsFound fills the list where it stands, or closes it with the reason there is none
func (m *model) sessionsFound(msg sessionsFoundMsg) {
	s, open := m.picker.(*sessionsScreen)
	if !open {
		return // esc closed it before the reading ended
	}
	if msg.err != nil || len(msg.list) == 0 {
		m.picker = nil
		if msg.err != nil {
			m.log.notice("sessions: " + msg.err.Error())
			return
		}
		m.log.notice("nothing saved yet for this project: a conversation starts being saved at its first message")
		return
	}
	s.conversations, s.now, s.waiting = msg.list, time.Now(), false
	s.load(s.sessionRows())
}

// keys is the list's, with this screen's choice in it.
func (s *sessionsScreen) keys(msg tea.Msg) (tea.Cmd, overlayNext, bool) {
	return s.chooser.keys(msg, s.pick)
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
			cells: []listCell{{text: padTo(fmt.Sprintf("%d msgs", c.Messages), 9)},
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

// sessionHead says which conversation the pane is about and when it was last written
func (s *sessionsScreen) sessionHead(c session.Conversation) string {
	full := fmt.Sprintf("%s · %d messages · last written %s", c.ID, c.Messages, c.Used.Format("02 Jan 2006 15:04"))
	if s.inner < listWide {
		return fmt.Sprintf("%s · %d msgs · %s", c.ID, c.Messages, relTime(s.now.Sub(c.Used)))
	}
	return full
}

// sessionDetail is the cursor's conversation: its id, when and where written, and its first ask
func (s *sessionsScreen) sessionDetail(id string) []string {
	if s.waiting {
		return []string{"reading the saved conversations…"}
	}
	c := s.conversation(id)
	if c.ID == "" {
		return nil
	}
	lines := []string{s.sessionHead(c)}
	lines = append(lines, shortenHome(c.Root))
	switch {
	case c.ID == s.current:
		lines = append(lines, styleWarn.Render("this is the conversation this run is in"))
	case c.Root != s.root:
		lines = append(lines, styleWarn.Render("ykode --continue "+c.ID+" --root "+c.Root))
	}
	if c.First != "" {
		lines = append(lines, styleDim.Render(c.First))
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
