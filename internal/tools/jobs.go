package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	maxJobLogBytes  = 64 * 1024
	jobCloseTimeout = waitDelay + time.Second // let exec finish its own pipe wait before reporting a shutdown timeout
)

// JobState is the lifecycle of one background command.
type JobState string

const (
	JobRunning    JobState = "running"
	JobCancelling JobState = "cancelling"
	JobSucceeded  JobState = "succeeded"
	JobFailed     JobState = "failed"
	JobCancelled  JobState = "cancelled"
)

// Job is a snapshot of a background command; callers cannot mutate the manager's state through it.
type Job struct {
	ID         string
	Command    string
	State      JobState
	LogPath    string
	StartedAt  time.Time
	FinishedAt time.Time
	ExitCode   int
	Err        string
}

type jobRecord struct {
	job             Job
	cmd             *exec.Cmd
	cancel          context.CancelFunc
	done            chan struct{}
	cancelRequested bool
}

type jobLogWriter struct {
	file *os.File
}

func (w *jobLogWriter) Write(p []byte) (int, error) {
	return w.file.Write(p)
}

// JobManager owns background commands for one ykode invocation.
type JobManager struct {
	PassEnv []string // variables handed to every job, set before the first one starts

	mu      sync.Mutex
	root    string
	logDir  string
	jobDir  string
	nextID  int
	records map[string]*jobRecord
	order   []*jobRecord
	closed  bool
}

// NewJobManager creates an empty manager; log files are made on the first start.
func NewJobManager(root, logDir string) *JobManager {
	if logDir == "" {
		logDir = os.TempDir()
	}
	return &JobManager{root: root, logDir: logDir, records: make(map[string]*jobRecord)}
}

// Start runs a shell command without waiting for it and returns its job snapshot.
func (m *JobManager) Start(command string) (Job, error) {
	if strings.TrimSpace(command) == "" {
		return Job{}, errors.New("background command is empty")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Job{}, errors.New("background jobs are closed")
	}
	if err := os.MkdirAll(m.logDir, 0o700); err != nil {
		return Job{}, fmt.Errorf("create background job log directory: %w", err)
	}
	if m.jobDir == "" {
		dir, err := os.MkdirTemp(m.logDir, spillPrefix)
		if err != nil {
			return Job{}, fmt.Errorf("create background job log directory: %w", err)
		}
		m.jobDir = dir
	}
	m.nextID++
	id := fmt.Sprintf("j%d", m.nextID)
	path := filepath.Join(m.jobDir, id+".log")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Job{}, fmt.Errorf("create log for background job %s: %w", id, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := groupCommand(ctx, "sh", "-c", command)
	cmd.Dir = m.root
	cmd.Env = commandEnv(m.PassEnv)
	writer := &jobLogWriter{file: file}
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		cancel()
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return Job{}, fmt.Errorf("start background job %s: %w", id, err)
	}
	record := &jobRecord{
		job: Job{
			ID:        id,
			Command:   command,
			State:     JobRunning,
			LogPath:   path,
			StartedAt: time.Now(),
			ExitCode:  -1,
		},
		cmd:    cmd,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	m.records[id] = record
	m.order = append(m.order, record)
	go m.wait(record, file)
	return record.job, nil
}

// List returns job snapshots in start order.
func (m *JobManager) List() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]Job, 0, len(m.order))
	for _, record := range m.order {
		result = append(result, record.job)
	}
	return result
}

// Get returns one job snapshot.
func (m *JobManager) Get(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.records[id]
	if !ok {
		return Job{}, false
	}
	return record.job, true
}

// Cancel asks a running job's process group to stop; finished jobs are left alone.
func (m *JobManager) Cancel(id string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.records[id]
	if !ok {
		return Job{}, fmt.Errorf("unknown background job %q", id)
	}
	if record.job.State == JobRunning || record.job.State == JobCancelling {
		cancelJob(record)
	}
	return record.job, nil
}

// Log returns the cleaned log, showing at most the last 64 KiB for a large file.
func (m *JobManager) Log(id string) (text string, err error) {
	m.mu.Lock()
	record, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return "", fmt.Errorf("unknown background job %q", id)
	}
	path := record.job.LogPath
	m.mu.Unlock()
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open log for background job %s: %w", id, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			text = ""
			err = fmt.Errorf("close log for background job %s: %w", id, closeErr)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("stat log for background job %s: %w", id, err)
	}
	prefix := ""
	if info.Size() > maxJobLogBytes {
		if _, err := file.Seek(-maxJobLogBytes, io.SeekEnd); err != nil {
			return "", fmt.Errorf("seek log for background job %s: %w", id, err)
		}
		prefix = fmt.Sprintf("[... showing the last %d bytes; full log: %s]\n", maxJobLogBytes, path)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxJobLogBytes))
	if err != nil {
		return "", fmt.Errorf("read log for background job %s: %w", id, err)
	}
	return prefix + cleanOutput(string(data)), nil
}

type jobWait struct {
	id   string
	done <-chan struct{}
}

// Close prevents new jobs, cancels running ones, and waits for their processes to exit.
func (m *JobManager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	waits := make([]jobWait, 0, len(m.order))
	for _, record := range m.order {
		if record.job.State == JobRunning || record.job.State == JobCancelling {
			cancelJob(record)
		}
		waits = append(waits, jobWait{id: record.job.ID, done: record.done})
	}
	m.mu.Unlock()
	if len(waits) == 0 {
		return nil
	}
	timer := time.NewTimer(jobCloseTimeout)
	defer timer.Stop()
	var errs []error
	for _, wait := range waits {
		select {
		case <-wait.done:
		case <-timer.C:
			errs = append(errs, fmt.Errorf("background job %s did not stop after cancellation", wait.id))
		}
	}
	return errors.Join(errs...)
}

func cancelJob(record *jobRecord) {
	record.job.State = JobCancelling
	record.cancelRequested = true
	record.cancel()
	if record.cmd.Process == nil {
		return
	}
	if err := killGroup(record.cmd); err != nil && !errors.Is(err, syscall.ESRCH) && record.job.Err == "" {
		record.job.Err = "cancel process group: " + err.Error()
	}
}

func (m *JobManager) wait(record *jobRecord, file *os.File) {
	waitErr := record.cmd.Wait()
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		if killErr := killGroup(record.cmd); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
			waitErr = errors.Join(waitErr, killErr)
		}
	}
	closeErr := file.Close()
	m.mu.Lock()
	defer m.mu.Unlock()
	record.job.FinishedAt = time.Now()
	switch {
	case waitErr == nil:
		record.job.State = JobSucceeded
		record.job.ExitCode = 0
	case record.cancelRequested:
		record.job.State = JobCancelled
	default:
		record.job.State = JobFailed
		record.job.Err = waitErr.Error()
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		record.job.ExitCode = exitErr.ExitCode()
	}
	if closeErr != nil {
		if record.job.Err != "" {
			record.job.Err += "; "
		}
		record.job.Err += "close log: " + closeErr.Error()
	}
	close(record.done)
}

// Active says a job's command has not ended yet.
func (j Job) Active() bool { return j.State == JobRunning || j.State == JobCancelling }

// Ran is how long a job has run by now, or how long it took once it ended.
func (j Job) Ran(now time.Time) time.Duration {
	if !j.FinishedAt.IsZero() {
		now = j.FinishedAt
	}
	return now.Sub(j.StartedAt)
}
