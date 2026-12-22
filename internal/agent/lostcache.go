package agent

import "fmt"

// lostCacheMin is the smallest prompt worth a word: re-reading less than this costs no visible wait
const lostCacheMin = 4000

// servedPrompt is the last prompt the server counted, and what of the conversation it covered.
type servedPrompt struct {
	model    string
	tokens   int
	messages int
	bytes    int
	cached   bool // this server has reported a cache at least once
	told     bool
}

// noticeLostCache says once when a prompt that only grew was read again from near its start
func (a *Agent) noticeLostCache(stats Stats) {
	if stats.PromptTokens == 0 {
		return
	}
	was := a.served
	a.served = servedPrompt{model: a.model, tokens: stats.PromptTokens, messages: len(a.history),
		bytes: a.histBytes, cached: was.cached || stats.CachedTokens > 0, told: was.told}
	grewOnly := was.model == a.model && was.messages > 0 && was.messages <= len(a.history) &&
		historyBytes(a.history[:was.messages]) == was.bytes
	if was.told || !was.cached || !grewOnly || was.tokens < lostCacheMin || stats.CachedTokens >= was.tokens/2 {
		return
	}
	a.served.told = true
	a.tell(fmt.Sprintf("the server read %d tokens again: only %d of the last prompt's %d were still cached; "+
		"another conversation may share its slot, or the chat template rewrites earlier turns",
		stats.PromptTokens-stats.CachedTokens, stats.CachedTokens, was.tokens))
}
