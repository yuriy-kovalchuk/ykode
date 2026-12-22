package agent

import (
	"errors"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// sameCallStop is high because waiting on a build or a server honestly asks the same thing for a while
const sameCallStop = 20

var errSameCall = errors.New("the model kept making the same call with the same result")

// sameCalls counts rounds in a row that asked the same thing and were told the same thing.
type sameCalls struct {
	last  string
	count int
}

// stuck takes one round, its calls and their results, and says whether it has now come back too often
func (s *sameCalls) stuck(calls []llm.ToolCall, results []llm.Message) bool {
	var round strings.Builder
	for _, c := range calls {
		round.WriteString(c.Function.Name + "\x00" + string(c.Function.Arguments) + "\x00")
	}
	for _, r := range results {
		said, _, _ := strings.Cut(r.Content, planNoteOpen) // the plan's reminder comes and goes on its own
		round.WriteString(said + "\x00")
	}
	if round.String() != s.last {
		s.last, s.count = round.String(), 0
	}
	s.count++
	return s.count >= sameCallStop
}
