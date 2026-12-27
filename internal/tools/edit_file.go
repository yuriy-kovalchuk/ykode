package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// EditFile replaces exact text, checking every edit against the original before anything is written.
type EditFile struct {
	scope
	last Detail // the whole change of the edit that just ran, for the diff view
}

type editInput struct {
	Path  string          `json:"path"`
	Edits json.RawMessage `json:"edits"`
	// The flat form is what models reach for when they remember an older API.
	OldString string  `json:"old_string"`
	NewString *string `json:"new_string"`
	OldText   string  `json:"old_text"`
	NewText   *string `json:"new_text"`
}

type editPair struct {
	OldText string  `json:"old_text"`
	NewText *string `json:"new_text"` // a pointer: left out is a slip, "" is a deletion
	// Some models reuse whichever names they have seen in other tools.
	OldString string  `json:"old_string"`
	NewString *string `json:"new_string"`
}

// replacement is the new text of a pair, and whether the model gave one at all.
func (p editPair) replacement() (string, bool) {
	switch {
	case p.NewText != nil:
		return *p.NewText, true
	case p.NewString != nil:
		return *p.NewString, true
	}
	return "", false
}

func NewEditFile(root *os.Root, dir string) *EditFile {
	return &EditFile{scope: scope{root: root, dir: dir}}
}

func (*EditFile) Name() string { return "edit_file" }
func (*EditFile) Class() Class { return ClassWrites }

func (*EditFile) Description() string {
	return "Replace exact text in a file: edits is a list of {old_text, new_text}. Each old_text is copied from read_file output and occurs once in the file. All edits apply or none."
}

func (*EditFile) Schema() json.RawMessage {
	return json.RawMessage(`{
	  "type": "object",
	  "properties": {
	    "path": {"type": "string", "description": "file path inside the project, e.g. src/main.go"},
	    "edits": {
	      "type": "array",
	      "description": "one or more changes; do not overlap them",
	      "items": {
	        "type": "object",
	        "properties": {"old_text": {"type": "string"}, "new_text": {"type": "string"}},
	        "required": ["old_text", "new_text"]
	      }
	    }
	  },
	  "required": ["path"]
	}`)
}

func (t *EditFile) Run(ctx context.Context, args json.RawMessage) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// LastDetail describes this call, so an old change is never reported against a new one
	t.last = Detail{}
	var in editInput
	if err := decodeArgs(args, &in); err != nil {
		return "", err
	}
	pairs, err := editPairs(in)
	if err != nil {
		return "", toolError(t.Name(), in.Path, err)
	}
	h, err := t.open(ctx, in.Path)
	if err != nil {
		return "", toolError(t.Name(), in.Path, err)
	}
	defer h.close()
	data, err := h.read()
	if err != nil {
		return "", toolError(t.Name(), in.Path, err)
	}
	current := string(data)

	type replacement struct {
		start, end int
		text       string
		fuzzy      bool
		number     int // the edit's number as the model sent it, so an error names the pair it means
	}
	var planned []replacement
	var fuzzyUsed int
	for i, pair := range pairs {
		old := firstNonEmpty(pair.OldText, pair.OldString)
		newText, given := pair.replacement()
		switch {
		case old == "":
			return "", fmt.Errorf("edit_file %q: edit %d has no old_text; supply the exact text to replace", in.Path, i+1)
		case !given:
			// a pair without new_text would quietly delete old_text; say so, and let "" mean delete
			return "", fmt.Errorf("edit_file %q: edit %d has no new_text; pass the replacement, or \"\" to delete old_text", in.Path, i+1)
		case old == newText:
			return "", fmt.Errorf("edit_file %q: edit %d replaces text with identical text; nothing to do", in.Path, i+1)
		}
		// A CRLF file keeps its endings: the model works in LF text.
		if strings.Contains(current, "\r\n") {
			old = toCRLF(old)
			newText = toCRLF(newText)
		}
		start, end, fuzzy, err := locate(current, old)
		if err != nil {
			return "", fmt.Errorf("edit_file %q: edit %d (%s): %w", in.Path, i+1, verbatimLine(old, 60), err)
		}
		if fuzzy {
			fuzzyUsed++
			start, newText = fitIndent(current, start, end, old, newText) // or the file's own indent stays in front
		}
		planned = append(planned, replacement{start: start, end: end, text: newText, fuzzy: fuzzy, number: i + 1})
	}
	// all pairs matched: check they do not overlap, then apply back to front so offsets stay valid
	slices.SortFunc(planned, func(a, b replacement) int { return a.start - b.start })
	for i := 1; i < len(planned); i++ {
		if planned[i].start < planned[i-1].end {
			return "", fmt.Errorf("edit_file %q: edits %d and %d overlap; merge them into one edit",
				in.Path, planned[i-1].number, planned[i].number)
		}
	}
	updated := current
	for i := len(planned) - 1; i >= 0; i-- {
		r := planned[i]
		updated = updated[:r.start] + r.text + updated[r.end:]
	}
	if err := h.replace([]byte(updated)); err != nil {
		return "", toolError(t.Name(), in.Path, err)
	}
	note := ""
	if fuzzyUsed > 0 {
		note = fmt.Sprintf("; %d matched ignoring extra whitespace and took the file's indentation, so re-read the file to check it", fuzzyUsed)
	}
	result := fmt.Sprintf("edited %s (%d -> %d bytes, %d replacement%s%s)",
		h.shown(), len(current), len(updated), len(planned), plural(len(planned)), note)
	t.last.Change = wholeChange(current, updated)
	if diff := diffText(current, updated); diff != "" {
		result += "\n" + diff
	}
	return result, nil
}

// LastDetail returns the change the edit that just ran made.
func (t *EditFile) LastDetail() Detail { return t.last }

// editPairs accepts the shapes models actually send: an array, one object, a JSON string, or flat keys.
func editPairs(in editInput) ([]editPair, error) {
	flat := in.OldText != "" || in.OldString != "" || in.NewText != nil || in.NewString != nil
	if flat && len(in.Edits) > 0 && string(in.Edits) != "null" && string(in.Edits) != "[]" {
		// two shapes in one call: guessing which one was meant could apply the wrong change
		return nil, fmt.Errorf("pass either old_text and new_text for one change, or edits for several, not both")
	}
	if len(in.Edits) == 0 || string(in.Edits) == "null" || string(in.Edits) == "[]" {
		if in.OldString == "" && in.OldText == "" {
			return nil, fmt.Errorf("no edits: pass edits as a list of {old_text, new_text} (or old_string and new_string for one change)")
		}
		return []editPair{{OldText: firstNonEmpty(in.OldText, in.OldString), NewText: in.NewText, NewString: in.NewString}}, nil
	}
	var pairs []editPair
	if err := json.Unmarshal(in.Edits, &pairs); err == nil && len(pairs) > 0 {
		return pairs, nil
	}
	// a string-wrapped array or a bare object are common slips
	var asString string
	if err := json.Unmarshal(in.Edits, &asString); err == nil {
		if err := json.Unmarshal([]byte(asString), &pairs); err == nil && len(pairs) > 0 {
			return pairs, nil
		}
		var one editPair
		if err := json.Unmarshal([]byte(asString), &one); err == nil && (one.OldText != "" || one.OldString != "") {
			return []editPair{one}, nil
		}
	}
	var one editPair
	if err := json.Unmarshal(in.Edits, &one); err == nil && (one.OldText != "" || one.OldString != "") {
		return []editPair{one}, nil
	}
	return nil, fmt.Errorf("edits must be a list of {old_text, new_text} objects")
}

// locate finds the one place old belongs: exact text first, then whitespace-flexible, never ambiguous.
func locate(current, old string) (start, end int, fuzzy bool, err error) {
	switch n := countPlaces(current, old); n {
	case 1:
		return strings.Index(current, old), strings.Index(current, old) + len(old), false, nil
	case 0:
	default:
		return 0, 0, false, fmt.Errorf("old_text occurs %d times; include more surrounding lines to make it unique", n)
	}
	if start, end, ok := fuzzyLocate(current, old); ok {
		return start, end, true, nil
	}
	return 0, 0, false, fmt.Errorf("old_text does not occur in the file; re-read it and copy the exact text, including indentation")
}

// countPlaces counts every place old begins, overlapping ones too, which strings.Count steps over
func countPlaces(current, old string) int {
	n := 0
	for at := strings.Index(current, old); at >= 0; n++ {
		next := strings.Index(current[at+1:], old)
		if next < 0 {
			return n + 1
		}
		at += 1 + next
	}
	return n
}

// whitespaceRun matches the gap between two tokens of old_text.
var whitespaceRun = regexp.MustCompile(`\s+`)

// fuzzyLocate treats any run of whitespace as any other, which is where small models slip on indentation.
func fuzzyLocate(current, old string) (start, end int, ok bool) {
	parts := whitespaceRun.Split(strings.TrimSpace(old), -1)
	if len(parts) < 2 {
		return 0, 0, false // nothing flexible about it: exact matching already failed
	}
	pattern := `(?s)` + strings.Join(replaceAllQuoted(parts), `\s+`)
	re, err := regexp.Compile(pattern)
	if err != nil {
		return 0, 0, false
	}
	found := re.FindStringIndex(current)
	if found == nil || re.MatchString(current[found[0]+1:]) {
		return 0, 0, false // nowhere, or in a second place, which may overlap the first
	}
	return found[0], found[1], true
}

func replaceAllQuoted(parts []string) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = regexp.QuoteMeta(p)
	}
	return out
}

func toCRLF(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
