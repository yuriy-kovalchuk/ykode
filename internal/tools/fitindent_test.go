package tools

import (
	"context"
	"encoding/json"
	"testing"
)

// edits a model wrote with the wrong indentation, and what the file must hold after each
func TestALooseMatchTakesTheFilesIndentation(t *testing.T) {
	file := "func f() {\n\tif x {\n\t\treturn 1\n\t}\n}\n"
	for _, c := range []struct{ name, old, new, want string }{
		{"spaces for tabs", "    if x {\n        return 1\n    }", "    if x {\n        return 2\n    }",
			"func f() {\n\tif x {\n\t\treturn 2\n\t}\n}\n"},
		{"no indentation at all", "if x {\nreturn 1\n}", "if x {\nreturn 2\n}",
			"func f() {\n\tif x {\n\t\treturn 2\n\t}\n}\n"},
		{"a line added inside", "    if x {\n        return 1\n    }", "    if x {\n        log()\n        return 2\n    }",
			"func f() {\n\tif x {\n\t\tlog()\n\t\treturn 2\n\t}\n}\n"},
		{"outer blank lines", "\n    if x {\n        return 1\n    }\n", "\n    if x {\n        return 2\n    }\n",
			"func f() {\n\tif x {\n\t\treturn 2\n\t}\n}\n"},
	} {
		tool, current := editToolFixture(t, file)
		args, _ := json.Marshal(map[string]any{"path": "target.txt", "edits": []map[string]string{{"old_text": c.old, "new_text": c.new}}})
		if _, err := tool.Run(context.Background(), args); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := current(); got != c.want {
			t.Errorf("%s: file = %q, want %q", c.name, got, c.want)
		}
	}
}

// a match that starts inside a line has no indentation of its own, so new_text is laid as written
func TestALooseMatchInsideALineKeepsNewTextAsWritten(t *testing.T) {
	tool, current := editToolFixture(t, "x := f(a,   b)\n")
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"path":"target.txt","edits":[{"old_text":"f(a, b)","new_text":"g(a, b)"}]}`)); err != nil {
		t.Fatal(err)
	}
	if got := current(); got != "x := g(a, b)\n" {
		t.Errorf("file = %q", got)
	}
}

// a CRLF file keeps its line endings while the indentation is fitted
func TestALooseMatchInACRLFFileKeepsItsEndings(t *testing.T) {
	tool, current := editToolFixture(t, "func f() {\r\n\tif x {\r\n\t\treturn 1\r\n\t}\r\n}\r\n")
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"path":"target.txt","edits":[{"old_text":"    if x {\n        return 1\n    }","new_text":"    if x {\n        return 2\n    }"}]}`)); err != nil {
		t.Fatal(err)
	}
	if want := "func f() {\r\n\tif x {\r\n\t\treturn 2\r\n\t}\r\n}\r\n"; current() != want {
		t.Errorf("file = %q, want %q", current(), want)
	}
}
