package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func argumentPieces(t *testing.T, content string) []string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"path": "a.txt", "content": content})
	if err != nil {
		t.Fatal(err)
	}
	var pieces []string
	for s := string(raw); s != ""; {
		n := min(5, len(s))
		pieces, s = append(pieces, s[:n]), s[n:]
	}
	return pieces
}

// arguments are not answer text, so a call that never ends its file was stopped by nothing
func TestACallRepeatingOneLineForeverIsStopped(t *testing.T) {
	pieces := argumentPieces(t, strings.Repeat("the very same line of the file again\n", 5000))
	stub := &stubServer{scripts: []string{sse("", "", "write_file", pieces, "tool_calls")}}
	sink := &captureSink{}
	a, done := newAgent(t, stub, Options{MaxTurns: 3, CtxSize: 8000}, sink)
	defer done()

	if err := a.Ask(context.Background(), "write it"); err != nil {
		t.Fatal(err)
	}
	if !sink.noticed("kept repeating the same lines") || a.Unanswered() == nil {
		t.Error("a call repeating one line 5000 times ran to its end")
	}
}

func TestAFileWithManyAlikeLinesIsNotALoop(t *testing.T) {
	var b strings.Builder
	for i := range 400 {
		fmt.Fprintf(&b, "\tif err := step%d(ctx, options); err != nil {\n\t\treturn fmt.Errorf(\"the step failed: %%w\", err)\n\t}\n", i)
	}
	b.WriteString(strings.Repeat("0, 0, 0, 0, 0, 0, 0, 0, 0, 0,\n", 150))
	w := &callRepeats{seen: map[string]int{}}
	for _, piece := range argumentPieces(t, b.String()) {
		if w.add(piece) {
			t.Fatal("an honest file was taken for a loop")
		}
	}
}
