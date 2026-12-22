package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

// jobsModel is a session with the given commands started in the background
func jobsModel(t *testing.T, commands ...string) *model {
	t.Helper()
	jobs := tools.NewJobManager(t.TempDir(), t.TempDir())
	t.Cleanup(func() {
		if err := jobs.Close(); err != nil {
			t.Errorf("close jobs: %v", err)
		}
	})
	for _, command := range commands {
		if _, err := jobs.Start(command); err != nil {
			t.Fatal(err)
		}
	}
	m := newTestModel()
	m.agent = agent.New(nil, nil, "test-model", agent.Options{Jobs: jobs}, nil)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	return m
}

// lookUntil has the open screen look again until it shows what is wanted
func lookUntil(t *testing.T, m *model, want string) string {
	t.Helper()
	view := ""
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		m.Update(jobsTickMsg{gen: m.jobsGen})
		if view = stripCodes(m.render()); strings.Contains(view, want) {
			return view
		}
	}
	t.Fatalf("the screen never showed %q:\n%s", want, view)
	return ""
}

// a bare /jobs is a screen that follows the commands: what runs first, what each printed, how it ended
func TestJobsOpensALiveScreen(t *testing.T) {
	m := jobsModel(t, "echo built; exit 3", "printf 'a\\tb\\n'; sleep 60")
	if s := m.status(); s.jobs < 1 {
		t.Errorf("the footer counts %d running jobs", s.jobs)
	}
	m.running = true // it only reads, so a turn does not hold it
	m.input.SetValue("/jobs")
	if _, cmd := m.Update(enter); m.picker == nil || cmd == nil {
		t.Fatal("/jobs did not open a screen that looks again")
	}
	view := lookUntil(t, m, "FINISHED")
	if strings.Index(view, "RUNNING") > strings.Index(view, "FINISHED") {
		t.Errorf("what runs is not first:\n%s", view)
	}
	lookUntil(t, m, "a    b")
	m.Update(down)
	if view = stripCodes(m.render()); !strings.Contains(view, "exit 3") || !strings.Contains(view, "built") {
		t.Errorf("the finished job does not say how it ended:\n%s", view)
	}
	m.Update(enter)
	if s := m.picker.(*jobsScreen); !s.expanded {
		t.Error("enter did not open the log")
	}
}

// delete stops the job under the cursor, and leaves one that ended alone
func TestDeleteStopsAJob(t *testing.T) {
	m := jobsModel(t, "sleep 60")
	m.openJobs()
	m.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	lookUntil(t, m, "cancelled")
	m.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if view := stripCodes(m.render()); !strings.Contains(view, "already ended") {
		t.Errorf("stopping a job twice says nothing:\n%s", view)
	}
}

// a closed screen's timer stops, and so does one an earlier opening left behind
func TestTheJobsTimerStopsWithItsScreen(t *testing.T) {
	m := jobsModel(t, "true")
	m.openJobs()
	old := jobsTickMsg{gen: m.jobsGen}
	m.openJobs()
	if _, cmd := m.Update(old); cmd != nil {
		t.Error("an earlier opening's timer goes on")
	}
	if _, cmd := m.Update(jobsTickMsg{gen: m.jobsGen}); cmd == nil {
		t.Error("the open screen's own timer stopped")
	}
	m.Update(esc)
	if _, cmd := m.Update(jobsTickMsg{gen: m.jobsGen}); cmd != nil {
		t.Error("the timer goes on with no screen to look for")
	}
}
