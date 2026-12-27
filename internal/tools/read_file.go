package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/images"
)

const (
	// defaultReadLimit is pi's window: a file inside the byte budget comes back in one call
	defaultReadLimit    = 2000
	maxReadLimit        = 2000
	maxScannedFileBytes = 1 << 20 // read_file refuses a file larger than this
)

// ReadFile returns a slice of a file, with a header naming the lines it holds.
type ReadFile struct {
	scope
	Lines int // window when the model omits limit; 0 means defaultReadLimit
}

func (r *ReadFile) window() int {
	if r.Lines > 0 {
		return r.Lines
	}
	return defaultReadLimit
}

type readInput struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

func NewReadFile(root *os.Root, dir string) *ReadFile {
	return &ReadFile{scope: scope{root: root, dir: dir}}
}

func (*ReadFile) Name() string { return "read_file" }
func (*ReadFile) Class() Class { return ClassReads }

func (*ReadFile) Description() string {
	return "Read a file. A text file: the header gives the range and total lines; the text has no line numbers. A picture (png, jpeg, gif, webp) comes back as an image, sent at up to 2000x2000."
}

func (*ReadFile) Schema() json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
	  "type": "object",
	  "properties": {
	    "path": {"type": "string", "description": "file path inside the project, e.g. src/main.go"},
	    "offset": {"type": "integer", "description": "first line, 1-based"},
	    "limit": {"type": "integer", "description": "lines (default %d)"}
	  },
	  "required": ["path"]
	}`, defaultReadLimit))
}

// Run answers in text; the picture a call opened belongs to the message the model reads
func (t *ReadFile) Run(ctx context.Context, args json.RawMessage) (string, error) {
	res, err := t.read(ctx, args)
	return res.Text, err
}

// RunWithAttachments is the whole answer, asked by the run that builds the message the model reads.
func (t *ReadFile) RunWithAttachments(ctx context.Context, args json.RawMessage) (Result, error) {
	return t.read(ctx, args)
}

// read is the whole answer: the text of a file, or the picture in it.
func (t *ReadFile) read(ctx context.Context, args json.RawMessage) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	var in readInput
	if err := decodeArgs(args, &in); err != nil {
		return Result{}, err
	}
	h, err := t.open(ctx, in.Path)
	if err != nil {
		return Result{}, toolError(t.Name(), in.Path, err)
	}
	defer h.close()
	info, err := h.root.Stat(h.name)
	if errors.Is(err, fs.ErrNotExist) {
		return Result{}, fmt.Errorf("read_file %q: no such file; list the directory with exec_command (ls)", in.Path)
	}
	if err != nil {
		return Result{}, toolError(t.Name(), in.Path, err)
	}
	if info.IsDir() {
		return Result{}, fmt.Errorf("read_file %q is a directory; list it with exec_command (ls)", in.Path)
	}
	if !info.Mode().IsRegular() {
		return Result{}, toolError(t.Name(), in.Path, errNotAFile)
	}
	// a picture goes out whole, so what bounds it is what a picture may cost, not the result window
	if info.Size() > maxPictureFileBytes {
		return Result{}, fmt.Errorf("read_file %q is %.1f MB; the largest picture ykode reads is %.0f MB",
			in.Path, float64(info.Size())/(1<<20), float64(maxPictureFileBytes)/(1<<20))
	}
	data, err := h.root.ReadFile(h.name)
	if err != nil {
		return Result{}, toolError(t.Name(), in.Path, err)
	}
	if mime := images.Kind(data); mime != "" {
		return t.asPicture(h, data, mime)
	}
	// paging a file far bigger than the output budget would burn context one window at a time
	if info.Size() > maxScannedFileBytes {
		return Result{}, fmt.Errorf("read_file %q is %.1f MB; use exec_command with grep -n to find a spot, or sed -n '1,200p'",
			in.Path, float64(info.Size())/(1<<20))
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return Result{}, fmt.Errorf("read_file %q: binary (%s), neither text nor a picture ykode reads (png, jpeg, gif, webp); turn it into one of those with exec_command",
			in.Path, sniff(data))
	}

	lines := splitLines(data)
	if len(lines) == 0 {
		return Result{Text: "(empty file)"}, nil
	}
	first := in.Offset
	if first < 1 {
		first = 1
	}
	if first > len(lines) {
		return Result{}, fmt.Errorf("read_file %q: offset %d is past the end of a %d line file", in.Path, first, len(lines))
	}
	window, unasked := t.window(), in.Limit == 0 && in.Offset <= 1
	asked := clampLimit(in.Limit, window, maxReadLimit)
	last := first - 1 + asked
	if last > len(lines) {
		last = len(lines)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s: lines %d-%d of %d\n", h.shown(), first, last, len(lines))
	shown, cutNote := first-1, ""
	for n := first; n <= last; n++ {
		entry := lines[n-1] + "\n"
		if b.Len()+len(entry) > t.aim() {
			// one huge line still gets its head shown, and only when the header left budget for it
			room := t.aim() - b.Len() - headCutSlack
			if n == first && room > 0 {
				head := cutUTF8(lines[n-1], room)
				b.WriteString(head + "\n")
				cutNote = fmt.Sprintf("\n[line %d is cut: %d of its %d bytes shown; for the rest use exec_command, e.g. sed -n '%dp' %q | cut -c %d-]\n",
					n, len(head), len(lines[n-1]), n, h.shown(), len(head)+1)
				shown = n
			}
			break
		}
		b.WriteString(entry)
		shown = n
	}
	if shown == first-1 {
		// nothing fit: "0 of 400 lines, continue with offset=1" sends the model back to line one
		fmt.Fprintf(&b, "\n[the %d byte result budget holds no line of this file; read a smaller window with limit, or use exec_command with sed -n '%d,%dp']\n",
			t.aim(), first, first+smallWindow-1)
		return Result{Text: b.String()}, nil
	}
	b.WriteString(cutNote)
	if shown < len(lines) {
		reason := "pass a larger limit"
		if asked >= maxReadLimit {
			reason = fmt.Sprintf("%d lines is the most one read gives", maxReadLimit)
		}
		if shown < last || cutNote != "" {
			reason = fmt.Sprintf("%d byte limit", t.aim())
		}
		fmt.Fprintf(&b, "\n[%d of %d lines shown (%s); continue with offset=%d]\n", shown-first+1, len(lines), reason, shown+1)
		if unasked {
			fmt.Fprintf(&b, "[a long file: to find a line, grep -n PATTERN %q with exec_command is faster than reading on]\n", h.shown())
		}
	}
	return Result{Text: b.String()}, nil
}

// headCutSlack is what the header and the cut note cost, off the budget before the first line
const (
	headCutSlack = 64
	smallWindow  = 50
)

// splitLines drops the empty element a trailing newline gives and CRLF's \r, matching edit_file's text.
func splitLines(data []byte) []string {
	s := strings.TrimSuffix(string(data), "\n")
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	for i, part := range parts {
		parts[i] = strings.TrimSuffix(part, "\r")
	}
	return parts
}
