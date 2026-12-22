package agent

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

func newJobsAgent(t *testing.T) *Agent {
	t.Helper()
	manager := tools.NewJobManager(t.TempDir(), t.TempDir())
	a := New(nil, nil, "m", Options{Root: t.TempDir(), Jobs: manager}, nil)
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Errorf("close agent jobs: %v", err)
		}
	})
	return a
}

func waitForAgentJob(t *testing.T, a *Agent, id string) tools.Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := a.opts.Jobs.Get(id)
		if !ok {
			t.Fatalf("job %s disappeared", id)
		}
		if job.State != tools.JobRunning && job.State != tools.JobCancelling {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", id)
	return tools.Job{}
}

func TestJobsCommandStartsListsAndReadsLogs(t *testing.T) {
	a := newJobsAgent(t)
	text, quit, err := a.Command(context.Background(), "/jobs")
	if err != nil || quit || !strings.Contains(text, "no background jobs") {
		t.Fatalf("/jobs = %q, quit=%v, err=%v", text, quit, err)
	}
	text, _, err = a.Command(context.Background(), "/jobs start printf 'hello\\n'")
	if err != nil || !strings.Contains(text, "started j1") || !strings.Contains(text, "log:") {
		t.Fatalf("/jobs start = %q, err=%v", text, err)
	}
	job := waitForAgentJob(t, a, "j1")
	text, _, err = a.Command(context.Background(), "/jobs")
	if err != nil || !strings.Contains(text, "j1") || !strings.Contains(text, string(tools.JobSucceeded)) {
		t.Fatalf("/jobs list = %q, err=%v", text, err)
	}
	text, _, err = a.Command(context.Background(), "/jobs logs "+job.ID)
	if err != nil || !strings.Contains(text, "hello") || !strings.Contains(text, job.LogPath) {
		t.Fatalf("/jobs logs = %q, err=%v", text, err)
	}
}

func TestJobsCommandCancelsAJob(t *testing.T) {
	a := newJobsAgent(t)
	if _, _, err := a.Command(context.Background(), "/jobs start sleep 30"); err != nil {
		t.Fatal(err)
	}
	text, _, err := a.Command(context.Background(), "/jobs cancel j1")
	if err != nil || !strings.Contains(text, string(tools.JobCancelling)) {
		t.Fatalf("/jobs cancel = %q, err=%v", text, err)
	}
	if job := waitForAgentJob(t, a, "j1"); job.State != tools.JobCancelled {
		t.Fatalf("job state = %s, want cancelled", job.State)
	}
}

func TestJobsCommandRejectsBadInput(t *testing.T) {
	a := newJobsAgent(t)
	for _, line := range []string{"/jobs start", "/jobs logs", "/jobs cancel", "/jobs unknown"} {
		if _, _, err := a.Command(context.Background(), line); err == nil {
			t.Errorf("%s accepted invalid input", line)
		}
	}
	if _, _, err := a.Command(context.Background(), "/jobs logs missing"); err == nil {
		t.Error("unknown job log was accepted")
	}
}

func TestJobsCommandIsSafeDuringATurn(t *testing.T) {
	for _, line := range []string{"/jobs", "/jobs start echo hello", "/jobs logs j1", "/jobs cancel j1"} {
		if !CommandIsSafeDuringATurn(line) {
			t.Errorf("%s waits for a turn despite using independent job state", line)
		}
	}
}

func TestJobsCommandDoesNotChangeHistoryOrToolSpecs(t *testing.T) {
	a := newJobsAgent(t)
	beforeHistory := append([]llm.Message(nil), a.history...)
	beforeSpecs := a.Specs()
	if _, _, err := a.Command(context.Background(), "/jobs start printf 'outside the conversation\\n'"); err != nil {
		t.Fatal(err)
	}
	waitForAgentJob(t, a, "j1")
	if _, _, err := a.Command(context.Background(), "/jobs logs j1"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(beforeHistory, a.history) {
		t.Fatal("a background job changed the conversation history")
	}
	if !reflect.DeepEqual(beforeSpecs, a.Specs()) {
		t.Fatal("a background job changed the model tool list")
	}
}

func TestJobsCommandRequiresConfiguration(t *testing.T) {
	a := New(nil, nil, "m", Options{}, nil)
	if _, _, err := a.Command(context.Background(), "/jobs"); err == nil {
		t.Fatal("an unconfigured agent accepted /jobs")
	}
}
