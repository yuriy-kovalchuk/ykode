package tui

import (
	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

// Messages the screen receives from the run it started.
type eventMsg struct{ ev agent.Event }

// askMsg is the model's own question, waiting for an answer in words.
type askMsg struct {
	ev    agent.Event
	reply chan string // empty says the person has no answer
}

type runDoneMsg struct{ err error }

// quitLapsedMsg takes back a ctrl+c that was not pressed again in time.
type quitLapsedMsg struct{ gen int }

type compactDoneMsg struct{ freed int } // the summary the model wrote for /compact

// branchTickMsg is the screen asking again whether the project changed branch.
type branchTickMsg struct{}

// question is the model's own question waiting for an answer in words; the run is blocked until it gets one.
type question struct {
	text    string // the question in words, for a front end that cannot draw it
	options []string
	words   chan string // where the answer goes
}
