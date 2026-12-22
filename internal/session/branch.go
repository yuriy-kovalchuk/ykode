package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// BranchResult identifies the new conversation and its exclusive prefix length.
type BranchResult struct {
	SessionID string `json:"session_id"`
	SourceID  string `json:"source_session_id"`
	Root      string `json:"root,omitempty"`
	Index     int    `json:"index"`
}

// Reserve takes a session id nobody else has, by creating its empty file: two runs can start at once
func Reserve(dir string) (string, error) {
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return "", fmt.Errorf("session: %w", err)
	}
	for at := time.Now(); ; at = at.Add(time.Millisecond) {
		id := "s" + at.Format(IDLayout)
		f, err := os.OpenFile(filepath.Join(dir, id+".jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, filePerm)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("session: %w", err)
		}
		return id, f.Close()
	}
}

// Release gives back an id nothing was saved under, so a run that said nothing leaves no file
func Release(dir, id string) {
	path := filepath.Join(dir, id+".jsonl")
	if info, err := os.Stat(path); err == nil && info.Size() == 0 {
		_ = os.Remove(path) // an empty file left behind is hidden from every list and ages out
	}
}

// Branch copies the first index reconstructed messages into a new session.
func Branch(dir, sourceID string, index int) (BranchResult, error) {
	saved, err := loadByID(dir, sourceID)
	if err != nil {
		return BranchResult{}, err
	}
	if index < 0 || index > len(saved.Messages) {
		return BranchResult{}, fmt.Errorf("branch index %d is outside 0..%d", index, len(saved.Messages))
	}
	id, err := Reserve(dir)
	if err != nil {
		return BranchResult{}, err
	}
	log := New(dir, id, saved.Root)
	if err := log.Rewritten(saved.Messages[:index]); err != nil {
		Release(dir, id)
		return BranchResult{}, fmt.Errorf("branch %s: %w", id, err)
	}
	return BranchResult{SessionID: id, SourceID: sourceID, Root: saved.Root, Index: index}, nil
}
