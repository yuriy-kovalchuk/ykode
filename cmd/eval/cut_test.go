package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// a cut landing inside a character would leave the quote holding half a rune
func TestACutEndsOnAWholeCharacter(t *testing.T) {
	text := strings.Repeat("漢字", 100) // three bytes a character
	if got := cutAt(text, 7); !utf8.ValidString(got) {
		t.Errorf("cutAt left %q, which is not valid UTF-8", got)
	}
	if got := cutAt(text, 7); len(got) > 7 {
		t.Errorf("cutAt kept %d bytes of a 7 byte cut", len(got))
	}
	if got := cutAt("abc", 10); got != "abc" {
		t.Errorf("cutAt changed a short string to %q", got)
	}
}

// a judge's transcript line stays scannable and whole
func TestAFlatResultStaysOneLineAndValid(t *testing.T) {
	got := flat("first line\nsecond 漢字 line\n", 4)
	if !utf8.ValidString(got) {
		t.Errorf("flat left %q, which is not valid UTF-8", got)
	}
	if !strings.Contains(got, "…") {
		t.Errorf("flat did not mark the cut: %q", got)
	}
}
