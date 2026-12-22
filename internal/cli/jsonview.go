package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

// JSONUsage is the token and turn accounting for one scripted task.
type JSONUsage struct {
	Turns        int    `json:"turns"`
	PromptTokens int    `json:"prompt_tokens"`
	CachedTokens int    `json:"cached_tokens"`
	OutputTokens int    `json:"output_tokens"`
	FinishReason string `json:"finish_reason,omitempty"`
}

// JSONResult is the single object written after a scripted task.
type JSONResult struct {
	Answer    string    `json:"answer"`
	SessionID string    `json:"session_id"`
	Model     string    `json:"model"`
	Root      string    `json:"root"`
	Usage     JSONUsage `json:"usage"`
}

// JSONView collects agent events without writing anything until the task is done.
type JSONView struct {
	mu        sync.Mutex
	out       io.Writer
	log       io.Writer
	answer    strings.Builder
	usage     JSONUsage
	turnEnded bool
	failed    error
}

// NewJSONView collects a result for out and sends diagnostics to log.
func NewJSONView(out, log io.Writer) *JSONView {
	if log == nil {
		log = io.Discard
	}
	return &JSONView{out: out, log: log}
}

// Emit accumulates the answer and usage, keeping diagnostics on the log stream.
func (v *JSONView) Emit(ev agent.Event) {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch ev.Kind {
	case agent.Answer:
		if v.turnEnded && v.answer.Len() > 0 {
			v.answer.WriteByte('\n')
		}
		v.answer.WriteString(ev.Text)
		v.turnEnded = false
	case agent.TurnEnd:
		v.turnEnded = true
		v.usage.Turns++
		v.usage.PromptTokens += ev.Stats.PromptTokens
		v.usage.CachedTokens += ev.Stats.CachedTokens
		v.usage.OutputTokens += ev.Stats.OutputTokens
		v.usage.FinishReason = ev.Stats.FinishReason // the last turn's own, empty when the server gave none
	case agent.Cleared:
		v.answer.Reset()
		v.usage = JSONUsage{}
		v.turnEnded = false
	case agent.Notice:
		v.say("ykode: %s\n", ev.Text)
	case agent.ToolFail:
		v.say("ykode: %s: %s\n", ev.Tool, ev.Text)
	}
}

func (v *JSONView) say(format string, args ...any) {
	if _, err := fmt.Fprintf(v.log, format, args...); err != nil && v.failed == nil {
		v.failed = err
	}
}

// WriteResult writes exactly one JSON object with the collected answer and usage.
func (v *JSONView) WriteResult(result JSONResult) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.failed != nil {
		return fmt.Errorf("write diagnostic: %w", v.failed)
	}
	result.Answer = v.answer.String()
	result.Usage = v.usage
	if err := json.NewEncoder(v.out).Encode(result); err != nil {
		return fmt.Errorf("write JSON result: %w", err)
	}
	return nil
}
