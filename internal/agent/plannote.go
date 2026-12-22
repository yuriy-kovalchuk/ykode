package agent

import (
	"fmt"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// planReminderRounds is how many rounds of calls may pass without a plan call before the model is reminded
const planReminderRounds = 6

// planReminder is the line a round's last result carries when an open plan has gone unwritten for a while
func (a *Agent) planReminder(calls []llm.ToolCall) string {
	for _, call := range calls {
		if call.Function.Name == "plan" {
			a.sincePlan = 0
			return ""
		}
	}
	steps := a.opts.Plan.Steps()
	if tools.Settled(steps) || len(steps) == 0 {
		a.sincePlan = 0 // no open plan: the count starts when the model writes one
		return ""
	}
	a.sincePlan++
	if a.sincePlan < planReminderRounds {
		return ""
	}
	a.sincePlan = 0 // once per stretch: the reminder repeats only if the plan stays unwritten as long again
	return planNote(steps)
}

// planNoteOpen is how the reminder begins on a result.
const planNoteOpen = "\n\n(plan: step "

// planNote names the step the plan is on, so a model whose plan call scrolled far back still knows it
func planNote(steps []tools.PlanStep) string {
	at, left := -1, 0
	for i, s := range steps {
		if s.Status == tools.PlanDone || s.Status == tools.PlanFailed {
			continue // anything else is still to do, a status never read included
		}
		left++
		if at < 0 || (s.Status == tools.PlanActive && steps[at].Status != tools.PlanActive) {
			at = i
		}
	}
	status := steps[at].Status
	if status != tools.PlanActive {
		status = tools.PlanPending
	}
	return fmt.Sprintf("(plan: step %d of %d, %q, is still %s, with %d not done. If it is finished, call plan "+
		"now with it done and the next one active, together with your next call.)",
		at+1, len(steps), steps[at].Text, status, left)
}

// withNote adds the reminder to the last result of a round, where the model reads it next
func withNote(m llm.Message, note string, last bool) llm.Message {
	if last && note != "" {
		m.Content += "\n\n" + note
	}
	return m
}
