package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	defaultExecTimeout = 60 * time.Second
	maxExecTimeout     = 10 * time.Minute
	// the head is short because build and test failures live at the end of the output
	budgetSlackDiv = 4 // the head is a quarter of the budget
	// spillPrefix names the temp directories that hold a cut command's full log.
	spillPrefix = "ykode-exec-"
	// waitDelay bounds the wait when a command exits but leaves its output pipes open
	waitDelay = 5 * time.Second
)

// commandEnv is the short environment a command starts with, plus the variables the user passes on
func commandEnv(pass []string) []string {
	keys := append([]string{"PATH", "HOME", "TERM", "LANG"}, pass...)
	env := make([]string, 0, len(keys))
	for i, key := range keys {
		if v := os.Getenv(key); v != "" && !slices.Contains(keys[:i], key) {
			env = append(env, key+"="+v)
		}
	}
	return env
}

// Exec runs sh -c in the project root: confined by the working directory, not by the file tools' rules.
type Exec struct {
	dir      string
	Timeout  time.Duration // kill after this when the model does not ask; 0 means defaultExecTimeout
	LogDir   string        // where a cut command's full output is saved; empty means os.TempDir()
	PassEnv  []string      // variables handed to the command beside the usual ones
	MaxBytes int           // bytes the result may use; 0 means defaultResultBytes
}

func (t Exec) timeout() time.Duration {
	if t.Timeout > 0 {
		return t.Timeout
	}
	return defaultExecTimeout
}

func NewExec(dir string) *Exec { return &Exec{dir: dir} }

// logDir is where cut command output lands, created on demand.
func (t Exec) logDir() string {
	base := t.LogDir
	if base == "" {
		base = os.TempDir()
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return os.TempDir()
	}
	return base
}

func (Exec) Name() string { return "exec_command" }
func (Exec) Class() Class { return ClassRuns }

func (Exec) Description() string {
	return "Run a shell command (sh -c on " + runtime.GOOS + ") in the project root; returns the output and exit code. A cut output names the file with the full log. " +
		"Filter in the command itself (grep, awk, a short script) so only what answers the question comes back."
}

func (Exec) Schema() json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
	  "type": "object",
	  "properties": {
	    "command": {"type": "string"},
	    "timeout": {"type": "integer", "description": "seconds (default %d, max %d)"}
	  },
	  "required": ["command"]
	}`, int(defaultExecTimeout.Seconds()), int(maxExecTimeout.Seconds())))
}

func (t *Exec) Run(ctx context.Context, args json.RawMessage) (string, error) {
	var in struct {
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Command) == "" {
		return "", fmt.Errorf("exec_command: command is empty")
	}
	timeout, capped := execTimeout(in.Timeout, t.timeout())
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	argv := []string{"sh", "-c", in.Command}
	cmd := groupCommand(runCtx, argv[0], argv[1:]...)
	cmd.Dir = t.dir
	cmd.Env = commandEnv(t.PassEnv)
	// the output arrives through a window: the model sees a part of it, the log gets all of it
	window := newOutWindow(t.aim(), t.logDir())
	cmd.Stdout, cmd.Stderr = window, window
	err := cmd.Run()
	window.close()
	result := t.fit(window)
	if err == nil {
		if strings.TrimSpace(result) == "" {
			return "exit 0, no output: the command succeeded", nil // silence reads as "unknown" and invites a re-run
		}
		return result, nil
	}
	// a non-zero exit is a normal result: the model needs the command's own output to fix it
	switch {
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		result += fmt.Sprintf("\n[command killed after its %s timeout; pass a larger timeout if this is expected work]", timeout)
	case runCtx.Err() != nil:
		result += "\n[cancelled]"
	case errors.Is(err, exec.ErrWaitDelay):
		result += "\n[the command exited, but something it started is still running and holds its output: nothing it writes from here on is shown; to leave a process running, send its output to a file]"
	default:
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return "", toolError(t.Name(), in.Command, err)
		}
		result += fmt.Sprintf("\n[exit status %d]", exitErr.ExitCode())
	}
	if capped {
		result += fmt.Sprintf("\n[timeout was capped at %s]", maxExecTimeout)
	}
	return result, nil
}

// execTimeout clamps the model's request into a sane range.
func execTimeout(seconds int, def time.Duration) (time.Duration, bool) {
	if seconds <= 0 {
		return def, false
	}
	if seconds > int(maxExecTimeout.Seconds()) {
		return maxExecTimeout, true
	}
	return time.Duration(seconds) * time.Second, false
}

// groupCommand runs the command in its own process group so cancelling kills its children too
func groupCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = waitDelay
	cmd.SysProcAttr = groupAttributes()
	cmd.Cancel = func() error { return killGroup(cmd) }
	return cmd
}

// groupAttributes puts the command in its own group; ykode is unix-only, so this is written once
func groupAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// killGroup takes the group down: the minus says the group, SIGKILL for a child that will not stop
func killGroup(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// fit is what the model sees of output: its head, most of its tail, and where the whole was written
func (t *Exec) fit(w *outWindow) string {
	if w.total <= w.goal {
		return cleanOutput(string(w.head) + string(w.tail))
	}
	head, tail := cleanOutput(headText(w.head)), cleanOutput(tailText(w.tail))
	var b strings.Builder
	b.WriteString(head)
	fmt.Fprintf(&b, "\n\n[... %d of %d bytes omitted ...", w.total-len(w.head)-len(w.tail), w.total)
	if w.why != nil {
		fmt.Fprintf(&b, " (could not save the full output: %v]", w.why)
	} else {
		fmt.Fprintf(&b, " full output: %s (read it with exec_command, e.g. sed -n '1,80p' FILE)]", w.path)
	}
	b.WriteString("\n\n")
	b.WriteString(tail)
	return b.String()
}

// aim is this command's byte ceiling: the same arithmetic as the file tools, in resultCap
func (t Exec) aim() int { return resultCap(t.MaxBytes) }

// PruneSpillLogs deletes command logs older than maxAge, passing over one it cannot remove
func PruneSpillLogs(dir string, maxAge time.Duration) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil // a first run has nothing to clean
	}
	if err != nil {
		return 0, fmt.Errorf("clean old files in %s: %w", dir, err)
	}
	removed, skipped := 0, 0
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), spillPrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			skipped++
			continue
		}
		if time.Since(info.ModTime()) < maxAge {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			skipped++
			continue
		}
		removed++
	}
	if skipped > 0 {
		return removed, fmt.Errorf("%d old log folder(s) in %s could not be read or removed", skipped, dir)
	}
	return removed, nil
}
