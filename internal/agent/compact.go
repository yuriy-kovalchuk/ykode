package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

const (
	compactKeep = 2               // the newest tool calls always stay in full, one where that is all there is
	foldGap     = compactKeep + 4 // new calls between folds: each fold costs a request and the whole prompt cache
	// the summary is the only memory of the folded turns, so it is told what it is for and what shape
	compactPrompt = `The conversation above is about to leave your context window. Write the memory you will carry on from: the summary below is all that is kept of it, plus the newest messages.

Write these sections in this order, in markdown. Write "none" under a section that has nothing.

## Goal
What the user is trying to get done, in their terms. Quote their wording where it is specific.

## Constraints and preferences
Rules, style, limits and things to avoid that the user or the project stated.

## Progress
### Done
What is finished and, where it matters, how it was checked.
### In progress
What was being worked on when the window filled.
### Blocked
What failed and why, with the error text that says so.

## Key decisions
One line each: what was chosen, and why.

## Critical context
Exact names the next step needs: paths, functions, types, commands that worked or failed, values, test names. Copy them verbatim.

## Next steps
Ordered and concrete: the first one is what the agent does next.

Rules:
- State only what the conversation shows. Do not guess, and do not invent paths or results.
- The thinking that went into a decision is not sent back to the model, and it goes away with the
  turns it came from: write down the conclusion that thinking reached whenever the conclusion is not
  visible in what was read, changed or run, under Key decisions.
- Facts, not narrative. Leave out greetings, apologies and anything the agent can re-read from a file.
- Do not list files: they are attached separately.
- The newest messages are kept word for word right after your summary. Describe the state at the end of what you are given, say "as of this point" under In progress and Next steps, and never claim that something still has to be done when you cannot tell.
- If the conversation above begins with an earlier summary, update it instead of starting over: keep what is still true, move finished work to Done, drop what no longer matters, add what changed since.

Write the summary now, starting with "## Goal". Do not call a tool.`
	compactMinTokens = 1500  // the least room a fold keeps for the summary, the old cap that cut long ones short
	compactMaxRoom   = 12000 // the most a fold holds back for it: the window's 1/32 at 384K
	maxListedFiles   = 60    // files one list names; the newest win
)

// FoldMark starts the recap a fold leaves behind, so a screen can tell it from what the user typed
const FoldMark = "[ykode compacted the earlier turns into this summary]"

// Compact folds for the run's own need: it keeps the newest calls and reaches back to the room a fold should leave
func (a *Agent) Compact(ctx context.Context) int { return a.fold(ctx, false, "") }

// CompactAll folds all but the newest call, whatever its size; focus is what the person said to keep
func (a *Agent) CompactAll(ctx context.Context, focus string) int { return a.fold(ctx, true, focus) }

// fold replaces older turns with a summary the model writes; everything folds all of it but the newest call
func (a *Agent) fold(ctx context.Context, everything bool, focus string) int {
	// a fold rewrites the conversation, so it owns the run unless a turn already owns it
	if owns := a.turnRunning.CompareAndSwap(false, true); owns {
		defer a.turnRunning.Store(false)
	}
	a.sanitizeHistory()
	before := a.estimateTokens()
	start, asks := a.compactCut(everything)
	if start < 2 {
		a.compactedAt = callBlocks(a.history) // the next try waits for new work, not for the next turn
		a.tell("too little older work to fold")
		return 0
	}
	summary, err := a.summarise(ctx, start, focus)
	if err != nil {
		a.compactedAt = callBlocks(a.history)
		a.tell("the older turns could not be summarised, so they stay as they are: " + err.Error())
		return 0
	}
	dropped := a.dropping(start, asks)
	if len(summary) >= historyBytes(dropped) {
		// the recap would be as big as what it replaces: folding would cost a request and save nothing
		a.compactedAt = callBlocks(a.history)
		a.tell("the older turns are already smaller than a summary of them: nothing was folded")
		return 0
	}
	a.noteFiles(dropped)
	kept := []llm.Message{{Role: "user", Content: FoldMark + "\n" + summary + a.fileBlocks() + a.planBlock() + a.earlierBlock()}}
	for _, at := range asks {
		// the job in hand is kept word for word: a summary is for what happened, not for the ask's wording
		kept = append(kept, a.history[at])
	}
	a.history = append(a.history[:1:1], append(kept, a.history[start:]...)...)
	a.recountBytes()
	a.compactedAt = callBlocks(a.history)
	a.meter.shrinkAnchor(historyBytes(dropped)) // the count the server gave still stands for what is left
	a.work.made(roomFolded(len(dropped)))
	a.emit(Event{Kind: Summary, Text: summary})
	a.reportSave(a.opts.Session.Folded(session.Fold{Kept: a.history[1:], Summary: summary,
		ReadFiles: a.readOnlyFiles(), ModifiedFiles: a.modifiedFiles, Dropped: len(dropped), TokensBefore: before}))
	a.publishUsage()
	return before - a.estimateTokens()
}

// callBlocks counts the tool-call blocks in a conversation: the unit a fold folds.
func callBlocks(messages []llm.Message) int {
	blocks := 0
	for _, m := range messages {
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			blocks++
		}
	}
	return blocks
}

// foldOverdue says enough calls have piled up since the last fold to be worth another one
func (a *Agent) foldOverdue() bool {
	return a.compactedAt < 0 || callBlocks(a.history)-a.compactedAt >= foldGap
}

// dropping is what the summary replaces: all but the kept calls and the asks kept verbatim
func (a *Agent) dropping(start int, asks []int) []llm.Message {
	var gone []llm.Message
	for i := 1; i < start; i++ {
		if !slices.Contains(asks, i) {
			gone = append(gone, a.history[i])
		}
	}
	return gone
}

// canCompact says there is a call to fold and one to keep: with one call, keep everything
func (a *Agent) canCompact() bool {
	return callBlocks(a.history) >= 2
}

// compactCut picks where the kept part starts, never between a call and its replies
func (a *Agent) compactCut(everything bool) (start int, asks []int) {
	var blocks []int
	for i, m := range a.history {
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			blocks = append(blocks, i)
		}
	}
	if len(blocks) == 0 || (len(blocks) < 2 && !everything) {
		return 0, nil
	}
	// a small window holds few big calls, so it keeps the newest one: a fold that frees something wins
	keep := 1
	if !everything && len(blocks) > compactKeep {
		keep = compactKeep
	}
	start = blocks[len(blocks)-keep]
	// the room asked for is a rule for the run's own fold: a person's fold takes everything older
	if budget := a.opts.KeepRecentTokens; !everything && budget > 0 {
		rate := max(a.meter.bytesPerTok, minBytesPerTok)
		kept := int(float64(historyBytes(a.history[start:])) / rate)
		reached := kept >= budget
		for i := start - 1; i >= 2 && !reached; i-- {
			kept += int(float64(historyBytes(a.history[i:i+1]))/rate) + 4
			if reached = kept >= budget; reached {
				for i > 2 && a.history[i].Role == "tool" {
					i-- // a result stays with the call that asked for it
				}
				start = i
			}
		}
		if !reached || start < 2 {
			return 0, nil // everything older than the newest calls is less than the room asked for: nothing to fold
		}
	}
	return start, a.liveAsks(start)
}

// liveAsks is where the newest copy of each ask being answered sits before a position, oldest first
func (a *Agent) liveAsks(before int) []int {
	var at []int
	seen := map[string]bool{}
	for i := before - 1; i > 0; i-- {
		if m := a.history[i]; a.isLiveAsk(m) && !seen[m.Content] { // ykode's own notes are user messages too
			seen[m.Content] = true
			at = append([]int{i}, at...)
		}
	}
	return at
}

// isLiveAsk says a message is what this run is answering: the ask, or one typed into it since
func (a *Agent) isLiveAsk(m llm.Message) bool {
	return m.Role == "user" && (m.Content == a.task || slices.Contains(a.steered, m.Content))
}

// summarise sends history[:start] exactly as before, plus one instruction, so the cache covers it
func (a *Agent) summarise(ctx context.Context, start int, focus string) (string, error) {
	prefix := a.history[:start]
	room := 0 // no window known: no cap, like a turn's reply
	if a.opts.CtxSize > 0 {
		rate := max(a.meter.bytesPerTok, minBytesPerTok)
		sent := a.sendingBytes() - historyBytes(a.history[start:]) + len(compactPrompt) + len(focus)
		if room = a.usable() - int(float64(sent)/rate); room < a.compactRoom() {
			return "", fmt.Errorf("they are larger than the window")
		}
	}
	messages := append(append([]llm.Message{}, prefix...),
		llm.Message{Role: "user", Content: focusOn(compactPrompt, focus)})
	var why error
	// a template takes the switch or the effort word, never both: the turns' word first for the cache, then off
	for ask, choice := range []string{"auto", "none"} {
		effort, kwargs := a.effort(a.ThinkingLevel()), map[string]any(nil)
		if ask > 0 || effort == "" {
			effort, kwargs = "", map[string]any{"enable_thinking": false}
		}
		req := llm.ChatRequest{
			Model: a.model, Messages: messages, Tools: a.specs(), ToolChoice: choice,
			Modalities: a.inputModes(), // without the pictures the cached prefix ends at the first one
			MaxTokens:  room, Sampling: a.opts.NoThink,
			ReasoningEffort:    effort,
			ChatTemplateKwargs: kwargs,
		}
		if effort != "" {
			req.CapThinking(a.foldThinking(room))
		}
		turn, err := a.client.ChatStream(ctx, req, nil)
		if err != nil {
			return "", err
		}
		if turn.FinishReason == finishLength || turn.Unfinished {
			// a summary cut short loses its last sections, Next steps among them, and still reads as a summary
			why = fmt.Errorf("the summary was cut off before it ended")
			continue
		}
		summary := strings.TrimSpace(turn.Message.Content)
		if len(turn.Message.ToolCalls) > 0 {
			why = fmt.Errorf("the model called a tool instead of writing the summary")
			continue
		}
		if why = checkSummary(summary); why == nil {
			a.tell(fmt.Sprintf("summary written: the server had %d of the %d prompt tokens cached",
				turn.Timings.CacheN, turn.Timings.PromptTokens()))
			return summary, nil
		}
	}
	return "", why
}

// compactRoom is the least room a fold keeps for its summary; the request itself gets all the room left
func (a *Agent) compactRoom() int {
	return min(max(a.opts.CtxSize/32, compactMinTokens), compactMaxRoom, max(a.opts.CtxSize/8, minResponseTok))
}

// foldThinking caps the summary's thinking so the room kept for its text stays free; 0 sends no cap
func (a *Agent) foldThinking(room int) int {
	if room <= 0 {
		return a.opts.ThinkingBudget
	}
	spare := max(room-a.compactRoom(), 1) // never 0: an omitted cap is no cap at all
	if a.opts.ThinkingBudget > 0 {
		return min(a.opts.ThinkingBudget, spare)
	}
	return spare
}

// focusOn puts what the person asked to keep under the sections, narrowing the summary, not rewriting it
func focusOn(prompt, focus string) string {
	if strings.TrimSpace(focus) == "" {
		return prompt
	}
	return prompt + "\n\nWhat the person running this asked the summary to keep, above the rest: " + strings.TrimSpace(focus)
}

// checkSummary refuses a reply that is not a summary, which would replace real context with noise
func checkSummary(summary string) error {
	switch {
	case summary == "":
		return fmt.Errorf("the model answered with nothing to keep")
	case hasTextCall(summary):
		return fmt.Errorf("the model wrote a tool call instead of a summary")
	case !strings.Contains(strings.ToLower(summary), "goal"):
		return fmt.Errorf("the model's reply is not in the summary's sections")
	}
	return nil
}
