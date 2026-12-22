package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/cli"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/tui"
)

// FrontEnd is what the run reports to: the screen, a plain stream, or one JSON result.
type FrontEnd struct {
	View agent.Sink
	hub  *tui.Hub
	// plain is the stream front end, kept so the run can ask whether its writes reached anything
	plain *cli.View
	json  *cli.JSONView
}

func NewFrontEnd(cfg config.Config) FrontEnd {
	if cfg.JSON {
		view := cli.NewJSONView(os.Stdout, os.Stderr)
		return FrontEnd{View: view, json: view}
	}
	if cfg.TUI {
		hub := tui.NewHub() // the screen answers confirmations itself
		return FrontEnd{View: hub, hub: hub}
	}
	view := cli.NewView(os.Stdout, os.Stderr)
	return FrontEnd{View: view, plain: view}
}

// run hands the agent to the session the flags asked for.
func (f FrontEnd) Run(a *agent.Agent, cfg config.Config, ctxSize int) error {
	if cfg.Prompt != "" {
		if f.json != nil {
			return answerOnceJSON(a, cfg, f.json)
		}
		return answerOnce(a, cfg, f.plain)
	}
	if cfg.JSON {
		return fmt.Errorf("--json requires a task")
	}
	return tui.Run(context.Background(), a, f.hub, cfg)
}

// answerOnce runs one task for scripts: answer to stdout, log to stderr, a write that did not land fails it
func answerOnce(a *agent.Agent, cfg config.Config, view *cli.View) error {
	if err := askOnce(a, cfg); err != nil {
		return err
	}
	if view != nil {
		// the answer was produced but not delivered: say so on the stream that may work, and fail the run
		if werr := view.Err(); werr != nil {
			return fmt.Errorf("the answer could not be written: %w", werr)
		}
	}
	return nil
}

func answerOnceJSON(a *agent.Agent, cfg config.Config, view *cli.JSONView) error {
	if err := askOnce(a, cfg); err != nil {
		return err
	}
	return view.WriteResult(cli.JSONResult{SessionID: cfg.Session, Model: a.Model(), Root: a.Root()})
}

func askOnce(a *agent.Agent, cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := a.Ask(ctx, cfg.Prompt); err != nil {
		return err
	}
	return a.Unanswered() // a script reads the exit code: no answer is not a success
}
