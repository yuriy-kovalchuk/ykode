package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// handleKey sends a key or a paste to its owner: question, session keys, scrolling, then the box
func (m *model) handleKey(msg tea.Msg) (tea.Model, tea.Cmd) {
	key := "" // a paste is no key: it only ever reaches the typing box
	if press, ok := msg.(tea.KeyPressMsg); ok {
		key = press.String()
	}
	if key != "ctrl+c" && key != "" {
		m.quitAsked = false // any other key says the session goes on
	}
	switch key {
	case "enter", "ctrl+enter":
		m.suggest = nil
		if m.awaitingWords() {
			m.answerWords() // the model asked in words, so the box is what answers
			return m, nil
		}
		if key == "ctrl+enter" {
			return m.submitNow()
		}
		return m.submit()
	}
	if key == "ctrl+v" && len(m.pending) == 0 {
		return m, m.pastePicture() // a picture on the clipboard is saved and named; text falls through to a paste
	}
	if cmd, ok := m.sessionKey(key); ok {
		return m, cmd
	}
	if m.scrollKey(key) {
		return m, nil
	}
	if m.arrowKey(key) {
		return m, nil
	}
	if m.holdPaste(msg) {
		return m, nil // a long paste is one token in the box: its lines would slow every key after it
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.trackSuggestions()
	m.fitInput() // after the suggestions: the box is sized against the rows the bottom will hold
	m.layout()
	return m, cmd
}

// sessionKey handles the keys acting on the session, not the text; the bool says it was one
func (m *model) sessionKey(key string) (tea.Cmd, bool) {
	switch key {
	case "ctrl+c":
		if m.running {
			m.cancelRun()
			return nil, true
		}
		return m.askToQuit(), true
	case "esc":
		switch {
		case m.suggest != nil:
			m.dismissSuggestions() // a list on the screen is dismissed before a run is stopped
			m.refresh()
		case m.sel.shown:
			m.sel = selection{} // so is a marking, which is drawn over the session
		case m.running:
			m.cancelRun()
		default:
			return nil, false
		}
		return nil, true
	case "f1", "ctrl+/", "ctrl+_", "ctrl+shift+7", "ctrl+shift+/":
		// f1 is on every layout; ctrl+/ comes as ctrl+_ from old terminals, as ctrl+shift+7 where / is shift+7
		m.toggleKeys()
	case "ctrl+o":
		m.planFolded = !m.planFolded
		m.refresh()
	case "ctrl+r":
		m.log.showWhole(!m.log.whole) // a command cut to its row is read whole, then folded back
		m.sel = selection{}           // the rows under the marking move
		m.log.rows(m.width)           // drawn now, so a reader scrolled up is not told of new output
		m.refresh()
	case "tab":
		m.completeCommand()
		m.refresh()
	case "ctrl+p", "ctrl+n":
		m.walkHistory(key == "ctrl+p")
		m.trackSuggestions()
		m.refresh()
	case "?":
		if m.input.Value() != "" {
			return nil, false // a question mark in a prompt is typed
		}
		m.toggleKeys() // kept from before f1 was the one key for it, as is a bare end below
	case "ctrl+end":
		// At the live end, ctrl+end remains the input's own editing binding.
		if m.view.atBottom() && !m.unseen {
			return nil, false
		}
		m.view.gotoBottom()
		m.unseen = false
	case "end":
		if m.input.Value() != "" {
			return nil, false
		}
		m.view.gotoBottom()
		m.unseen = false
	default:
		return nil, false
	}
	return nil, true
}

// askToQuit leaves on the second ctrl+c in a row: one key is too little to end a session on
func (m *model) askToQuit() tea.Cmd {
	if m.quitAsked {
		return tea.Quit
	}
	m.quitAsked = true
	m.quitGen++
	gen := m.quitGen
	return tea.Tick(flashFor, func(time.Time) tea.Msg { return quitLapsedMsg{gen: gen} })
}

func (m *model) toggleKeys() {
	m.showKeys = !m.showKeys
	m.refresh()
}

// scrollKey moves the transcript by a page; the old half-page keys edit as a shell's do once text is typed
func (m *model) scrollKey(key string) bool {
	rows := 0
	if (key == "ctrl+u" || key == "ctrl+d") && m.input.Value() != "" {
		return false
	}
	switch key {
	case "pgup":
		rows = -m.pageRows(false)
	case "pgdown":
		rows = m.pageRows(false)
	case "ctrl+u":
		rows = -m.pageRows(true)
	case "ctrl+d":
		rows = m.pageRows(true)
	default:
		return false
	}
	m.view.scroll(rows)
	if rows > 0 {
		m.seenIfAtBottom()
	}
	return true
}

// arrowKey takes the box's edges: a draft's caret goes to its start or end, then the arrows walk history
func (m *model) arrowKey(key string) bool {
	if key != "up" && key != "down" {
		return false
	}
	older := key == "up"
	info := m.input.LineInfo()
	if older && (m.input.Line() > 0 || info.RowOffset > 0) {
		return false // the caret has a row above it inside the box, a wrapped one included
	}
	if !older && (m.input.Line() < m.input.LineCount()-1 || info.RowOffset < info.Height-1) {
		return false
	}
	value := m.input.Value()
	recalled := m.histIdx < len(m.history) && value == m.history[m.histIdx]
	if value != "" && !recalled {
		switch {
		case older && m.input.Column() > 0:
			m.input.MoveToBegin()
			return true
		case !older:
			m.input.MoveToEnd() // nothing is newer than the prompt being written
			return true
		}
	}
	m.walkHistory(older)
	m.trackSuggestions()
	m.refresh()
	return true
}

// walkHistory steps through the prompts sent, with the unsent draft waiting at the end
func (m *model) walkHistory(older bool) {
	if m.histIdx >= len(m.history) || m.input.Value() != m.history[m.histIdx] {
		m.unsent = m.input.Value() // the box holds a line being written, not a prompt it stopped on
	}
	if older && m.histIdx > 0 {
		m.histIdx--
	} else if !older && m.histIdx < len(m.history) {
		m.histIdx++
	}
	if m.histIdx < len(m.history) {
		m.input.SetValue(m.history[m.histIdx])
		return
	}
	m.histIdx = len(m.history)
	m.input.SetValue(m.unsent)
}

// pageRows is how many rows one page takes: the rows the session has room for, or half of them.
func (m *model) pageRows(half bool) int {
	rows := m.view.height
	if half {
		rows /= 2
	}
	return max(rows, 1)
}
