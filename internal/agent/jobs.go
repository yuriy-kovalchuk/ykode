package agent

import (
	"errors"
	"fmt"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/tools"
)

const jobsUsage = "usage: /jobs [start COMMAND | logs ID | cancel ID]"

var errNoJobs = errors.New("background jobs are not configured")

func (a *Agent) jobsCommand(arg string) (string, error) {
	if a.opts.Jobs == nil {
		return "", errNoJobs
	}
	action, rest, _ := strings.Cut(strings.TrimSpace(arg), " ")
	switch action {
	case "":
		return formatJobs(a.opts.Jobs.List()), nil
	case "start":
		if strings.TrimSpace(rest) == "" {
			return "", errors.New(jobsUsage)
		}
		job, err := a.opts.Jobs.Start(rest)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("started %s: %s\nlog: %s\n", job.ID, job.Command, job.LogPath), nil
	case "logs":
		id := strings.TrimSpace(rest)
		if id == "" {
			return "", errors.New(jobsUsage)
		}
		job, ok := a.opts.Jobs.Get(id)
		if !ok {
			return "", fmt.Errorf("unknown background job %q", id)
		}
		log, err := a.opts.Jobs.Log(id)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("job %s: %s\nlog: %s\n%s", job.ID, job.State, job.LogPath, log), nil
	case "cancel":
		id := strings.TrimSpace(rest)
		if id == "" {
			return "", errors.New(jobsUsage)
		}
		job, err := a.opts.Jobs.Cancel(id)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("job %s: %s\n", job.ID, job.State), nil
	default:
		return "", errors.New(jobsUsage)
	}
}

// Jobs are this invocation's background commands in start order, for a screen that shows them.
func (a *Agent) Jobs() []tools.Job {
	if a.opts.Jobs == nil {
		return nil
	}
	return a.opts.Jobs.List()
}

// JobLog is the end of what one background command printed.
func (a *Agent) JobLog(id string) (string, error) {
	if a.opts.Jobs == nil {
		return "", errNoJobs
	}
	return a.opts.Jobs.Log(id)
}

// CancelJob asks one background command to stop.
func (a *Agent) CancelJob(id string) error {
	if a.opts.Jobs == nil {
		return errNoJobs
	}
	_, err := a.opts.Jobs.Cancel(id)
	return err
}

func formatJobs(list []tools.Job) string {
	if len(list) == 0 {
		return "no background jobs\n"
	}
	var out strings.Builder
	out.WriteString("background jobs:\n")
	for _, job := range list {
		fmt.Fprintf(&out, "%s  %s  %s", job.ID, job.State, job.Command)
		if job.ExitCode >= 0 {
			fmt.Fprintf(&out, "  exit %d", job.ExitCode)
		}
		if job.Err != "" {
			fmt.Fprintf(&out, "  %s", job.Err)
		}
		out.WriteByte('\n')
	}
	return out.String()
}

// Close stops the invocation's background jobs without touching the conversation.
func (a *Agent) Close() error {
	if a.opts.Jobs == nil {
		return nil
	}
	return a.opts.Jobs.Close()
}
