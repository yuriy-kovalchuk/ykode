package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

// ownID, pickedID, foreignID: this run's, an earlier one here, and one another project wrote
const (
	ownID     = "s20260101-120000.000"
	pickedID  = "s20260101-110000.000"
	foreignID = "s20260101-100000.000"
)

// pickerModel is a screen that saves its own conversation and reads a folder holding two more
func pickerModel(t *testing.T) (*model, string) {
	t.Helper()
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions")
	saveConversation(t, sessions, ownID, dir, "what this run is doing")
	saveConversation(t, sessions, pickedID, dir, "fix the flaky timer test")
	saveConversation(t, sessions, foreignID, "/somewhere/else", "another project's ask")

	own := session.New(sessions, ownID, dir)
	a := agent.New(llm.NewClient("http://127.0.0.1:1/v1"), nil, "test-model",
		agent.Options{Session: own, Root: dir}, nil)
	m := newModel(context.Background(), a, NewHub(), config.Config{
		Root: dir, Session: ownID, SessionDir: sessions, SessionFile: own.Path(),
	})
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 40})
	return m, sessions
}

// saveConversation writes one that a resume would read back: an ask and what it got.
func saveConversation(t *testing.T, dir, id, root, ask string) {
	t.Helper()
	log := session.New(dir, id, root)
	for _, said := range []llm.Message{{Role: "user", Content: ask}, {Role: "assistant", Content: "done"}} {
		if err := log.Append(said); err != nil {
			t.Fatal(err)
		}
	}
}

// openList is /sessions typed at the prompt.
func openList(t *testing.T, m *model) string {
	t.Helper()
	m.input.SetValue("/sessions")
	_, cmd := m.Update(enter)
	if m.picker == nil {
		t.Fatal("/sessions did not open the list")
	}
	m.Update(cmd()) // the reading, which the screen does not wait for
	return stripCodes(m.render())
}

// rowHolding is the first list row saying what it looks for, to check a mark without coordinates
func rowHolding(view, want string) string {
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, want) {
			return line
		}
	}
	return ""
}

// the list names the conversations by what they were about, newest first, and says which is which
func TestSessionsOpensTheListOfSavedConversations(t *testing.T) {
	m, _ := pickerModel(t)
	view := openList(t, m)

	for _, want := range []string{"ykode · sessions", "3 conversations", "fix the flaky timer test",
		"another project's ask", "this is the conversation this run is in", "esc closes"} {
		if !strings.Contains(view, want) {
			t.Errorf("the list lacks %q:\n%s", want, view)
		}
	}
	if strings.Index(view, pickedID) > strings.Index(view, foreignID) {
		t.Error("the newest conversation is not first")
	}
	if row := rowHolding(view, "now   what this run is doing"); !strings.Contains(row, "@") {
		t.Errorf("this run's conversation is not marked out: %q", row)
	}
	if row := rowHolding(view, "another project's ask"); !strings.Contains(row, "·") {
		t.Errorf("another project's conversation is not told apart: %q", row)
	}
}

// typing narrows the list to the conversations that could be what you are looking for
func TestTypingNarrowsTheList(t *testing.T) {
	m, _ := pickerModel(t)
	openList(t, m)
	m.Update(typedKeys("timer"))

	view := stripCodes(m.render())
	if !strings.Contains(view, "fix the flaky timer test") {
		t.Errorf("the conversation that matches was hidden:\n%s", view)
	}
	if strings.Contains(view, foreignID) {
		t.Errorf("a conversation that does not match is still listed:\n%s", view)
	}
}

// enter gives the cursor's conversation to this run: the model reads it, the screen draws it
func TestEnterContinuesTheConversationUnderTheCursor(t *testing.T) {
	m, sessions := pickerModel(t)
	openList(t, m)
	m.Update(down)
	if view := stripCodes(m.render()); !strings.Contains(view, "enter continues it") {
		t.Errorf("the row that can be continued does not say so:\n%s", view)
	}
	m.Update(enter)

	if m.picker != nil {
		t.Fatal("the list stayed open after a conversation was continued")
	}
	if got := m.agent.Conversation(); len(got) != 3 || got[1].Content != "fix the flaky timer test" {
		t.Errorf("the run reads %d messages, the second being %q", len(got), got[min(1, len(got)-1)].Content)
	}
	if m.agent.SessionFile() != filepath.Join(sessions, pickedID+".jsonl") {
		t.Errorf("the run goes on saving to %q", m.agent.SessionFile())
	}
	view := stripCodes(m.render())
	for _, want := range []string{"came back to " + pickedID, "fix the flaky timer test", "done",
		"what this run was doing stays saved"} {
		if !strings.Contains(view, want) {
			t.Errorf("%q missing from the screen that came back:\n%s", want, view)
		}
	}
	if strings.Contains(view, "what this run is doing") {
		t.Errorf("the conversation that was given up is still on the screen:\n%s", view)
	}
	if m.cfg.Session != pickedID || filepath.Base(m.cfg.SessionFile) != pickedID+".jsonl" {
		t.Errorf("the run still belongs to %s: file %s", m.cfg.Session, m.cfg.SessionFile)
	}
	if len(m.history) != 1 || m.history[0] != "fix the flaky timer test" {
		t.Errorf("ctrl+p walks %q, not the asks of the conversation now being read", m.history)
	}
}

// esc gives the session back with nothing switched
func TestEscClosesTheListWithoutContinuingAnything(t *testing.T) {
	m, _ := pickerModel(t)
	openList(t, m)
	m.Update(esc)

	if m.picker != nil {
		t.Fatal("esc left the list on the screen")
	}
	if got := m.agent.Conversation(); len(got) != 1 || m.cfg.Session != ownID {
		t.Errorf("closing the list changed the run: %d messages, session %s", len(got), m.cfg.Session)
	}
	if view := stripCodes(m.render()); strings.Contains(view, "ykode · sessions") {
		t.Errorf("the session is still hidden:\n%s", view)
	}
}

// a conversation written in another project cannot be continued here: the list says where it can be
func TestAnotherProjectsConversationIsNotContinued(t *testing.T) {
	m, _ := pickerModel(t)
	openList(t, m)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	m.Update(enter)

	if m.picker == nil {
		t.Fatal("the list closed on a conversation this run cannot continue")
	}
	if got := m.agent.Conversation(); len(got) != 1 {
		t.Errorf("the run reads %d messages after a refused pick", len(got))
	}
	want := "ykode --continue " + foreignID + " --root /somewhere/else"
	if view := stripCodes(m.render()); !strings.Contains(view, want) {
		t.Errorf("the list does not say how to continue it there, wanting %q:\n%s", want, view)
	}
}

// continuing waits for the turn in flight: it would replace history a request is sending
func TestSessionsWaitsForTheTurnToFinish(t *testing.T) {
	m, _ := pickerModel(t)
	m.running = true
	m.input.SetValue("/sessions")
	m.submit()

	if m.picker != nil {
		t.Error("the list opened over a turn that is running")
	}
	if view := stripCodes(m.render()); !strings.Contains(view, "press esc to stop this one first") {
		t.Errorf("a running turn was not told why there is no list:\n%s", view)
	}
}

// a narrow terminal still gets the list: the box stops at its edges and the detail stays
func TestTheListFitsASmallTerminal(t *testing.T) {
	m, _ := pickerModel(t)
	m.Update(tea.WindowSizeMsg{Width: 46, Height: 12})
	openList(t, m)

	view := stripCodes(m.render())
	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > 46 {
			t.Errorf("a row runs past the terminal (%d columns): %q", lipgloss.Width(line), line)
		}
	}
	for _, want := range []string{"ykode · sessions", "2 msgs", "fix the", "esc closes"} {
		if !strings.Contains(view, want) {
			t.Errorf("a small screen loses %q:\n%s", want, view)
		}
	}

	m.Update(down)
	m.Update(enter)
	if got := m.agent.Conversation(); len(got) != 3 {
		t.Errorf("a pick in a small terminal read %d messages", len(got))
	}
}

// with nothing saved the command says so instead of opening an empty box
func TestSessionsWithNothingSavedSaysSo(t *testing.T) {
	m := newTestModel()
	m.cfg = config.Config{SessionDir: filepath.Join(t.TempDir(), "sessions")}
	m.input.SetValue("/sessions")
	_, cmd := m.submit()
	m.Update(cmd())

	if m.picker != nil {
		t.Error("an empty folder opened an empty list")
	}
	if view := stripCodes(m.render()); !strings.Contains(view, "nothing saved yet") {
		t.Errorf("an empty sessions folder answered:\n%s", view)
	}
}

// the details show where a conversation stopped, and tab reads all of it without continuing it
func TestAConversationIsReadWithoutContinuingIt(t *testing.T) {
	m, sessions := pickerModel(t)
	log := session.New(sessions, pickedID, m.root)
	for i := range 30 {
		if err := log.Append(llm.Message{Role: "user", Content: fmt.Sprintf("ask number %02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	openList(t, m)
	m.Update(down)
	s := m.picker.(*sessionsScreen)
	_, cmd := m.Update(peekMsg{id: pickedID}) // the cursor rested there
	m.Update(cmd())

	view := stripCodes(m.render())
	if !strings.Contains(view, "where it stopped") || !strings.Contains(view, "ask number 29") || strings.Contains(view, "ask number 10") {
		t.Errorf("the details do not show the end of the conversation:\n%s", view)
	}
	m.Update(tab)
	if view = stripCodes(m.render()); !strings.Contains(view, "fix the flaky timer test") || !strings.Contains(view, "ask number 00") {
		t.Errorf("the reader does not open on the start:\n%s", view)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if view = stripCodes(m.render()); !strings.Contains(view, "ask number 29") || !strings.Contains(view, "100%") {
		t.Errorf("end did not reach the end:\n%s", view)
	}
	at := m.view.at
	m.Update(wheel(tea.MouseWheelUp))
	if view = stripCodes(m.render()); strings.Contains(view, "100%") || m.view.at != at {
		t.Errorf("the wheel did not scroll what is being read:\n%s", view)
	}
	m.Update(esc)
	if m.picker == nil || s.expanded || len(m.agent.Conversation()) != 1 {
		t.Error("esc should go back to the list, with nothing continued")
	}
	m.Update(tab)
	m.Update(enter)
	if got := len(m.agent.Conversation()); m.picker != nil || got != 33 {
		t.Errorf("enter while reading left the run on %d messages", got)
	}
}

// a conversation read after the cursor left it is dropped, and one that cannot be read says so
func TestAPreviewBelongsToTheRowUnderTheCursor(t *testing.T) {
	m, sessions := pickerModel(t)
	openList(t, m)
	m.Update(down)
	m.Update(peekedMsg{id: foreignID, messages: []llm.Message{{Role: "user", Content: "from elsewhere"}}})
	if view := stripCodes(m.render()); strings.Contains(view, "from elsewhere") {
		t.Errorf("another row's conversation is under this one:\n%s", view)
	}
	if err := os.Remove(filepath.Join(sessions, pickedID+".jsonl")); err != nil {
		t.Fatal(err)
	}
	_, cmd := m.Update(peekMsg{id: pickedID})
	m.Update(cmd())
	if view := stripCodes(m.render()); !strings.Contains(view, "no such file") {
		t.Errorf("a conversation that cannot be read does not say why:\n%s", view)
	}
}

func TestDayGroupsFollowTheCalendar(t *testing.T) {
	now := time.Date(2026, 3, 10, 1, 0, 0, 0, time.Local)
	for ago, want := range map[time.Duration]string{30 * time.Minute: "today", 2 * time.Hour: "yesterday",
		26 * time.Hour: "this week", 24 * 8 * time.Hour: "earlier"} {
		if got := dayGroup(now, now.Add(-ago)); got != want {
			t.Errorf("%s before one in the morning is %q, want %q", ago, got, want)
		}
	}
}

// BenchmarkAConversationRead is a keypress while a long conversation is being read: only the first draw lays it out
func BenchmarkAConversationRead(b *testing.B) {
	s := &sessionsScreen{chooser: newChooser("sessions", "conversations", "esc closes"), now: time.Now(),
		conversations: []session.Conversation{{ID: "long", First: "a long one"}}}
	s.read = s.whole
	s.load(s.sessionRows())
	var messages []llm.Message
	for range 1000 {
		messages = append(messages, llm.Message{Role: "user", Content: "why?"},
			llm.Message{Role: "assistant", Content: strings.Repeat("Because the **clock** is real. ", 30) + "\n\n```go\nx := 1\n```"})
	}
	s.peeked(peekedMsg{id: "long", messages: messages})
	s.open()
	b.ResetTimer()
	for b.Loop() {
		s.keys(down)
		s.view(140, 40)
	}
}
