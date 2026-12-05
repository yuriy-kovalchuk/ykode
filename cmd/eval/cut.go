package main

import "unicode/utf8"

// cutAt keeps at most n bytes of s, ending on a whole character so a quote stays valid UTF-8
func cutAt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
