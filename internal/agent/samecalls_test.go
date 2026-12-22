package agent

import (
	"context"
	"testing"
)

// the same read, answered the same way, for ever: nothing else ends it when there is no round limit
func TestTheSameCallWithTheSameResultIsStopped(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("", "", "read_file", []string{`{"path":"seeded.txt"}`}, "tool_calls")}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{CtxSize: 64000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "read it"); err != nil {
		t.Fatal(err)
	}
	if len(stub.requests) != sameCallStop || a.Unanswered() == nil || !sink.noticed("the same call") {
		t.Errorf("%d requests, unanswered = %v; want it stopped after %d", len(stub.requests), a.Unanswered(), sameCallStop)
	}
}
