package agent

import "github.com/yuriy-kovalchuk/ykode/internal/llm"

// Steer offers an ask to the running turn: it joins at the next round-trip, interrupting nothing
func (a *Agent) Steer(text string) {
	a.waitingMu.Lock()
	defer a.waitingMu.Unlock()
	a.waiting = append(a.waiting, text)
}

// Waiting is what was typed but has not reached the model yet, for a front end to keep on screen
func (a *Agent) Waiting() []string {
	a.waitingMu.Lock()
	defer a.waitingMu.Unlock()
	return append([]string(nil), a.waiting...)
}

// NextWaiting takes the oldest ask still waiting, for a front end that starts it as a prompt.
func (a *Agent) NextWaiting() (string, bool) {
	a.waitingMu.Lock()
	defer a.waitingMu.Unlock()
	if len(a.waiting) == 0 {
		return "", false
	}
	ask := a.waiting[0]
	a.waiting = a.waiting[1:]
	return ask, true
}

// takeWaiting is the loop's seam: everything typed since the last round-trip
func (a *Agent) takeWaiting() []llm.Message {
	a.waitingMu.Lock()
	asks := a.waiting
	a.waiting = nil
	a.waitingMu.Unlock() // reading pictures says things, and a front end reads Waiting while it draws
	messages := make([]llm.Message, 0, len(asks))
	for _, ask := range asks {
		expanded, err := a.expandSkill(ask)
		if err != nil {
			a.tell(err.Error())
			continue
		}
		messages = append(messages, llm.Message{Role: "user", Content: expanded, Attachments: a.picturesIn(ask)})
	}
	return messages
}

// SendNow stops the reply in flight so what is waiting goes at once; false is a run between replies
func (a *Agent) SendNow() bool {
	if len(a.Waiting()) == 0 {
		return false
	}
	a.flightMu.Lock()
	defer a.flightMu.Unlock()
	if a.stopFlight == nil {
		return false // tools are running: the ask joins when they finish, as it would anyway
	}
	a.sentNow.Store(true)
	a.stopFlight()
	return true
}

// inFlight records how to stop the reply now streaming; nil says no reply is streaming
func (a *Agent) inFlight(stop func()) {
	a.flightMu.Lock()
	defer a.flightMu.Unlock()
	if stop != nil {
		a.sentNow.Store(false) // a stop that landed after the last reply had finished says nothing of this one
	}
	a.stopFlight = stop
}

// dropWaiting forgets what was waiting: a conversation starting over has nothing left to steer.
func (a *Agent) dropWaiting() {
	a.waitingMu.Lock()
	defer a.waitingMu.Unlock()
	a.waiting = nil
}
