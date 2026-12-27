// Package app is ykode from settings to session; it also builds what the eval runs, so the two cannot drift.
package app

import (
	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// Options builds the tool and agent options for one run; the caller adds instructions and session.
func Options(cfg config.Config, model string, ctxSize int) (tools.Options, agent.Options) {
	resultBytes := tools.ResultBytesFor(ctxSize)
	thinking, noThink := cfg.SamplingFor(model)
	plan := tools.NewPlan() // one list: the tool writes it while the screen reads it
	jobs := tools.NewJobManager(cfg.Root, cfg.CommandLogDir)
	jobs.PassEnv = cfg.PassEnv
	return tools.Options{
		ReadLines:      cfg.ReadLines,
		ExecTimeout:    cfg.ExecTimeout,
		CommandLogDir:  cfg.CommandLogDir,
		PassEnv:        cfg.PassEnv,
		MaxResultBytes: resultBytes,
		Plan:           plan,
	}, agent.Options{
		MaxTurns:     cfg.MaxTurns,
		MaxTokens:    cfg.MaxTokens,
		SafetyMargin: cfg.SafetyMargin,
		CtxSize:      ctxSize,
		// a --ctx typed on the command line is about this server, not the next model, so a model switch keeps it
		CtxPinned:        cfg.CtxSize > 0,
		KeepRecentTokens: agent.KeepRecentTokens(ctxSize),
		ThinkingLevel:    cfg.ThinkingLevel,
		ThinkingBudget:   cfg.ThinkingBudget,
		Thinking:         thinking,
		NoThink:          noThink,
		MaxResult:        resultBytes,
		Disabled:         cfg.DisabledTools,
		Root:             cfg.Root,
		Plan:             plan,
		Jobs:             jobs,
		Cards:            cfg.Cards(),
	}
}
