package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// settingsScreen is /settings: every knob grouped, each changed through the menu that suits its kind
type settingsScreen struct {
	rows   []config.Setting // the knobs after the server row, in the order their groups are shown
	at     int              // the row under the cursor; 0 is the server row
	menu   *settingMenu     // the editor open on the row under the cursor; nil while browsing
	note   string           // what the last change did, or why it did not happen
	bad    bool             // the note is a refusal
	budget func() int       // the thinking cap the next request carries, after the window's cut
	level  func() string    // the thinking level the next request carries, which /think may have moved
	filter textinput.Model  // narrows the list to the settings that say what is typed
	top    int              // the first line of the list in view
	page   int              // how many lines of it are
}

// settingsEditor is what the screen changes settings through: the session writes, reloads and applies
type settingsEditor interface {
	writeSetting(key, value string) error
	removeSetting(key, value string) error
	previewSetting(key, value string) // draws a choice before it is made; writes nothing
}

// paneRows is what the details take under the list, where there is no room for them beside it
const paneRows = 9

// handled are the knobs the server row stands for: they are not listed twice.
var handled = map[string]bool{"base_url": true, "model": true}

// liveKnobs are the settings a running session takes up at once, from config's one key list
var liveKnobs = config.LiveKnobs()

// groupOrder is the order the headings are shown in; the server row heads the first
var groupOrder = []string{config.GroupModel, config.GroupContext, config.GroupTools,
	config.GroupSessions, config.GroupAppearance}

func newSettingsScreen(cfg config.Config) *settingsScreen {
	s := &settingsScreen{filter: newFilter("type to find a setting")}
	s.load(cfg)
	return s
}

// load reads the resolved settings again, grouped, for the rows and for the value shown beside each
func (s *settingsScreen) load(cfg config.Config) {
	s.rows = s.rows[:0]
	all := cfg.Catalogue()
	for _, group := range groupOrder {
		for _, set := range all {
			if set.Group == group && !handled[set.Key] {
				s.rows = append(s.rows, set)
			}
		}
	}
}

// current is the knob under the cursor; the server row has none.
func (s *settingsScreen) current() (config.Setting, bool) {
	if s.at == 0 {
		return config.Setting{}, false
	}
	return s.rows[s.at-1], true
}

// found are the rows the search leaves, by index; an empty search leaves them all
func (s *settingsScreen) found() []int {
	needle := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	var out []int
	if strings.Contains("server & model base_url url", needle) {
		out = append(out, 0)
	}
	for i, set := range s.rows {
		if strings.Contains(strings.ToLower(strings.Join([]string{set.Label, set.Key, set.Group, set.Note}, " ")), needle) {
			out = append(out, i+1)
		}
	}
	return out
}

// move steps the cursor through the rows found; wrap has the ends meet
func (s *settingsScreen) move(by int, wrap bool) {
	found := s.found()
	if len(found) == 0 {
		return
	}
	at := slices.Index(found, s.at) + by
	if wrap {
		at = (at + len(found)) % len(found)
	}
	s.at = found[min(max(at, 0), len(found)-1)]
	s.note, s.bad = "", false // what a change said was about the row the cursor left
}

// search gives the search box what was typed and keeps the cursor on a row it leaves
func (s *settingsScreen) search(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	s.filter, cmd = s.filter.Update(msg)
	if found := s.found(); len(found) > 0 && !slices.Contains(found, s.at) {
		s.at = found[0]
	}
	return cmd
}

type settingsAction int

const (
	actNone settingsAction = iota
	actClose
	actServer
)

// key handles a press: an open menu has it first, then the list moves, opens a menu or resets
func (s *settingsScreen) key(msg tea.KeyMsg, ed settingsEditor) (settingsAction, tea.Cmd) {
	if s.menu != nil {
		return actNone, s.menuKey(msg, ed)
	}
	set, onKnob := s.current()
	key := msg.String()
	if key == "space" && s.filter.Value() != "" {
		return actNone, s.search(msg) // a space in a search is typed; with nothing typed it still acts as enter
	}
	switch key {
	case "esc", "ctrl+c":
		return actClose, nil
	case "up":
		s.move(-1, true)
	case "down":
		s.move(1, true)
	case "pgup":
		s.move(-max(s.page-1, 1), false)
	case "pgdown":
		s.move(max(s.page-1, 1), false)
	case "home":
		s.move(-len(s.rows)-1, false)
	case "end":
		s.move(len(s.rows)+1, false)
	case "left", "right":
		// a choice steps through its options in place, the quick way; its menu shows them all
		if onKnob && len(set.Options) > 0 && !set.List {
			by := 1
			if key == "left" {
				by = -1
			}
			s.step(set, by, ed)
		}
	case "delete":
		if onKnob && len(s.found()) > 0 {
			s.reset(set, ed)
		}
	case "enter", "space":
		if len(s.found()) == 0 {
			return actNone, nil
		}
		switch {
		case !onKnob:
			return actServer, nil
		case set.Switch:
			next := "on"
			if set.Value == "on" {
				next = "off"
			}
			s.commit(ed.writeSetting(set.Key, next))
		default:
			s.note, s.bad = "", false
			s.menu = newSettingMenu(set)
			return actNone, s.menu.focus()
		}
	default:
		return actNone, s.search(msg)
	}
	return actNone, nil
}

// step moves a choice to the next or previous of its options and writes it.
func (s *settingsScreen) step(set config.Setting, by int, ed settingsEditor) {
	at, n := slices.Index(set.Options, set.Value), len(set.Options)
	s.commit(ed.writeSetting(set.Key, set.Options[((at+by)%n+n)%n]))
}

// reset takes a knob back to its built-in, which only a file that chose something can do
func (s *settingsScreen) reset(set config.Setting, ed settingsEditor) {
	if set.From == config.FromDefault {
		s.note, s.bad = set.Label+" is already the default", false
		return
	}
	s.commit(ed.writeSetting(set.Key, "unset"))
}

// commit reports what a write did: a refusal says why and leaves the file alone
func (s *settingsScreen) commit(err error) bool {
	if err != nil {
		s.note, s.bad = strings.TrimPrefix(err.Error(), "not changed: "), true
		return false
	}
	s.bad = false
	return true
}

// lines are the headings and the rows the search leaves, the server row under the first heading
func (s *settingsScreen) lines() []listLine {
	var out []listLine
	last := ""
	for _, i := range s.found() {
		group := groupOrder[0]
		if i > 0 {
			group = s.rows[i-1].Group
		}
		if group != last {
			out, last = append(out, listLine{heading: group}), group
		}
		out = append(out, listLine{row: i})
	}
	return out
}

// view draws the screen over the terminal: the search, the settings, and the one under the cursor explained
func (s *settingsScreen) view(width, height int, cfg config.Config, model string) string {
	inner, rows := panelInner(width), panelRows(height)
	s.filter.SetWidth(max(inner-4, 1))
	label, head := s.scope(cfg)
	body := append([]string{styleKey.Render("› ") + s.filter.View()}, head...)
	rows -= len(body) + 1                              // the last row is what the last change did
	list, details, split := splitWidths(inner, 52, 64) // a label and its value both fit
	if split {
		body = append(body, columns(s.list(list, rows, cfg, model, true), list, s.pane(details, rows, cfg, model), details, rows)...)
	} else {
		keep := max(min(paneRows, rows*2/3), 1)
		tall := max(rows-1-keep, 1)
		body = append(body, fillRows(s.list(inner, tall, cfg, model, false), tall)...)
		body = append(body, styleBorder.Render(strings.Repeat("─", inner)))
		body = append(body, fillRows(s.pane(inner, keep, cfg, model), keep)...)
	}
	return panel(width, height, "Settings", label, append(body, s.noteLine(inner)), s.hint())
}

// fillRows is exactly n rows: cut, or made up with blank ones
func fillRows(rows []string, n int) []string {
	for len(rows) < n {
		rows = append(rows, "")
	}
	return rows[:n]
}

// scope is which file a change lands in, with a warning and a way out when every project reads it
func (s *settingsScreen) scope(cfg config.Config) (label string, head []string) {
	where, local := config.SettingsTarget(cfg.Root)
	if local {
		return styleDim.Render("this project · .ykode/settings.yaml"), nil
	}
	return styleWarn.Render("⚠ global · every project reads it"),
		[]string{styleDim.Render("/create-local-setting gives this project a file of its own · " + shortenHome(where))}
}

// list is the window of settings around the cursor; brief rows leave the rest to the details beside them
func (s *settingsScreen) list(width, rows int, cfg config.Config, model string, brief bool) []string {
	all := s.lines()
	if len(all) == 0 {
		return []string{styleDim.Render("no setting says " + s.filter.Value())}
	}
	cursor := max(slices.IndexFunc(all, func(l listLine) bool { return l.heading == "" && l.row == s.at }), 0)
	if cursor > 0 && all[cursor-1].heading != "" && rows > 1 && s.top >= cursor {
		s.top = cursor - 1 // a row at the top of the window keeps the heading it is under
	}
	s.top, s.page = keepInView(s.top, cursor, rows, len(all)), rows
	labelW := len("Server & model")
	for _, set := range s.rows {
		labelW = max(labelW, lipgloss.Width(set.Label))
	}
	inner := width
	if len(all) > rows {
		inner -= 2 // the bar and the space before it
	}
	seen := make([]string, 0, rows)
	for _, l := range all[s.top:min(s.top+rows, len(all))] {
		if l.heading != "" {
			seen = append(seen, styleGutter.Render(strings.ToUpper(l.heading)))
			continue
		}
		row := s.row(l.row, labelW, inner, cfg, model, brief)
		if l.row == s.at {
			row = pickedRow(row, inner)
		}
		seen = append(seen, row)
	}
	return withBar(seen, width, s.top, len(all))
}

// row is one knob: the cursor, its label, its value, and whether a running session takes it at once
func (s *settingsScreen) row(i, labelW, width int, cfg config.Config, model string, brief bool) string {
	mark := "  "
	if i == s.at {
		mark = "❯ "
	}
	if i == 0 {
		what := orUnset(model)
		if !brief {
			what += " · " + cfg.BaseURL
		}
		return cutToWidth(mark+padTo("Server & model", labelW)+"  "+what, width)
	}
	set := s.rows[i-1]
	tag := ""
	if !brief {
		if tag = styleDim.Render("restart"); set.Live {
			tag = settingsLive.Render("   live")
		}
	}
	room := max(width-2-labelW-2-2-lipgloss.Width(tag), 8)
	value := cutToWidth(shownValue(set), room)
	gap := strings.Repeat(" ", max(room-lipgloss.Width(value), 0)+2)
	switch {
	case set.Switch && set.Value == "on":
		value = styleOK.Render(value)
	case set.From == config.FromDefault:
		value = styleDim.Render(value)
	}
	return mark + padTo(set.Label, labelW) + "  " + value + gap + tag
}

// shownValue is a knob's value as a reader takes it in: units said, switches marked, empty lists named
func shownValue(set config.Setting) string {
	switch {
	case set.Switch && set.Value == "on":
		return "● on"
	case set.Switch:
		return "○ off"
	case set.List && set.Value == "":
		return "none"
	case set.Value == "":
		return "default"
	}
	if n, err := strconv.Atoi(set.Value); err == nil && set.Unit != "" {
		return groupDigits(n) + " " + set.Unit
	}
	return set.Value
}

// pane is the knob under the cursor explained, or the menu open on it
func (s *settingsScreen) pane(width, rows int, cfg config.Config, model string) []string {
	if s.menu != nil {
		return s.menu.view(width, rows, s)
	}
	if len(s.found()) == 0 {
		return nil
	}
	return s.detail(width, rows, cfg, model)
}

// detailTall is the rows from which the details are a table with the choices under it, not two lines
const detailTall = 14

// detail explains the knob under the cursor: what it is, where its value came from, and when it applies
func (s *settingsScreen) detail(width, rows int, cfg config.Config, model string) []string {
	set, ok := s.current()
	if !ok {
		lines := append([]string{settingsKey.Render("Server & model")},
			wrap("the server ykode asks and the model it runs: enter connects, lists the models and switches to the one picked", width)...)
		return append(lines, "", factRow("server", orUnset(cfg.BaseURL)), factRow("model", orUnset(model)))
	}
	lines := []string{settingsKey.Render(set.Label) + "  " + styleDim.Render(set.Key)}
	lines = append(lines, wrap(set.Note, width)...)
	when := "applies at the next start"
	if set.Live {
		when = "applies now"
	}
	def := shownValue(config.Setting{Value: set.Default, Unit: set.Unit, Switch: set.Switch, List: set.List})
	if rows >= detailTall {
		lines = append(lines, "", factRow("now", styleBold.Render(shownValue(set))), factRow("default", def),
			factRow("source", fromWords(set.From)), factRow("a change", when))
		if len(set.Options) > 0 {
			lines = append(append(lines, ""), chips(set, width)...)
		}
	} else {
		lines = append(lines, styleDim.Render(cutToWidth(fmt.Sprintf("default %s · %s · %s", def, fromWords(set.From), when), width)))
	}
	if set.From == config.FromEnv || set.From == config.FromFlag {
		for _, row := range wrap("a "+set.From+" sets this for the run: the file is changed, the "+set.From+" still wins", width) {
			lines = append(lines, styleWarn.Render(row))
		}
	}
	if note := s.thinkingNote(set); note != "" {
		lines = append(lines, "")
		for _, row := range wrap(note, width) {
			lines = append(lines, styleDim.Render(row))
		}
	}
	return lines
}

// factRow is one named fact, the names in a column
func factRow(name, value string) string { return styleDim.Render(padTo(name, 10)) + value }

// chips are a setting's choices in as few rows as they take, what is chosen standing out
func chips(set config.Setting, width int) []string {
	var rows []string
	line := ""
	for _, option := range set.Options {
		chip := styleDim.Render(" " + option + " ")
		if option == set.Value || slices.Contains(set.Items, option) {
			chip = stylePicked.Render(" " + option + " ")
		}
		if line != "" && lipgloss.Width(line)+1+lipgloss.Width(chip) > width {
			rows, line = append(rows, line), ""
		}
		if line != "" {
			line += " "
		}
		line += chip
	}
	return append(rows, line)
}

// fromWords says where a value came from as a sentence would.
func fromWords(from string) string {
	switch from {
	case config.FromDefault:
		return "not set"
	case config.FromFile:
		return "set in the global file"
	case config.FromProject:
		return "set in this project's file"
	}
	return "set by " + from
}

// noteLine is what the last change did, green, or why it was refused, red; blank when nothing happened
func (s *settingsScreen) noteLine(width int) string {
	if s.note == "" {
		return ""
	}
	style := styleOK
	if s.bad {
		style = styleBad
	}
	return style.Render(cutToWidth(s.note, width))
}

func (s *settingsScreen) hint() string {
	if s.menu != nil {
		return s.menu.hint()
	}
	set, ok := s.current()
	switch {
	case !ok:
		return "type to search · ↑/↓ moves · enter opens the server screen · esc closes"
	case set.Switch:
		return "type to search · ↑/↓ moves · delete resets it · enter turns it on or off · esc closes"
	case len(set.Options) > 0 && !set.List:
		return "type to search · ↑/↓ moves · delete resets it · ←/→ steps the choice · enter lists them · esc closes"
	case set.List:
		return "type to search · ↑/↓ moves · delete empties it · enter edits the list · esc closes"
	}
	return "type to search · ↑/↓ moves · delete resets it · enter edits the value · esc closes"
}

// ---- the session's side of the screen ------------------------------------------------------------

// openSettings waits for the turn: a running request is using the client, model and options
func (m *model) openSettings() {
	if m.running {
		m.log.notice("settings change between turns: press esc to stop this one first")
		return
	}
	m.screen = newSettingsScreen(m.cfg)
	m.screen.budget = m.agent.ThinkingBudget // the screen says what the server gets, not only what was asked
	m.screen.level = m.agent.ThinkingLevel
}

// openServer is the first row: the screen a first run starts with, over this one.
func (m *model) openServer() {
	m.modal = newSetup(SetupStart{BaseURL: m.cfg.BaseURL, APIKey: string(m.cfg.APIKey), KeyServer: m.cfg.BaseURL, Model: m.agent.Model(), Inside: true}, m.probe)
	m.modal.width = m.width
}

// screenMsg gives the settings screen its keys. The server screen, when it is open, has them first.
func (m *model) screenMsg(msg tea.Msg) (tea.Cmd, bool) {
	if paste, ok := msg.(tea.PasteMsg); ok {
		return m.screen.paste(paste), true
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil, false
	}
	action, cmd := m.screen.key(key, m)
	switch action {
	case actClose:
		m.screen = nil
		m.refresh()
	case actServer:
		m.openServer()
	}
	return cmd, true
}

// writeSetting writes a knob, reloads the settings, and applies what a live session can take
func (m *model) writeSetting(key, value string) error {
	before := m.cfg
	_, local, err := config.Set(m.cfg.Root, key, value)
	if err != nil {
		return err
	}
	return m.reloadSettings(before, key, m.screenSaved(key, local))
}

// previewSetting draws a theme before it is chosen; the session under the screen is redrawn when it closes
func (m *model) previewSetting(key, value string) {
	if key == "theme" {
		m.theme = value
		m.setPalette()
	}
}

// removeSetting takes one entry off a list setting, then reloads as any other change does
func (m *model) removeSetting(key, value string) error {
	before := m.cfg
	_, local, err := config.Remove(m.cfg.Root, key, value)
	if err != nil {
		return err
	}
	return m.reloadSettings(before, key, m.screenSaved(key, local))
}

// screenSaved says a change was written, by the name the screen shows it under and the file it went to
func (m *model) screenSaved(key string, local bool) string {
	label := key
	if set, ok := find(m.cfg.Catalogue(), key); ok {
		label = set.Label
	}
	if local {
		return "✓ " + label + " saved to this project's settings"
	}
	return "✓ " + label + " saved to the global settings"
}

// reloadSettings reads the files back after a change, so the screen shows what the next run will read
func (m *model) reloadSettings(before config.Config, key, said string) error {
	fresh, err := m.cfg.Reload()
	if err != nil {
		return err
	}
	m.cfg = fresh
	m.screen.load(fresh)
	m.screen.note = said
	if liveKnobs[key] {
		m.applyLive(before, fresh)
	}
	return nil
}

// applyLive hands the session what the change moved. Only the knobs in liveKnobs are here.
func (m *model) applyLive(before, now config.Config) {
	if now.Theme != before.Theme {
		m.useTheme(now.Theme) // the settings screen itself is redrawn in it as the choice lands
	}
	if now.ThinkingLevel != before.ThinkingLevel {
		// only a change to the level is written: saving the old value would undo an unsaved /think
		m.agent.SetThinkingLevel(now.ThinkingLevel) // a turn in flight refuses, and says so itself
	}
	m.agent.Tune(func(o *agent.Options) {
		o.MaxTurns, o.MaxTokens, o.SafetyMargin = now.MaxTurns, now.MaxTokens, now.SafetyMargin
		o.ThinkingBudget = now.ThinkingBudget
		// the model cards travel with the run, so a later /model takes the model it switches to
		o.Cards = now.Cards()
		if card, known := o.Cards[m.agent.Model()]; known {
			o.Thinking, o.NoThink = card.Thinking, card.NoThink
		}
	})
}

// thinkingNote says what the two thinking settings put on the wire, as the next request would carry them
func (s *settingsScreen) thinkingNote(set config.Setting) string {
	switch set.Key {
	case "thinking_level":
		if set.Value == llm.ThinkingOff {
			return "the model answers straight away: sent as reasoning_effort none, and as enable_thinking false " +
				"for a template that reads only that"
		}
		return "sent as reasoning_effort " + set.Value + "; how many tokens it may spend is the thinking cap"
	case "thinking_budget":
		if s.budget == nil {
			return ""
		}
		if s.level != nil && s.level() == llm.ThinkingOff {
			return "thinking is off, so no cap is sent: this one applies once thinking_level is on again"
		}
		asked, sent := s.asked(), s.budget()
		switch {
		case sent <= 0:
			return "no cap: the reply has no known size, so thinking may take all of it"
		case asked <= 0:
			return fmt.Sprintf("no cap of its own: thinking may take %s tokens now, what the reply spares "+
				"after the answer's room", groupDigits(sent))
		case sent < asked:
			return fmt.Sprintf("thinking stops at %s tokens now: the window has too little left for %s "+
				"(/compact or /reset gives the room back)", groupDigits(sent), groupDigits(asked))
		}
		return fmt.Sprintf("thinking stops at %s tokens and the answer takes the rest of the reply", groupDigits(sent))
	}
	return ""
}

// asked is the thinking cap the settings name, before the window cuts it; 0 is none
func (s *settingsScreen) asked() int {
	for _, row := range s.rows {
		if row.Key == "thinking_budget" {
			n, _ := strconv.Atoi(row.Value)
			return n
		}
	}
	return 0
}

// groupDigits writes 16384 as 16,384.
func groupDigits(n int) string {
	text := fmt.Sprint(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

// openSettingsOn opens with the cursor on one setting, rather than printing its value
func (m *model) openSettingsOn(key string) {
	m.openSettings()
	if m.screen == nil {
		return
	}
	for i, set := range m.screen.rows {
		if set.Key == key {
			m.screen.at = i + 1 // the first row is the server and model, above the settings themselves
			return
		}
	}
}
