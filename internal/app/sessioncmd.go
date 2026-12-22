package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/home"
	"github.com/yuriy-kovalchuk/ykode/internal/session"
)

const sessionUsage = `usage:
  ykode sessions search [--json] QUERY
  ykode sessions branch [--json] SESSION_ID INDEX
  ykode sessions export [--output FILE] [SESSION_ID]
`

const sessionSnippetLimit = 160

type sessionOptions struct {
	json   bool
	output string
	help   bool
	args   []string
}

func runSessionCommand(args []string, out, log io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ykode sessions search|branch|export")
	}
	if args[0] == "-h" || args[0] == "--help" {
		return printSessionUsage(out)
	}
	opts, err := parseSessionOptions(args[1:])
	if err != nil {
		return err
	}
	if opts.help {
		return printSessionUsage(out)
	}
	dir := filepath.Join(home.Dir(), "sessions")
	switch args[0] {
	case "search":
		return runSessionSearch(dir, opts, out, log)
	case "branch":
		return runSessionBranch(dir, opts, out)
	case "export":
		return runSessionExport(dir, opts, out, log)
	default:
		return fmt.Errorf("unknown sessions command %q", args[0])
	}
}

func parseSessionOptions(args []string) (sessionOptions, error) {
	var opts sessionOptions
	positional := true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if positional && arg == "--" {
			positional = false
			continue
		}
		if positional {
			switch {
			case arg == "-h" || arg == "--help":
				opts.help = true
				continue
			case arg == "--json":
				opts.json = true
				continue
			case arg == "--output":
				if i+1 == len(args) {
					return opts, fmt.Errorf("--output needs a file")
				}
				i++
				opts.output = args[i]
				if opts.output == "" {
					return opts, fmt.Errorf("--output needs a file")
				}
				continue
			case strings.HasPrefix(arg, "--output="):
				opts.output = strings.TrimPrefix(arg, "--output=")
				if opts.output == "" {
					return opts, fmt.Errorf("--output needs a file")
				}
				continue
			case strings.HasPrefix(arg, "-"):
				return opts, fmt.Errorf("unknown sessions option %q", arg)
			}
		}
		opts.args = append(opts.args, arg)
	}
	return opts, nil
}

func runSessionSearch(dir string, opts sessionOptions, out, log io.Writer) error {
	if len(opts.args) != 1 {
		return fmt.Errorf("usage: ykode sessions search [--json] QUERY")
	}
	if opts.output != "" {
		return fmt.Errorf("search does not accept --output")
	}
	matches, skipped, err := session.Search(dir, opts.args[0])
	if err != nil {
		return err
	}
	saySkipped(log, skipped)
	if opts.json {
		return writeSessionJSON(out, matches)
	}
	if len(matches) == 0 {
		_, err := fmt.Fprintln(out, "no matches")
		return err
	}
	for _, match := range matches {
		if _, err := fmt.Fprintf(out, "%s\t%d\t%s\t%s\n", match.SessionID, match.Message, match.Role, sessionSnippet(match.Text)); err != nil {
			return err
		}
	}
	return nil
}

func runSessionBranch(dir string, opts sessionOptions, out io.Writer) error {
	if len(opts.args) != 2 {
		return fmt.Errorf("usage: ykode sessions branch [--json] SESSION_ID INDEX")
	}
	if opts.output != "" {
		return fmt.Errorf("branch does not accept --output")
	}
	index, err := strconv.Atoi(opts.args[1])
	if err != nil {
		return fmt.Errorf("invalid branch index %q", opts.args[1])
	}
	result, err := session.Branch(dir, opts.args[0], index)
	if err != nil {
		return err
	}
	if opts.json {
		return writeSessionJSON(out, result)
	}
	_, err = fmt.Fprintf(out, "branch %s from %s at %d (%d messages)\n", result.SessionID, result.SourceID, result.Index, result.Index)
	return err
}

func runSessionExport(dir string, opts sessionOptions, out, log io.Writer) error {
	if len(opts.args) > 1 {
		return fmt.Errorf("usage: ykode sessions export [--output FILE] [SESSION_ID]")
	}
	if err := checkExportDestination(dir, opts.output); err != nil {
		return err
	}
	var value any
	if len(opts.args) == 0 {
		documents, skipped, err := session.ExportAll(dir)
		if err != nil {
			return err
		}
		saySkipped(log, skipped)
		value = documents
	} else {
		document, err := session.Export(dir, opts.args[0])
		if err != nil {
			return err
		}
		value = document
	}
	return writeSessionExport(out, opts.output, value)
}

// saySkipped names the conversations that could not be read, on the stream a script does not parse
func saySkipped(log io.Writer, skipped []error) {
	for _, why := range skipped {
		_, _ = fmt.Fprintln(log, "ykode: skipped", why) // a warning that cannot be written changes no result
	}
}

func checkExportDestination(dir, path string) error {
	if path == "" || path == "-" {
		return nil
	}
	output, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve export path: %w", err)
	}
	ids, err := session.List(dir)
	if err != nil {
		return err
	}
	info, statErr := os.Stat(output)
	if statErr != nil && !os.IsNotExist(statErr) {
		return fmt.Errorf("inspect export %s: %w", path, statErr)
	}
	for _, id := range ids {
		saved, err := filepath.Abs(filepath.Join(dir, id+".jsonl"))
		if err != nil {
			return fmt.Errorf("resolve saved conversation: %w", err)
		}
		if output == saved {
			return fmt.Errorf("refusing to overwrite saved conversation %s", id)
		}
		if statErr == nil {
			savedInfo, err := os.Stat(saved)
			if err == nil && os.SameFile(info, savedInfo) {
				return fmt.Errorf("refusing to overwrite saved conversation %s", id)
			}
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("inspect saved conversation %s: %w", id, err)
			}
		}
	}
	return nil
}

func sessionSnippet(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= sessionSnippetLimit {
		return text
	}
	return string(runes[:sessionSnippetLimit]) + "…"
}

func printSessionUsage(out io.Writer) error {
	_, err := fmt.Fprint(out, sessionUsage)
	return err
}

func writeSessionJSON(out io.Writer, value any) error {
	if err := json.NewEncoder(out).Encode(value); err != nil {
		return fmt.Errorf("write session JSON: %w", err)
	}
	return nil
}

// writeSessionExport writes beside the destination and renames: a link put there meanwhile is replaced, not followed
func writeSessionExport(out io.Writer, path string, value any) error {
	if path == "" || path == "-" {
		return writeSessionJSON(out, value)
	}
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return exportToDevice(path, value)
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".ykode-export-*") // made 0600
	if err != nil {
		return fmt.Errorf("open export %s: %w", path, err)
	}
	defer func() { _ = os.Remove(file.Name()) }() // gone already once it was renamed
	err = json.NewEncoder(file).Encode(value)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write export %s: %w", path, err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("write export %s: %w", path, err)
	}
	return nil
}

// exportToDevice writes to a pipe or a terminal, which a rename would replace with a file
func exportToDevice(path string, value any) error {
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open export %s: %w", path, err)
	}
	err = json.NewEncoder(file).Encode(value)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write export %s: %w", path, err)
	}
	return nil
}
