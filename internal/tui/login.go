package tui

import (
	"errors"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/home"
)

// loginScreen is a masked credential prompt; the normal settings catalogue never contains it.
type loginScreen struct {
	input textinput.Model
	save  func(string) error
	err   string
}

func newLoginScreen(save func(string) error) *loginScreen {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = "API key"
	in.EchoMode = textinput.EchoPassword
	in.EchoCharacter = '*'
	in.CharLimit = 4096
	in.SetWidth(48)
	in.Focus()
	return &loginScreen{input: in, save: save}
}

func (s *loginScreen) view(width, height int) string {
	inner := overlayInner(width)
	body := []string{""}
	about := "Enter a bearer key. It is saved in " + shortenHome(home.AuthFile()) + " with 0600 permissions."
	for _, row := range wrap(about, inner) {
		body = append(body, setupDim.Render(row))
	}
	body = append(append(body, ""), strings.Split(field("API key", s.input.View(), true), "\n")...)
	body = append(body, "")
	if s.err != "" {
		for _, row := range wrap(s.err, inner) {
			body = append(body, setupError.Render(row))
		}
	}
	return dialog(width, height, "ykode · LiteLLM API key", "", body, "enter saves · esc cancels")
}

func (s *loginScreen) keys(msg tea.Msg) (tea.Cmd, overlayNext, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			return nil, closeOverlay, true
		case "enter":
			key := strings.TrimSpace(s.input.Value())
			if key == "" {
				s.err = "API key is needed"
				return nil, stayOpen, true
			}
			if err := s.save(key); err != nil {
				s.err = err.Error()
				return nil, stayOpen, true
			}
			s.err = ""
			s.input.Reset()
			return nil, closeOverlay, true
		}
		var cmd tea.Cmd
		s.input, cmd = s.input.Update(msg)
		return cmd, stayOpen, true
	case tea.PasteMsg:
		var cmd tea.Cmd
		s.input, cmd = s.input.Update(msg)
		return cmd, stayOpen, true
	default:
		return nil, stayOpen, false
	}
}

func (m *model) openLogin() {
	m.picker = newLoginScreen(m.saveAPIKey)
	m.refresh()
}

// saveAPIKey updates the user-level file before applying the key to this run's client.
func (m *model) saveAPIKey(key string) error {
	if err := config.SaveAPIKey(m.cfg.Root, m.cfg.BaseURL, key); err != nil {
		return err
	}
	if !m.agent.SetAPIKey(key) {
		return errors.New("API key saved, but this run could not apply it during a turn; restart ykode to use it")
	}
	m.cfg.APIKey = config.Secret(key)
	m.log.notice("API key saved to " + shortenHome(home.AuthFile()))
	return nil
}
