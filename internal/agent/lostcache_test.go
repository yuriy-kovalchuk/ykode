package agent

import (
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

func TestAPromptReadAgainFromTheStartIsSaidOnce(t *testing.T) {
	sink := &captureSink{}
	a := New(nil, nil, "m", Options{}, sink)
	turn := func(prompt, cached int) bool {
		before := len(sink.events)
		a.add(llm.Message{Role: "user", Content: "more"})
		a.noticeLostCache(Stats{PromptTokens: prompt, CachedTokens: cached})
		return len(sink.events) > before
	}
	if turn(20000, 0) || turn(21000, 20000) {
		t.Error("a first prompt, or one served from the cache, was reported as lost")
	}
	if !turn(22000, 300) {
		t.Error("21000 cached tokens read again went unsaid")
	}
	if turn(23000, 300) {
		t.Error("the same news was said twice")
	}
}

func TestARewrittenConversationIsNotALostCache(t *testing.T) {
	sink := &captureSink{}
	a := New(nil, nil, "m", Options{}, sink)
	a.add(llm.Message{Role: "user", Content: "a long ask"})
	a.noticeLostCache(Stats{PromptTokens: 20000, CachedTokens: 19000})
	a.history[1].Content = "a summary" // what a fold does: the prefix moved, so a cold read is expected
	a.noticeLostCache(Stats{PromptTokens: 9000, CachedTokens: 100})
	if len(sink.events) > 0 {
		t.Errorf("a fold was reported as a lost cache: %+v", sink.events)
	}
}
