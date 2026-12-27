package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// firstAskChars is how much of an ask a listing shows before saying there is more.
const firstAskChars = 70

// Conversation is one saved session as a listing shows it: enough to pick it out by what it was about
type Conversation struct {
	ID       string
	Used     time.Time
	Messages int
	Root     string
	First    string
}

// Describe summarises the saved conversations, newest first, skipping ones with nothing to resume
func Describe(dir string, limit int) ([]Conversation, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names))) // the ids are stamped with the run time
	if limit > 0 && len(names) > limit {
		names = names[:limit]
	}
	list := make([]Conversation, 0, len(names))
	for _, name := range names {
		c, err := describe(name)
		if err != nil || c.Messages == 0 {
			continue
		}
		list = append(list, c)
	}
	return list, nil
}

// Newest is the conversation of this project used last, and why any newer one was passed over
func Newest(dir, root string) (id string, skipped []error, err error) {
	ids, err := List(dir)
	if err != nil {
		return "", nil, err
	}
	used := make(map[string]time.Time, len(ids))
	for _, id := range ids {
		if info, err := os.Stat(filepath.Join(dir, id+".jsonl")); err == nil {
			used[id] = info.ModTime()
		}
	}
	// stable, so two written at the same moment keep the newer id first
	sort.SliceStable(ids, func(i, j int) bool { return used[ids[i]].After(used[ids[j]]) })
	for _, id := range ids {
		saved, err := LoadAll(filepath.Join(dir, id+".jsonl"), "")
		switch {
		case err != nil:
			skipped = append(skipped, err)
		case len(saved.Messages) == 0, saved.Root != "" && saved.Root != root:
		default:
			return id, skipped, nil
		}
	}
	return "", skipped, nil
}

// describe reads one conversation's shape without holding it in memory: project, size, and first ask
func describe(path string) (Conversation, error) {
	f, err := os.Open(path)
	if err != nil {
		return Conversation{}, err
	}
	// a read whose file would not close has already given its lines, and nothing unsent is to lose here
	defer func() { _ = f.Close() }()

	c := Conversation{ID: strings.TrimSuffix(filepath.Base(path), ".jsonl")}
	if info, err := f.Stat(); err == nil {
		c.Used = info.ModTime()
	}
	reader := bufio.NewReader(f)
	first := true // only the very first line can name the project
	for {
		line, err := reader.ReadString('\n')
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			describeLine(&c, trimmed, first)
			first = false
		}
		if errors.Is(err, io.EOF) {
			return c, nil
		}
		if err != nil {
			return c, err
		}
	}
}

func describeLine(c *Conversation, line string, first bool) {
	var l logLine
	if json.Unmarshal([]byte(line), &l) != nil {
		return // a half-written tail: the shape of what is whole still stands
	}
	switch {
	case first && l.isHeader():
		c.Root = l.Root
	case l.Boundary != "":
		c.Messages, c.First = 0, "" // what came before the mark no longer counts
		for _, kept := range l.Kept {
			note(c, kept.Message)
		}
	case l.isChange():
		// counted as Load applies it: a range that does not fit the conversation is left out there too
		if at := l.Removed; len(at) == 2 && at[0] >= 0 && at[0] <= at[1] && at[1] <= c.Messages {
			c.Messages -= at[1] - at[0]
		}
	case l.Role != "":
		note(c, l.record.Message)
	}
}

// note adds one message to what the listing knows about a conversation.
func note(c *Conversation, m llm.Message) {
	c.Messages++
	if c.First == "" && m.Role == "user" {
		c.First = firstAsk(WithoutEnvironment(m.Content))
	}
}

// firstAsk flattens an ask into one line of a listing.
func firstAsk(ask string) string {
	ask = strings.Join(strings.Fields(ask), " ")
	if runes := []rune(ask); len(runes) > firstAskChars {
		return string(runes[:firstAskChars]) + "…"
	}
	return ask
}
