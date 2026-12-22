package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// an ask typed into a running turn goes to that run and stays on screen until it is taken
func TestAnAskTypedIntoARunningTurnWaitsAboveThePrompt(t *testing.T) {
	m := newTestModel()
	m.width, m.height = 80, 24
	m.running = true
	m.input.SetValue("also check the tests")

	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("an ask handed to the run should not start another")
	}
	if got := m.agent.Waiting(); len(got) != 1 || got[0] != "also check the tests" {
		t.Fatalf("the run was not handed the ask: %v", got)
	}
	out := stripCodes(m.render())
	if !strings.Contains(out, "also check the tests") || !strings.Contains(out, "waits for the next round-trip") {
		t.Errorf("the waiting ask is not kept above the prompt:\n%s", out)
	}
}

// an ask the run took is drawn where the model reads it, not only as a waiting row
func TestAnAskTheRunTookIsDrawnWhereTheModelReadsIt(t *testing.T) {
	m := newTestModel()
	m.width, m.height = 80, 24
	m.running = true
	m.agent.Steer("and the tests too")

	m.handle(agent.Event{Kind: agent.Steered, Text: "and the tests too", Turn: 2})
	block := m.log.render(80)
	if !strings.Contains(block, "and the tests too") {
		t.Errorf("the ask is not in the session:\n%s", block)
	}
}

// an ask still waiting when the run ended starts a turn of its own
func TestAnAskLeftOverWhenTheRunEndedStartsItsOwnTurn(t *testing.T) {
	w := newWiredModel(t, "ran them")
	w.m.width, w.m.height = 80, 24
	w.m.running = true
	w.m.agent.Steer("then run the tests")

	if _, cmd := w.m.Update(runDoneMsg{}); cmd == nil {
		t.Fatal("a waiting ask should start once the run is over")
	}
	if !w.m.running {
		t.Error("the ask did not start a run")
	}
	if !strings.Contains(w.m.log.render(80), "then run the tests") {
		t.Error("the ask is not on the screen as a prompt of its own")
	}
	if got := w.m.agent.Waiting(); len(got) != 0 {
		t.Errorf("the ask is still waiting after it started: %v", got)
	}
}

func TestASlashCommandAnswersWithoutTheModel(t *testing.T) {
	m := newTestModel()
	m.width, m.height = 80, 24
	m.input.SetValue("/usage")
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("/usage should not quit")
	}
	if m.picker == nil || !strings.Contains(stripCodes(m.render()), "this session") {
		t.Errorf("/usage answered nothing:\n%s", stripCodes(m.render()))
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}) // the report gives the session its screen back
	m.input.SetValue("/exit")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("/exit did not stop the program")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("/exit sent no quit message")
	}
}

func TestACommandThatChangesTheConversationWaitsForTheTurn(t *testing.T) {
	m := newTestModel()
	m.running = true
	m.input.SetValue("/reset")
	m.submit()
	out := m.log.render(80)
	if strings.Contains(out, "history cleared") {
		t.Error("/reset cut the conversation out from under the turn")
	}
	if !strings.Contains(out, "waits for the turn") {
		t.Errorf("the screen never said why it refused:\n%s", out)
	}
}

func TestAReadOnlyCommandAnswersDuringATurn(t *testing.T) {
	m := newTestModel()
	m.running = true
	m.input.SetValue("/usage")
	m.submit()
	if m.picker == nil {
		t.Errorf("/usage was held up by the turn:\n%s", m.log.render(80))
	}
}

func TestJobsCommandAnswersDuringATurnWithoutStartingAModelTurn(t *testing.T) {
	m := newTestModel()
	m.width, m.height = 80, 24
	jobs := tools.NewJobManager(t.TempDir(), t.TempDir())
	t.Cleanup(func() {
		if err := jobs.Close(); err != nil {
			t.Errorf("close jobs: %v", err)
		}
	})
	m.agent = agent.New(nil, nil, "test-model", agent.Options{Jobs: jobs}, nil)
	m.running = true
	m.input.SetValue("/jobs")
	m.submit()
	if m.err != "" {
		t.Fatalf("/jobs failed: %s", m.err)
	}
	if out := m.log.render(80); !strings.Contains(out, "no background jobs") {
		t.Errorf("/jobs did not answer during a turn:\n%s", out)
	}
}

func TestLeavingCancelsTheTurnInsteadOfRacingIt(t *testing.T) {
	m := newTestModel()
	m.running = true
	var cancelled bool
	m.cancel = func() { cancelled = true }
	m.input.SetValue("/exit")
	if _, cmd := m.submit(); cmd == nil {
		t.Fatal("/exit did not stop the program")
	}
	if !cancelled {
		t.Error("leaving left the turn running")
	}
}

func TestCompactingDoesNotStopTheScreen(t *testing.T) {
	w := newWiredModel(t, "goal: fix the timeout\nfiles: src/a.go\nnext: run the tests")
	w.m.input.SetValue("/compact")
	if _, cmd := w.m.submit(); quits(cmd) {
		t.Fatal("compacting should not end the session")
	}
	if !w.m.running {
		t.Error("the screen thinks nothing is happening while the summary is being written")
	}
	if !strings.Contains(w.m.log.render(80), "compacting") {
		t.Error("the screen does not say what it is doing")
	}

	deadline := time.Now().Add(10 * time.Second)
	for w.m.running && time.Now().Before(deadline) {
		w.feed()
		time.Sleep(50 * time.Millisecond)
	}
	if w.m.running {
		t.Fatal("the summary never reported back")
	}
	// nothing here is old enough to fold, so the answer says nothing was folded, not "0 tokens"
	if !strings.Contains(w.m.log.render(80), "nothing was folded") {
		t.Errorf("compaction reported a saving it did not make:\n%s", w.m.log.render(80))
	}
}

// a turn's end reports both speeds, and a run is timed from the moment it starts
func TestTheScreenTimesARunAndReportsItsSpeeds(t *testing.T) {
	m := newTestModel()
	m.handle(agent.Event{Kind: agent.TurnEnd, Stats: agent.Stats{PrefillTokSec: 480, DecodeTokSec: 31}})
	if s := m.status(); s.prefill != 480 || s.decode != 31 {
		t.Errorf("status = %+v, want both speeds from the turn", s)
	}
	m.begin()
	m.started = m.started.Add(-90 * time.Second)
	if s := m.status(); !s.running || s.elapsed < 90*time.Second {
		t.Errorf("a running prompt is not timed: %+v", s)
	}
	m.Update(runDoneMsg{})
	if s := m.status(); s.running || s.took < 90*time.Second {
		t.Errorf("a finished prompt does not say how long it took: %+v", s)
	}
}

// the speeds update while the reply streams, and a token that reports none yet keeps the last speed
func TestTheSpeedsUpdateWhileTheReplyStreams(t *testing.T) {
	m := newTestModel()
	m.handle(agent.Event{Kind: agent.Progress, Stats: agent.Stats{PrefillTokSec: 430, DecodeTokSec: 0}})
	m.handle(agent.Event{Kind: agent.Progress, Stats: agent.Stats{DecodeTokSec: 41}})
	m.handle(agent.Event{Kind: agent.Progress, Stats: agent.Stats{DecodeTokSec: 0}})
	if s := m.status(); s.prefill != 430 || s.decode != 41 {
		t.Errorf("status = prefill %.0f decode %.0f, want 430 and 41", s.prefill, s.decode)
	}
}

// what failed last turn is not a notice the screen keeps reading: the next prompt clears the row
func TestANewRunClearsTheErrorRow(t *testing.T) {
	m := newTestModel()
	m.err = "the server hung up mid-turn"
	if !strings.Contains(m.bottomArea(), "the server hung up") {
		t.Fatal("a failed run left no row to clear")
	}
	m.begin()
	if strings.Contains(m.bottomArea(), "the server hung up") {
		t.Error("the old failure is still on screen while a new turn runs")
	}
}

// a call being written draws once per frame, not per token: a big file is thousands of fragments
func TestACallBeingWrittenWaitsForTheFrameToBeDrawn(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m.running = true
	m.handle(agent.Event{Kind: agent.ToolDraft, Call: 0, Tool: "write_file", Text: `{"path":"a.go","content":"the first line`})
	if strings.Contains(stripCodes(m.view.view()), "the first line") {
		t.Error("the call being written was drawn at the token's own rate")
	}
	m.Update(frameMsg{})
	if !strings.Contains(stripCodes(m.view.view()), "the first line") {
		t.Error("the next frame never drew the call being written")
	}
}

// what the server reports stays on the screen while a call is still being written
func TestTheSpeedsStayLiveWhileACallIsBeingWritten(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	m.running = true
	m.handle(agent.Event{Kind: agent.ToolDraft, Call: 0, Tool: "write_file", Text: `{"path":"a.go","content":"x`})
	m.handle(agent.Event{Kind: agent.Progress, Stats: agent.Stats{PrefillTokSec: 512.4, DecodeTokSec: 71.3}})
	line := stripCodes(m.render())
	if !strings.Contains(line, "↑ 512 tok/s") || !strings.Contains(line, "↓ 71 tok/s") {
		t.Errorf("a queued transcript draw hid the speeds: %s", line)
	}
}

// one token of a long write: a fragment joins the record, the screen follows on the frame
func BenchmarkWriteAFileToken(b *testing.B) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.running = true
	m.handle(agent.Event{Kind: agent.ToolDraft, Call: 0, Tool: "write_file", Text: `{"path":"src/big.go","content":"`})
	for i := 0; i < b.N; i++ {
		m.handle(agent.Event{Kind: agent.ToolDraft, Call: 0, Tool: "write_file", Text: "a line of source, byte after byte\\n"})
		if i%10 == 0 {
			m.Update(frameMsg{})
		}
	}
}

// a cleared conversation keeps the server's numbers: the report describes what is there now
func TestStartingOverForgetsWhatTheServerWasDoing(t *testing.T) {
	m := newTestModel()
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	m.running = true
	m.handle(agent.Event{Kind: agent.Progress, Stats: agent.Stats{PrefillTokSec: 512.4, DecodeTokSec: 71.3}})
	m.running = false
	m.took = 51 * time.Second

	m.handle(agent.Event{Kind: agent.Cleared})
	line := stripCodes(m.render())
	if strings.Contains(line, "tok/s") || strings.Contains(line, "done in") {
		t.Errorf("the report still speaks of a conversation that is gone: %s", line)
	}
}

// an ask typed while /compact wrote its summary starts once the summary is in, not with the next ask
func TestAnAskTypedDuringACompactStartsWhenItEnds(t *testing.T) {
	w := newWiredModel(t, "ran them")
	w.m.width, w.m.height = 80, 24
	w.m.begin()
	w.m.compacting = true
	w.m.input.SetValue("then run the tests")
	w.m.submit()
	w.m.submit() // enter again: a fold has no reply to stop, so the ask keeps waiting and the screen says why
	if !strings.Contains(w.m.log.render(80), "the summary is being written") {
		t.Errorf("enter during a fold did not say why the ask waits:\n%s", w.m.log.render(80))
	}

	if _, cmd := w.m.Update(compactDoneMsg{}); cmd == nil || !w.m.running || w.m.compacting {
		t.Fatal("the ask typed during the fold did not start when the fold ended")
	}
	if got := w.m.agent.Waiting(); len(got) != 0 {
		t.Errorf("the ask is still waiting after the fold ended: %v", got)
	}
}
