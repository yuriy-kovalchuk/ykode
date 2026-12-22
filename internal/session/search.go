package session

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// Match is one saved message containing a search query.
type Match struct {
	SessionID string `json:"session_id"`
	Root      string `json:"root,omitempty"`
	Message   int    `json:"message"`
	Role      string `json:"role"`
	Text      string `json:"text"`
}

// Search finds case-insensitive text matches in every saved conversation, naming the ones it could not read
func Search(dir, query string) (matches []Match, skipped []error, err error) {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return nil, nil, fmt.Errorf("search query is empty")
	}
	ids, err := List(dir)
	if err != nil {
		return nil, nil, err
	}
	matches = make([]Match, 0)
	for _, id := range ids {
		saved, err := LoadAll(filepath.Join(dir, id+".jsonl"), "")
		if err != nil {
			skipped = append(skipped, err) // one damaged file does not hide the rest
			continue
		}
		for i, message := range saved.Messages {
			if message.Role == "system" {
				continue
			}
			text := messageText(message)
			if !strings.Contains(strings.ToLower(text), needle) {
				continue
			}
			matches = append(matches, Match{
				SessionID: id,
				Root:      saved.Root,
				Message:   i,
				Role:      message.Role,
				Text:      text,
			})
		}
	}
	return matches, skipped, nil
}

func messageText(message llm.Message) string {
	var text strings.Builder
	add := func(part string) {
		if part == "" {
			return
		}
		if text.Len() > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(part)
	}
	add(message.Content)
	add(message.Reasoning)
	add(message.Name)
	for _, call := range message.ToolCalls {
		add(call.Function.Name)
		add(string(call.Function.Arguments))
	}
	return text.String()
}
