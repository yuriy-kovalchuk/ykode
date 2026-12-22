package tui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/theme"
)

// a probe that answers like a server with two models, and records what it was asked
type fakeServer struct {
	asked   []string
	refuses bool
}

func (f *fakeServer) probe(_ context.Context, url, _ string) (string, []llm.ModelInfo, error) {
	f.asked = append(f.asked, url)
	if f.refuses {
		return url, nil, errors.New("connection refused")
	}
	return url, []llm.ModelInfo{{ID: "qwen-small", CtxSize: 32768}, {ID: "qwen-big", CtxSize: 131072}}, nil
}

func press(m *setupModel, keys ...tea.KeyPressMsg) {
	for _, k := range keys {
		_, cmd := m.Update(k)
		// only enter's command is the probe; other keys return the cursor's blink timer
		if cmd != nil && k.Code == tea.KeyEnter {
			if msg, ok := cmd().(probeDoneMsg); ok {
				m.Update(msg)
			}
		}
	}
}

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	tab   = tea.KeyPressMsg{Code: tea.KeyTab}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
)

func typed(s string) tea.KeyPressMsg { return typedKeys(s) }

// the whole first run: a URL, enter, a model, enter - and the answer is what gets saved
func TestSetupConnectsAndPicksAModel(t *testing.T) {
	server := &fakeServer{}
	m := newSetup(SetupStart{BaseURL: "http://gpu.local:8080/v1"}, server.probe)

	press(m, enter)
	if m.step != stepModel {
		t.Fatalf("after connecting, the screen is at step %d, want the model list (err %q)", m.step, m.err)
	}
	if view := m.render(); !strings.Contains(view, "qwen-small") || !strings.Contains(view, "131k context") {
		t.Errorf("the models and their windows are not listed:\n%s", view)
	}
	press(m, down, enter)
	if !m.done {
		t.Fatal("choosing a model did not finish the setup")
	}
	if m.result.BaseURL != "http://gpu.local:8080/v1" || m.result.Model != "qwen-big" || m.result.CtxSize != 131072 {
		t.Errorf("result = %+v, want the server and the second model", m.result)
	}
}

// a server that does not answer keeps the form, says why, and lets the URL be fixed
func TestSetupSaysWhyAServerDidNotAnswer(t *testing.T) {
	server := &fakeServer{refuses: true}
	m := newSetup(SetupStart{BaseURL: "http://nowhere:1/v1"}, server.probe)
	press(m, enter)
	if m.step != stepServer || !strings.Contains(m.render(), "connection refused") {
		t.Fatalf("a refused connection is not explained on the form:\n%s", m.render())
	}
	server.refuses = false
	press(m, enter)
	if m.step != stepModel {
		t.Error("a second try after the server came up did not get through")
	}
}

// the URL is cleaned up the way people type it: no scheme, a trailing slash
func TestSetupCleansUpATypedURL(t *testing.T) {
	server := &fakeServer{}
	m := newSetup(SetupStart{}, server.probe)
	press(m, typed("gpu.local:8080/v1/"), enter)
	if len(server.asked) != 1 || server.asked[0] != "http://gpu.local:8080/v1" {
		t.Errorf("the server was asked at %v, want http://gpu.local:8080/v1", server.asked)
	}
	m = newSetup(SetupStart{BaseURL: ""}, server.probe)
	press(m, enter)
	if !strings.Contains(m.err, "URL is needed") {
		t.Errorf("an empty URL was not caught: %q", m.err)
	}
}

// a screen opened because the server went away says so first
func TestSetupShowsWhyItOpened(t *testing.T) {
	m := newSetup(SetupStart{BaseURL: "http://old/v1", Problem: "cannot reach server at http://old/v1"}, (&fakeServer{}).probe)
	if !strings.Contains(m.render(), "cannot reach server") {
		t.Errorf("the reason the setup opened is not shown:\n%s", m.render())
	}
}

// esc on the form leaves without a result; on the model list it goes back to the form
func TestSetupEscGoesBackThenLeaves(t *testing.T) {
	m := newSetup(SetupStart{BaseURL: "http://gpu/v1"}, (&fakeServer{}).probe)
	press(m, enter, esc)
	if m.step != stepServer || m.done {
		t.Fatal("esc on the model list did not go back to the form")
	}
	_, cmd := m.Update(esc)
	if cmd == nil || m.done {
		t.Error("esc on the form did not leave, or left with a result")
	}
}

// llama-server serves the OpenAI routes under /v1; a URL typed without it still connects
func TestTheProbeAddsTheV1PeopleLeaveOff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"qwen","meta":{"n_ctx":4096}}]}`)
	}))
	defer srv.Close()

	found, models, err := probeServer(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if found != srv.URL+"/v1" || len(models) != 1 || models[0].ID != "qwen" {
		t.Errorf("found %q with %v, want %s/v1 and the one model", found, models, srv.URL)
	}
	if _, _, err := probeServer(context.Background(), srv.URL+"/nothing", ""); err == nil {
		t.Error("a URL nothing answers at was reported as working")
	}
}

func TestTheSetupProbeUsesTheAPIKey(t *testing.T) {
	const key = "sk-test"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"m"},{"id":"other"}]}`)
	}))
	defer srv.Close()

	m := newSetup(SetupStart{BaseURL: srv.URL, APIKey: key}, probeServer)
	press(m, enter)
	if m.step != stepModel {
		t.Fatalf("the authenticated probe did not reach the model list: %s", m.err)
	}
}

// run on its own the server screen is in the chosen theme, and auto still follows the terminal
func TestTheServerScreenRunOnItsOwnTakesTheTheme(t *testing.T) {
	t.Cleanup(func() { usePalette(theme.For(true)) })
	m := newSetup(SetupStart{Theme: "nord"}, nil)
	m.ownPalette()
	nord, _ := theme.Named("nord")
	if v := m.View(); v.BackgroundColor == nil {
		t.Error("the screen left the terminal its own ground under nord")
	}
	if codeOf(setupTitle) != codeOf(lipgloss.NewStyle().Foreground(colour(nord.Cyan)).Bold(true)) {
		t.Error("the title is not in nord's cyan")
	}
	m.Update(tea.BackgroundColorMsg{Color: color.White})
	if m.painted.Name != "nord" {
		t.Errorf("a light terminal swapped nord for %s", m.painted.Name)
	}

	auto := newSetup(SetupStart{Theme: theme.Auto}, nil)
	auto.ownPalette()
	auto.Update(tea.BackgroundColorMsg{Color: color.White})
	if auto.painted.Name != "ykode-light" || auto.View().BackgroundColor != nil {
		t.Errorf("auto on a light terminal drew %s", auto.painted.Name)
	}
}

// run on its own the box sits in the middle of the terminal, not against its corner
func TestTheSetupScreenCentresItsBox(t *testing.T) {
	const width, height = 100, 30
	m := newSetup(SetupStart{}, (&fakeServer{}).probe)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})

	left, right, top, bottom := boxMargins(stripCodes(m.View().Content), width, height)
	if !evenlySplit(left, right) || !evenlySplit(top, bottom) {
		t.Errorf("the box is off-centre: %d left, %d right, %d above, %d below", left, right, top, bottom)
	}
	if top == 0 || left == 0 {
		t.Errorf("the box is against the terminal's corner: %d left, %d above", left, top)
	}
}

// boxMargins says how many blank columns and rows surround the drawn block
func boxMargins(frame string, width, height int) (left, right, top, bottom int) {
	left, right, top, bottom = width, 0, height, 0
	for y, row := range strings.Split(frame, "\n") {
		for x, r := range []rune(row) {
			if strings.TrimSpace(string(r)) == "" {
				continue
			}
			left, right, top, bottom = min(left, x), max(right, x), min(top, y), max(bottom, y)
		}
	}
	return left, width - 1 - right, top, height - 1 - bottom
}

// evenlySplit says whether two margins are the same, or a cell apart as a floor division leaves them
func evenlySplit(a, b int) bool { return a-b < 2 && b-a < 2 }

// a URL pasted on the server step lands in the URL box, so it can be connected to
func TestSetupTakesAPastedURL(t *testing.T) {
	server := &fakeServer{}
	m := newSetup(SetupStart{}, server.probe)
	m.Update(tea.PasteMsg{Content: "http://gpu.local:8080/v1"})
	press(m, enter)
	if len(server.asked) != 1 || server.asked[0] != "http://gpu.local:8080/v1" {
		t.Errorf("the server was asked at %v, want the pasted URL", server.asked)
	}
}

func TestSetupUsesAnEnteredKeyForTheProbeAndResult(t *testing.T) {
	const existing, entered = "sk-existing", "sk-entered"
	var probed string
	probe := func(_ context.Context, url, key string) (string, []llm.ModelInfo, error) {
		probed = key
		return url, []llm.ModelInfo{{ID: "m"}}, nil
	}
	m := newSetup(SetupStart{BaseURL: "http://gpu.local:8080/v1", APIKey: existing}, probe)
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.Update(tea.PasteMsg{Content: entered})
	if view := m.render(); strings.Contains(view, entered) {
		t.Error("the setup screen rendered the entered key instead of a mask")
	}

	press(m, enter)
	if probed != entered {
		t.Error("the probe did not use the key entered in the setup screen")
	}
	press(m, enter)
	if m.result.APIKey != entered {
		t.Error("the explicitly entered key was not returned for user-level saving")
	}
}

func TestSetupDoesNotReturnAnExistingKeyAsANewCredential(t *testing.T) {
	const existing = "sk-existing"
	m := newSetup(SetupStart{BaseURL: "http://gpu.local:8080/v1", APIKey: existing}, (&fakeServer{}).probe)
	if got := m.keyForProbe(); got != existing {
		t.Error("the existing credential was not used when the optional field was empty")
	}
	press(m, enter, enter)
	if m.result.APIKey != "" {
		t.Error("setup returned an existing environment or stored key as a new credential to save")
	}
}

// a mistyped address must not be handed the key another server gave out
func TestTheProbeKeepsTheKeyFromAnotherServer(t *testing.T) {
	var probed []string
	probe := func(_ context.Context, url, key string) (string, []llm.ModelInfo, error) {
		probed = append(probed, key)
		return url, nil, errors.New("HTTP 401")
	}
	m := newSetup(SetupStart{BaseURL: "http://other:8080/v1", APIKey: "sk-mine", KeyServer: "http://mine:4000/v1"}, probe)
	press(m, enter)
	if len(probed) != 1 || probed[0] != "" || !strings.Contains(m.err, "was not sent") {
		t.Errorf("another server was sent %q; the screen says %q", probed, m.err)
	}
	m.url.SetValue("http://mine:4000")
	press(m, enter)
	if probed[1] != "sk-mine" {
		t.Error("the key's own server was not sent it")
	}
}
