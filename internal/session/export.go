package session

import (
	"path/filepath"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
)

// ExportDocument is a reconstructed conversation in a stable JSON shape.
type ExportDocument struct {
	SessionID string        `json:"session_id"`
	Root      string        `json:"root,omitempty"`
	Messages  []llm.Message `json:"messages"`
}

// Export returns one reconstructed conversation.
func Export(dir, id string) (ExportDocument, error) {
	saved, err := loadByID(dir, id)
	if err != nil {
		return ExportDocument{}, err
	}
	return exportDocument(id, saved), nil
}

// ExportAll returns every non-empty saved conversation, newest first, naming the ones it could not read
func ExportAll(dir string) (documents []ExportDocument, skipped []error, err error) {
	ids, err := List(dir)
	if err != nil {
		return nil, nil, err
	}
	documents = make([]ExportDocument, 0, len(ids))
	for _, id := range ids {
		saved, err := LoadAll(filepath.Join(dir, id+".jsonl"), "")
		if err != nil {
			skipped = append(skipped, err) // one damaged file does not hold back the rest
			continue
		}
		if len(saved.Messages) == 0 {
			continue
		}
		documents = append(documents, exportDocument(id, saved))
	}
	return documents, skipped, nil
}

func exportDocument(id string, saved Saved) ExportDocument {
	messages := saved.Messages
	if messages == nil {
		messages = []llm.Message{}
	}
	return ExportDocument{SessionID: id, Root: saved.Root, Messages: messages}
}
