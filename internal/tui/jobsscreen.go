package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// jobsScreen is a bare /jobs: the background commands as they run, and what each one printed
type jobsScreen struct {
	chooser
	agent *agent.Agent
	jobs  []tools.Job
	now   time.Time
	logs  jobLog // the log under the cursor, as last read
	gen   int    // which opening of the screen its timer belongs to
}

type jobLog struct {
	id, text string
}

// jobsLook is how often the open screen looks at the jobs again
const jobsLook = time.Second

// jobsTickMsg is the open screen looking again
type jobsTickMsg struct{ gen int }

// openJobs lists the background commands; false says there is none to list
func (m *model) openJobs() (tea.Cmd, bool) {
	if len(m.agent.Jobs()) == 0 {
		return nil, false
	}
	m.jobsGen++
	s := &jobsScreen{agent: m.agent, gen: m.jobsGen, chooser: newChooser("jobs", "background commands",
		"type to narrow · ↑/↓ moves · tab reads the log · delete stops it · esc closes")}
	s.readHint = "↑/↓ scrolls · ←/→ another one · delete stops it · esc goes back"
	s.read, s.roomy, s.follow = s.log, true, true
	s.look()
	m.picker = s
	return s.tick(), true
}

func (s *jobsScreen) tick() tea.Cmd {
	gen := s.gen
	return tea.Tick(jobsLook, func(time.Time) tea.Msg { return jobsTickMsg{gen: gen} })
}

// look reads the jobs again, running ones first and the newest of each on top
func (s *jobsScreen) look() {
	s.jobs, s.now = s.agent.Jobs(), time.Now()
	slices.SortStableFunc(s.jobs, func(a, b tools.Job) int {
		if a.Active() != b.Active() {
			if a.Active() {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.StartedAt.UnixNano(), a.StartedAt.UnixNano())
	})
	rows := make([]listRow, len(s.jobs))
	for i, job := range s.jobs {
		group := "finished"
		if job.Active() {
			group = "running"
		}
		rows[i] = listRow{id: job.ID, mark: jobMark(job), lead: padTo(duration(job.Ran(s.now)), 7),
			text: job.Command, hay: job.Command + " " + string(job.State), group: group}
	}
	s.reload(rows)
	s.readLog()
}

// readLog keeps the log of the job under the cursor, or why it cannot be read
func (s *jobsScreen) readLog() {
	id := s.shown()
	if id == "" {
		s.logs = jobLog{}
		return
	}
	text, err := s.agent.JobLog(id)
	if err != nil {
		text = err.Error()
	}
	s.logs = jobLog{id: id, text: strings.ReplaceAll(strings.TrimRight(text, "\n"), "\t", "    ")}
}

// jobMark is a job's state in one cell
func jobMark(job tools.Job) string {
	switch job.State {
	case tools.JobRunning:
		return styleWorking.Render("●")
	case tools.JobSucceeded:
		return styleOK.Render("✓")
	case tools.JobFailed:
		return styleBad.Render("✗")
	}
	return styleWarn.Render("■")
}

func (s *jobsScreen) job(id string) (tools.Job, bool) {
	for _, job := range s.jobs {
		if job.ID == id {
			return job, true
		}
	}
	return tools.Job{}, false
}

// detail is a job's facts and the end of what it printed
func (s *jobsScreen) detail(id string) []string {
	job, ok := s.job(id)
	if !ok {
		return nil
	}
	state := fmt.Sprintf("%s · %s · started %s", job.ID, job.State, clock(job.StartedAt))
	if job.ExitCode >= 0 {
		state += fmt.Sprintf(" · exit %d", job.ExitCode)
	}
	lines := []string{}
	for _, row := range wrap(job.Command, s.inner) {
		lines = append(lines, styleAccent.Render(row))
	}
	lines = lines[:min(len(lines), 3)] // a script typed on one line does not push its own log away
	lines = append(lines, jobMark(job)+" "+styleDim.Render(state), styleDim.Render(cutToWidth(shortenHome(job.LogPath), s.inner)))
	if job.Err != "" {
		lines = append(lines, styleBad.Render(screenRow(job.Err, s.inner)))
	}
	if room := s.room - len(lines) - 1; room > 0 {
		out := s.log(id, s.inner)
		lines = append(append(lines, ""), out[max(len(out)-room, 0):]...)
	}
	return lines
}

// log is what a job printed, wrapped to width
func (s *jobsScreen) log(id string, width int) []string {
	if s.logs.id != id || s.logs.text == "" {
		return []string{styleDim.Render("nothing printed yet")}
	}
	return wrapKept(s.logs.text, width)
}

func (s *jobsScreen) keys(msg tea.Msg) (tea.Cmd, overlayNext, bool) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "delete" {
		s.stop()
		return nil, stayOpen, true
	}
	before := s.shown()
	cmd, next, taken := s.chooser.keys(msg, func(string) (tea.Cmd, overlayNext) {
		s.open() // choosing a job is reading it
		return nil, stayOpen
	})
	if s.shown() != before {
		s.readLog()
	}
	return cmd, next, taken
}

// stop cancels the job under the cursor; one that has ended is left as it is
func (s *jobsScreen) stop() {
	job, ok := s.job(s.shown())
	switch {
	case !ok:
		return
	case !job.Active():
		s.note = job.ID + " has already ended"
		return
	}
	if err := s.agent.CancelJob(job.ID); err != nil {
		s.note = err.Error()
		return
	}
	s.look()
	s.note = "stopping " + job.ID
}

func (s *jobsScreen) view(width, height int) string { return s.chooser.view(width, height, s.detail) }

// jobsTick looks again while the screen that asked is still open
func (m *model) jobsTick(msg jobsTickMsg) tea.Cmd {
	s, open := m.picker.(*jobsScreen)
	if !open || s.gen != msg.gen {
		return nil
	}
	s.look()
	return s.tick()
}
