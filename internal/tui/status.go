package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// ctx fullness above these is shown as a warning, then as a problem
const (
	ctxWarnPct = 60
	ctxBadPct  = 85
)

// status is what the two footer rows report.
type status struct {
	root      string // the project the session works in
	branch    string // what HEAD points at there; "" outside a repository
	model     string
	thinking  string // how deeply the model thinks on the turns that follow
	usage     agent.Usage
	ctxSize   int
	prefill   float64 // tokens per second the server read the prompt at
	decode    float64 // tokens per second it writes at
	estimated bool    // both were measured on this side while the reply streamed, so they carry a ~
	running   bool
	waiting   int
	room      string // what this ask had to do to fit the conversation in; "" when nothing did
	read      int    // prompt tokens the server has read of readTotal, while it reads
	readTotal int
	elapsed   time.Duration // how long the running prompt has been working
	took      time.Duration // how long the last prompt took, once it finished
	spinner   string
	keysHint  bool   // say that ? shows the keys
	quitting  bool   // ctrl+c was pressed once, and a second one leaves
	jobs      int    // background commands still running
	flash     string // a passing word, such as what a copy did, said before anything else on the right
	flashBad  bool   // that word is a failure
	width     int    // 0 leaves the two sides unaligned
}

// rootRoom and modelRoom are how much of the path and model name a short screen keeps
const (
	rootRoom  = 60
	modelRoom = 40
)

// factSep separates the facts on the left from what is happening on the right.
var factSep = styleDim.Render(" · ")

// sessionLine is the footer's top row: where the session runs, and which model and depth answer.
func sessionLine(s status) string {
	branch := ""
	if s.branch != "" {
		branch = " (" + s.branch + ")"
	}
	// the path is cut, never the branch: the branch is the part of this row that changes
	where := styleDim.Render(screenRow(shortenHome(s.root), max(rootRoom-lipgloss.Width(branch), 1))) + styleCode.Render(branch)
	depth := styleGutter.Render("✦ " + s.thinking)
	if s.thinking == llm.ThinkingOff {
		depth = styleDim.Render("thinking off")
	}
	return align([]string{styleAccent.Render("◆ ") + where},
		[]string{styleAccent.Render(screenRow(s.model, modelRoom)), depth}, s.width)
}

// statusLine is the footer's second row: what the conversation has cost, and what is happening now.
func statusLine(s status) string {
	return align(statusFacts(s), statusActivity(s), s.width)
}

// align spreads facts and activity, dropping facts from the front; what is now is never dropped
func align(facts, activity []string, width int) string {
	left, right := strings.Join(facts, factSep), strings.Join(activity, factSep)
	if width == 0 {
		return left + "   " + right
	}
	for len(facts) > 0 {
		if gap := width - lipgloss.Width(left) - lipgloss.Width(right); gap >= 2 {
			return left + strings.Repeat(" ", gap) + right
		}
		facts = facts[1:]
		left = strings.Join(facts, factSep)
	}
	return right
}

// statusFacts change slowly: sent and received in all, and window fullness, dropped last
func statusFacts(s status) []string {
	var facts []string
	if s.usage.TotalPrompt > 0 {
		facts = append(facts, styleDim.Render("↑")+tokCount(s.usage.TotalPrompt))
	}
	if s.usage.GenTok > 0 {
		facts = append(facts, styleDim.Render("↓")+tokCount(s.usage.GenTok))
	}
	if s.usage.CachedTotal > 0 {
		facts = append(facts, styleDim.Render("R")+tokCount(s.usage.CachedTotal))
	}
	if s.usage.PromptTok > 0 {
		facts = append(facts, styleDim.Render(fmt.Sprintf("cache %d%%", s.usage.CachedTok*100/s.usage.PromptTok)))
	}
	if s.usage.Acceptance > 0 {
		facts = append(facts, styleDim.Render(fmt.Sprintf("draft %d%%", int(s.usage.Acceptance*100+0.5))))
	}
	used := s.usage.EstTok
	if s.ctxSize > 0 {
		pct := used * 100 / s.ctxSize
		facts = append(facts, fullBar(pct)+" "+fullness(pct).Render(fmt.Sprintf("ctx %s/%s %d%%", tokCount(used), tokCount(s.ctxSize), pct)))
	} else {
		facts = append(facts, styleDim.Render(fmt.Sprintf("ctx %s", tokCount(used))))
	}
	return facts
}

// statusActivity is what is happening now: the running prompt and its clock, and the server's speed.
func statusActivity(s status) []string {
	var now []string
	if s.quitting {
		now = append(now, styleWarn.Render("ctrl+c again quits"))
	}
	if s.jobs > 0 {
		now = append(now, styleWorking.Render("● ")+styleDim.Render(plural(s.jobs, "job")))
	}
	switch {
	case s.flash != "" && s.flashBad:
		now = append(now, styleBad.Render(s.flash))
	case s.flash != "":
		now = append(now, styleOK.Render("✓ "+s.flash))
	}
	switch {
	case s.running:
		work := s.spinner + " " + duration(s.elapsed)
		if s.waiting > 0 {
			work += fmt.Sprintf(", %d waiting", s.waiting)
		}
		now = append(now, styleWorking.Render(work))
		if s.room != "" {
			now = append(now, styleDim.Render(s.room)) // the clock is long because of this, not because of the model
		}
		if s.readTotal > 0 && s.read < s.readTotal {
			now = append(now, styleDim.Render(fmt.Sprintf("reading %s/%s %d%%", tokCount(s.read), tokCount(s.readTotal),
				s.read*100/s.readTotal)))
		}
	case s.waiting > 0:
		now = append(now, fmt.Sprintf("%d waiting", s.waiting))
	case s.took > 0:
		now = append(now, styleOK.Render("✓ done in "+duration(s.took)))
		if s.room != "" {
			now = append(now, styleDim.Render(s.room))
		}
	}
	if s.prefill > 0 {
		now = append(now, styleDim.Render("↑ ")+rate(s.prefill, false))
	}
	if s.decode > 0 {
		now = append(now, styleDim.Render("↓ ")+rate(s.decode, s.estimated))
	}
	if s.keysHint {
		now = append(now, styleDim.Render("f1 keys"))
	}
	return now
}

// shortenHome writes a path under $HOME from ~, so the root and its branch fit beside the model.
func shortenHome(dir string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return dir
	}
	if dir == home {
		return "~"
	}
	sep := string(filepath.Separator)
	if !strings.HasPrefix(dir, home+sep) {
		return dir
	}
	return "~" + sep + strings.TrimPrefix(dir, home+sep)
}

// fullness colours how much of the window is used: green, then yellow, then red.
func fullness(pct int) lipgloss.Style {
	switch {
	case pct >= ctxBadPct:
		return styleBad
	case pct >= ctxWarnPct:
		return styleWarn
	}
	return styleOK
}

// barCells is how many cells the window's fullness is drawn in.
const barCells = 8

// fullBar draws how full the window is, ▰ for each part used and ▱ for each still free.
func fullBar(pct int) string {
	used := min(max((pct*barCells+50)/100, 0), barCells)
	return fullness(pct).Render(strings.Repeat("▰", used)) + styleBorder.Render(strings.Repeat("▱", barCells-used))
}

// tokCount writes a token count the way it is read at a glance: 900, 9.5k, 12k, 131k, 3.1M.
func tokCount(n int) string {
	switch {
	case n >= 10000000:
		return fmt.Sprintf("%dM", n/1000000)
	case n >= 1000000:
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	case n >= 10000:
		return fmt.Sprintf("%dk", n/1000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}

// status is what the footer reports right now.
func (m *model) status() status {
	s := status{root: m.root, branch: m.branch, model: m.agent.Model(), thinking: m.agent.ThinkingLevel(),
		usage: m.agent.Usage(), ctxSize: m.agent.CtxSize(), prefill: m.prefill,
		room: m.agent.RoomMade(), read: m.read, readTotal: m.readTotal,
		decode: m.decode, estimated: m.estimated, running: m.running, waiting: len(m.agent.Waiting()), took: m.took, spinner: m.spin.View(),
		keysHint: !m.showKeys, width: m.width, flash: m.flash, flashBad: m.flashBad, quitting: m.quitAsked}
	for _, job := range m.agent.Jobs() {
		if job.Active() {
			s.jobs++
		}
	}
	if m.running {
		s.elapsed = time.Since(m.started)
	}
	return s
}

// plural counts things in words: 1 job, 2 jobs
func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// rate is tokens per second; a measured one says ~, until the server's exact figure replaces it
func rate(perSecond float64, estimated bool) string {
	if estimated {
		return fmt.Sprintf("~%.0f tok/s", perSecond)
	}
	return fmt.Sprintf("%.0f tok/s", perSecond)
}

// flashFor is how long a passing word stays in the footer.
const flashFor = 2500 * time.Millisecond

// flashDoneMsg takes a passing word off the footer, unless a newer one replaced it.
type flashDoneMsg struct{ gen int }

// say puts a passing word in the footer and has it taken off again; a failure stays twice as long
func (m *model) say(word string, bad bool) tea.Cmd {
	m.flashGen++
	m.flash, m.flashBad = word, bad
	m.bottom = "" // the footer under the session says something new
	gen, wait := m.flashGen, flashFor
	if bad {
		wait *= 2
	}
	return tea.Tick(wait, func(time.Time) tea.Msg { return flashDoneMsg{gen: gen} })
}
