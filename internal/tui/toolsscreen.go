package tui

import (
	"bytes"
	"encoding/json"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
)

// toolsScreen is /tools: what the model may call and what each description costs a request
type toolsScreen struct {
	chooser
	specs []agent.Spec
	total int
}

func (m *model) openTools() {
	specs := m.agent.Specs()
	s := &toolsScreen{chooser: newChooser("tools", "tools the model may call",
		"type to narrow · ↑/↓ moves · tab reads it · esc closes"), specs: specs}
	s.readHint = "↑/↓ scrolls · ←/→ another one · esc goes back"
	s.read, s.roomy = s.whole, true
	for _, spec := range specs {
		s.total += spec.Bytes
	}
	s.load(s.toolRows())
	m.picker = s
}

func (s *toolsScreen) toolRows() []listRow {
	rows := make([]listRow, len(s.specs))
	for i, spec := range s.specs {
		rows[i] = listRow{
			id:    spec.Name,
			text:  spec.Name,
			hay:   spec.Name,
			cells: []listCell{{text: padTo(fmt.Sprintf("%d bytes", spec.Bytes), 12)}},
		}
	}
	return rows
}

func (s *toolsScreen) toolDetail(id string) []string {
	for _, spec := range s.specs {
		if spec.Name != id {
			continue
		}
		share := 0
		if s.total > 0 {
			share = spec.Bytes * 100 / s.total
		}
		return []string{
			styleAccent.Render(spec.Name),
			styleDim.Render(fmt.Sprintf("%d bytes in every request, %d%% of the %d the tools cost to describe", spec.Bytes, share, s.total)),
			"", spec.About,
		}
	}
	return nil
}

// whole is what the model is told about a tool: the description, then the arguments it may pass
func (s *toolsScreen) whole(id string, width int) []string {
	for _, spec := range s.specs {
		if spec.Name != id {
			continue
		}
		rows := append(wrap(spec.About, width), "", styleAccent.Render("arguments"))
		var schema bytes.Buffer
		if json.Indent(&schema, spec.Schema, "", "  ") != nil {
			return append(rows, wrapKept(string(spec.Schema), width)...)
		}
		return append(rows, wrapKept(schema.String(), width)...)
	}
	return nil
}

// pick says what this list is for: reading it, or narrowing it
func (s *toolsScreen) pick(id string) (tea.Cmd, overlayNext) {
	if id == "" {
		return nil, stayOpen
	}
	s.note = "nothing to choose here: tab reads what the model is told"
	return nil, stayOpen
}

func (s *toolsScreen) keys(msg tea.Msg) (tea.Cmd, overlayNext, bool) {
	return s.chooser.keys(msg, s.pick)
}

func (s *toolsScreen) view(width, height int) string {
	return s.chooser.view(width, height, s.toolDetail)
}
