// Package termtext measures, wraps and indents terminal text the way the npm
// modules string-width, strip-ansi, wrap-ansi, widest-line and indent-string
// do, so that output matches the sf CLI's oclif tables and help text.
package termtext

import (
	"regexp"
	"strings"
)

// ansiPattern is ansi-regex 6.2.2's pattern: an OSC sequence terminated by
// BEL, ESC \ or U+009C, or a CSI (or related) sequence.
var ansiPattern = regexp.MustCompile(
	`\x1b\](?s:.)*?(?:\x07|\x1b\\|\x{9c})` +
		`|[\x1b\x{9b}][\[\]()#;?]*(?:[0-9]{1,4}(?:[;:][0-9]{0,4})*)?[0-9A-PR-TZcf-nq-uy=><~]`,
)

// StripANSI removes ANSI escape sequences, as strip-ansi 7.2.0 does.
func StripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') && !strings.ContainsRune(s, '\u009b') {
		return s
	}
	return ansiPattern.ReplaceAllString(s, "")
}

// isJSWhitespace reports whether r is matched by JavaScript's \s, which is
// also the set String.prototype.trim removes.
func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00A0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// isJSLineTerminator reports whether r ends a line for JavaScript regular
// expressions (^ and $ in multiline mode, and the . metacharacter).
func isJSLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}
