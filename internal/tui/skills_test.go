package tui

import (
	"strings"
	"testing"
	"time"
)

func TestASkillInvocationStartsAPrompt(t *testing.T) {
	w := newWiredModel(t, "done")
	w.m.input.SetValue("/skill:missing")
	if _, cmd := w.m.submit(); cmd == nil {
		t.Fatal("a skill invocation was treated as a command instead of starting a prompt")
	}
	deadline := time.Now().Add(5 * time.Second)
	for w.m.running && time.Now().Before(deadline) {
		w.feed()
		time.Sleep(10 * time.Millisecond)
	}
	if w.m.running {
		t.Fatal("the skill prompt did not finish")
	}
	if !strings.Contains(w.m.err, "unknown skill") {
		t.Errorf("the prompt did not reach skill expansion: %q", w.m.err)
	}
	if !strings.Contains(w.m.log.render(80), "/skill:missing") {
		t.Errorf("the raw invocation is not shown in the transcript:\n%s", w.m.log.render(80))
	}
}

func TestASkillInvocationIsSteeredLikeAnyOtherAsk(t *testing.T) {
	m := newTestModel()
	m.running = true
	m.input.SetValue("/skill:release publish report.pdf")
	if _, cmd := m.submit(); cmd != nil {
		t.Fatal("a steered skill should wait for the running turn, not start another")
	}
	waiting := m.agent.Waiting()
	if len(waiting) != 1 || waiting[0] != "/skill:release publish report.pdf" {
		t.Fatalf("waiting asks = %v", waiting)
	}
	if strings.Contains(m.log.render(80), "unknown command") {
		t.Errorf("the skill invocation was handled as a built-in command:\n%s", m.log.render(80))
	}
}

func TestTheSkillsListRemainsACommand(t *testing.T) {
	m := newTestModel()
	m.input.SetValue("/skills")
	if _, cmd := m.submit(); cmd != nil {
		t.Fatal("/skills should answer without starting a model turn")
	}
	if !strings.Contains(m.log.render(80), "skills: none found") {
		t.Errorf("/skills did not list the empty global catalog:\n%s", m.log.render(80))
	}
}
