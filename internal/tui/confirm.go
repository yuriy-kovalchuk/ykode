package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// confirm asks once before something that cannot be undone, in the same box the lists use
type confirm struct {
	title, ask string
	yes        func()
}

// confirmCommand puts the question with the command that answers it, which runs as typed would
func (m *model) confirmCommand(line, title, ask string) {
	m.picker = &confirm{
		title: title,
		ask:   ask,
		yes: func() {
			out, _, err := m.agent.Command(m.ctx, line)
			if out = strings.TrimRight(out, "\n"); out != "" {
				m.log.output(out)
			}
			if err != nil {
				m.err = err.Error()
			}
		},
	}
}

func (c *confirm) keys(msg tea.Msg) (tea.Cmd, overlayNext, bool) {
	key, isKey := msg.(tea.KeyMsg)
	if !isKey {
		return nil, stayOpen, false
	}
	switch key.String() {
	case "y", "Y", "enter":
		c.yes()
		return nil, closeOverlay, true
	case "n", "N", "esc", "ctrl+c":
		return nil, closeOverlay, true
	}
	return nil, stayOpen, true
}

func (c *confirm) view(width, height int) string {
	body := []string{""}
	for _, row := range wrap(c.ask, overlayInner(width)) {
		body = append(body, styleBold.Render(row))
	}
	return dialog(width, height, "ykode · "+c.title, "", append(body, ""), "enter does it · esc leaves it")
}
