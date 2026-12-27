package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func newTestJobManager(t *testing.T) *JobManager {
	t.Helper()
	manager := NewJobManager(t.TempDir(), t.TempDir())
	t.Cleanup(func() {
		if err := manager.Close(); err != nil {
			t.Errorf("close jobs: %v", err)
		}
	})
	return manager
}

func waitForJob(t *testing.T, manager *JobManager, id string) Job {
	t.Helper()
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := manager.Get(id)
		if !ok {
			t.Fatalf("job %s disappeared", id)
		}
		if job.State != JobRunning && job.State != JobCancelling {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	job, _ := manager.Get(id)
	t.Fatalf("job %s did not finish: %+v", id, job)
	return Job{}
}

func TestBackgroundJobWritesItsLogAndReportsSuccess(t *testing.T) {
	manager := newTestJobManager(t)
	root := manager.root
	t.Setenv("YKODE_JOB_SECRET", "must-not-leak")
	job, err := manager.Start(`printf 'pwd='; pwd; printf ' secret=%s\n' "$YKODE_JOB_SECRET"; printf 'err\n' >&2`)
	if err != nil {
		t.Fatal(err)
	}
	finished := waitForJob(t, manager, job.ID)
	if finished.State != JobSucceeded || finished.ExitCode != 0 {
		t.Fatalf("finished job = %+v, want success", finished)
	}
	log, err := manager.Log(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "pwd="+root) || !strings.Contains(log, "err") {
		t.Fatalf("log = %q, want working directory and stderr", log)
	}
	if strings.Contains(log, "must-not-leak") {
		t.Fatalf("job inherited a secret from ykode's environment: %q", log)
	}
	if filepath.Dir(finished.LogPath) == "" {
		t.Fatal("job did not name its log")
	}
}

func TestBackgroundJobReportsFailure(t *testing.T) {
	manager := newTestJobManager(t)
	job, err := manager.Start(`printf 'before failure\n'; exit 3`)
	if err != nil {
		t.Fatal(err)
	}
	finished := waitForJob(t, manager, job.ID)
	if finished.State != JobFailed || finished.ExitCode != 3 {
		t.Fatalf("finished job = %+v, want exit 3 failure", finished)
	}
	log, err := manager.Log(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "before failure") {
		t.Fatalf("log = %q, want command output", log)
	}
}

func TestBackgroundJobCancellationStopsTheProcessGroup(t *testing.T) {
	manager := newTestJobManager(t)
	job, err := manager.Start(`sleep 30 & wait`)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := manager.Cancel(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.State != JobCancelling {
		t.Fatalf("cancel state = %s, want cancelling", cancelled.State)
	}
	finished := waitForJob(t, manager, job.ID)
	if finished.State != JobCancelled {
		t.Fatalf("finished job = %+v, want cancelled", finished)
	}
}

func TestBackgroundJobCloseCancelsRunningJobs(t *testing.T) {
	manager := newTestJobManager(t)
	job, err := manager.Start(`sleep 30`)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	finished := waitForJob(t, manager, job.ID)
	if finished.State != JobCancelled {
		t.Fatalf("job after close = %+v, want cancelled", finished)
	}
	if _, err := manager.Start(`echo should-not-start`); err == nil {
		t.Fatal("a closed manager accepted a new job")
	}
}

func TestBackgroundJobKillsDetachedChildrenWhenOutputStaysOpen(t *testing.T) {
	manager := newTestJobManager(t)
	marker := filepath.Join(t.TempDir(), "process-group")
	job, err := manager.Start(fmt.Sprintf(`echo $$ > %s; sleep 30 &`, marker))
	if err != nil {
		t.Fatal(err)
	}
	var group int
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		raw, readErr := os.ReadFile(marker)
		if readErr == nil {
			group, err = strconv.Atoi(strings.TrimSpace(string(raw)))
			if err != nil {
				t.Fatalf("process group marker = %q: %v", raw, err)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if group == 0 {
		t.Fatal("the command did not write its process group")
	}
	finished := waitForJob(t, manager, job.ID)
	if finished.State != JobFailed {
		t.Fatalf("detached job state = %s, want failed", finished.State)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(-group, 0) != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("process group %d outlived job %s", group, job.ID)
}

func TestBackgroundJobLogIsBoundedAndNamesTheFullFile(t *testing.T) {
	manager := newTestJobManager(t)
	job, err := manager.Start(`seq 1 20000`)
	if err != nil {
		t.Fatal(err)
	}
	waitForJob(t, manager, job.ID)
	log, err := manager.Log(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) > maxJobLogBytes+256 {
		t.Fatalf("log returned %d bytes, want a bounded preview", len(log))
	}
	if !strings.Contains(log, "full log: "+job.LogPath) || !strings.Contains(log, "20000") {
		t.Fatalf("log preview = %q, want path and tail", log)
	}
	if _, err := os.Stat(job.LogPath); err != nil {
		t.Fatalf("full log is missing: %v", err)
	}
}

func TestBackgroundJobRejectsEmptyCommandsAndUnknownIDs(t *testing.T) {
	manager := newTestJobManager(t)
	if _, err := manager.Start("  "); err == nil {
		t.Fatal("empty command was accepted")
	}
	if _, err := manager.Cancel("missing"); err == nil {
		t.Fatal("unknown job was cancelled")
	}
	if _, err := manager.Log("missing"); err == nil {
		t.Fatal("unknown job log was read")
	}
}

func TestABackgroundJobGetsTheVariablesPassedOn(t *testing.T) {
	manager := newTestJobManager(t)
	manager.PassEnv = []string{"YKODE_TEST_PASSED"}
	t.Setenv("YKODE_TEST_PASSED", "yes")
	job, err := manager.Start(`echo "[$YKODE_TEST_PASSED]"`)
	if err != nil {
		t.Fatal(err)
	}
	waitForJob(t, manager, job.ID)
	if log, err := manager.Log(job.ID); err != nil || !strings.Contains(log, "[yes]") {
		t.Errorf("log = %q (%v)", log, err)
	}
}
