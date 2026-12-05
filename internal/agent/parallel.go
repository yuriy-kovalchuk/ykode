package agent

import (
	"context"
	"fmt"
	"sync"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// runToolCalls appends one role:"tool" message per call: the API wants an answer for every tool_call.
func (a *Agent) runToolCalls(ctx context.Context, calls []llm.ToolCall) {
	ids := a.nextCallIDs(len(calls)) // numbered in call order whether the work overlaps or not
	note := a.planReminder(calls)    // decided before the calls run: a plan call among them clears it
	if a.allReadOnly(calls) && len(calls) > 1 {
		a.runAtOnce(ctx, calls, ids, note)
		return
	}
	for i, call := range calls {
		a.add(withNote(a.toolMessage(call, a.runTool(ctx, call, ids[i]), ids[i]), note, i == len(calls)-1))
	}
}

// runAtOnce runs a batch of read-only calls together and keeps their replies in call order.
func (a *Agent) runAtOnce(ctx context.Context, calls []llm.ToolCall, ids []string, note string) {
	results := make([]tools.Result, len(calls))
	var wg sync.WaitGroup
	for i, call := range calls {
		wg.Add(1)
		go func(i int, call llm.ToolCall) {
			defer wg.Done()
			results[i] = a.runTool(ctx, call, ids[i])
		}(i, call)
	}
	wg.Wait()
	for i, call := range calls {
		a.add(withNote(a.toolMessage(call, results[i], ids[i]), note, i == len(calls)-1))
	}
}

// toolMessage is the reply a call is owed: its text, and the picture the call read, if it read one.
func (a *Agent) toolMessage(call llm.ToolCall, res tools.Result, id string) llm.Message {
	return llm.Message{Role: "tool", Content: res.Text, ToolCallID: call.ID, Name: call.Function.Name,
		CallID: id, Attachments: res.Attachments}
}

// allReadOnly says every call in the batch is a tool that changes nothing.
func (a *Agent) allReadOnly(calls []llm.ToolCall) bool {
	for _, call := range calls {
		if !a.runsTogether(call.Function.Name) {
			return false
		}
	}
	return true
}

// nextCallIDs takes the next n result ids, the same r1, r2... the summaries and the saved conversation use.
func (a *Agent) nextCallIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		a.callSeq++
		ids[i] = fmt.Sprintf("r%d", a.callSeq)
	}
	return ids
}
