package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// lastDetailer is a read tool that keeps a last result anyway, though such tools overlap
type lastDetailer struct{}

func (*lastDetailer) Name() string                                         { return "read_file" }
func (*lastDetailer) Class() tools.Class                                   { return tools.ClassReads }
func (*lastDetailer) Description() string                                  { return "" }
func (*lastDetailer) Schema() json.RawMessage                              { return nil }
func (*lastDetailer) Run(context.Context, json.RawMessage) (string, error) { return "", nil }
func (*lastDetailer) LastDetail() tools.Detail                             { return tools.Detail{Change: "whose is it?"} }

func TestAnOverlappingToolReportsNoDetail(t *testing.T) {
	if got := detailOf(&lastDetailer{}); got != (tools.Detail{}) {
		t.Errorf("a tool that overlaps others reported %+v", got)
	}
}
