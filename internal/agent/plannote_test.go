package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

func openPlan() *tools.Plan {
	p := tools.NewPlan()
	p.Restore([]tools.PlanStep{{Text: "read", Status: tools.PlanDone}, {Text: "build", Status: tools.PlanActive},
		{Text: "test", Status: tools.PlanPending}})
	return p
}

func callsOf(names ...string) []llm.ToolCall {
	var calls []llm.ToolCall
	for _, name := range names {
		calls = append(calls, llm.ToolCall{Function: llm.FunctionCall{Name: name}})
	}
	return calls
}

// an open plan the model stops writing is named back to it after a stretch of rounds, and not before
func TestAnOpenPlanLeftUnwrittenIsRemindedOfOncePerStretch(t *testing.T) {
	a := &Agent{opts: Options{Plan: openPlan()}}
	var notes []int
	for round := 1; round <= 2*planReminderRounds; round++ {
		if note := a.planReminder(callsOf("read_file")); note != "" {
			notes = append(notes, round)
			if !strings.Contains(note, `step 2 of 3, "build", is still active, with 2 not done`) {
				t.Errorf("the reminder does not name the step the plan is on: %s", note)
			}
		}
	}
	if len(notes) != 2 || notes[0] != planReminderRounds || notes[1] != 2*planReminderRounds {
		t.Errorf("reminded on rounds %v, want %d and %d", notes, planReminderRounds, 2*planReminderRounds)
	}
}

// writing the plan starts the count again, and a plan with nothing left open is never reminded of
func TestAPlanCallOrASettledPlanSilencesTheReminder(t *testing.T) {
	a := &Agent{opts: Options{Plan: openPlan()}}
	for range planReminderRounds - 1 {
		a.planReminder(callsOf("read_file"))
	}
	if note := a.planReminder(callsOf("read_file", "plan")); note != "" {
		t.Errorf("a round that wrote the plan was reminded: %s", note)
	}
	if note := a.planReminder(callsOf("read_file")); note != "" {
		t.Errorf("the count did not start again after the plan was written: %s", note)
	}

	settled := tools.NewPlan()
	settled.Restore([]tools.PlanStep{{Text: "read", Status: tools.PlanDone}})
	b := &Agent{opts: Options{Plan: settled}}
	for range 3 * planReminderRounds {
		if note := b.planReminder(callsOf("read_file")); note != "" {
			t.Fatalf("a finished plan was reminded of: %s", note)
		}
	}
	if note := (&Agent{}).planReminder(callsOf("read_file")); note != "" {
		t.Errorf("a run without a plan was reminded of one: %s", note)
	}
}

// with no step active, the reminder names the first one still to do
func TestTheReminderNamesTheFirstPendingStepWhenNoneIsActive(t *testing.T) {
	note := planNote([]tools.PlanStep{{Text: "read", Status: tools.PlanDone}, {Text: "build"}, {Text: "test"}})
	if !strings.Contains(note, `step 2 of 3, "build", is still pending`) {
		t.Errorf("the reminder names the wrong step: %s", note)
	}
}

// the reminder rides on the newest result, so the model reads it in the next request and the log keeps it
func TestTheReminderReachesTheModelOnTheLastResultOfTheRound(t *testing.T) {
	var scripts []string
	for range planReminderRounds {
		scripts = append(scripts, sse("", "", "read_file", []string{`{"path":"seeded.txt"}`}, "tool_calls"))
	}
	stub := &stubServer{scripts: append(scripts, sse("", "done", "", nil, "stop"))}
	plan := tools.NewPlan()
	a, done := newAgent(t, stub, Options{MaxTurns: 20, MaxTokens: 512, CtxSize: 32000, Plan: plan}, &captureSink{})
	defer done()
	plan.Restore(openPlan().Steps()) // after New, which starts the conversation over with no plan

	if err := a.Ask(context.Background(), "build it"); err != nil {
		t.Fatal(err)
	}
	for i, req := range stub.requests {
		raw, _ := json.Marshal(req["messages"])
		if reminded := strings.Contains(string(raw), "(plan: step 2 of 3"); reminded != (i == planReminderRounds) {
			t.Errorf("request %d carries the reminder: %v", i+1, reminded)
		}
	}
}
