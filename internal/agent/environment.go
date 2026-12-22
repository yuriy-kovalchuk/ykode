package agent

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// withEnvironment ends a prompt with where the session runs, last so the fixed rules stay cached
func withEnvironment(prompt, root string, runs bool) string {
	if !runs { // with no exec_command the lines about where it starts and what shell it gets point at nothing
		return prompt + "\n<environment>\nproject root: " + root + "\nos: " + runtime.GOOS + "/" + runtime.GOARCH + "\n</environment>\n"
	}
	return prompt + "\n<environment>\nproject root: " + root +
		"\nworking directory: " + root + " (exec_command starts here, so a command needs no cd, and a relative path is from here)" +
		"\nos: " + runtime.GOOS + "/" + runtime.GOARCH +
		"\nshell for exec_command: sh\n</environment>\n"
}

// environmentNote is the date and git state as the tail of the ask, costing no cached prefix
func environmentNote(root string, now time.Time) string {
	state, _ := gitState(root)
	return "date: " + now.Format("2006-01-02") + "\ngit: " + state
}

// gitState is the branch and whether the tree has changes, asked in one command, not two
func gitState(root string) (state, branch string) {
	if root == "" {
		return "unknown", ""
	}
	head := make(chan string, 1)
	go func() { head <- GitBranch(root) }()
	changes, err := gitOut(root, "status", "--porcelain")
	branch = <-head
	switch {
	case errors.Is(err, context.DeadlineExceeded) && branch == "":
		return "unknown", ""
	case branch == "":
		return "not a git repository", ""
	case err != nil:
		return "branch " + branch + ", changes unknown (git status did not finish)", branch
	case changes != "":
		return "branch " + branch + ", uncommitted changes", branch
	}
	return "branch " + branch + ", clean", branch
}

// GitBranch is what HEAD points at, or "" with no repository; the screen asks it each turn
func GitBranch(root string) string {
	if root == "" {
		return ""
	}
	// symbolic-ref first: it also names the branch of a repository that has no commit yet
	branch, err := gitOut(root, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		branch, _ = gitOut(root, "rev-parse", "--abbrev-ref", "HEAD")
	}
	return branch
}

// gitOut runs one git command in root and returns its trimmed output, or why there is none
func gitOut(root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
