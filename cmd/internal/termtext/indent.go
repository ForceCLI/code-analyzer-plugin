package termtext

import (
	"strings"
	"unicode/utf8"
)

// IndentString prefixes each line of s with indent repeated count times, as
// indent-string does. Lines that are empty or contain only whitespace are left
// alone unless includeEmptyLines is true. Lines are separated by \n, \r,
// U+2028 or U+2029, so a \r\n pair contains an empty line between \r and \n.
func IndentString(s string, count int, indent string, includeEmptyLines bool) string {
	if count <= 0 {
		return s
	}
	prefix := strings.Repeat(indent, count)
	var out strings.Builder
	lineStart := true
	for i := 0; ; {
		if lineStart && (includeEmptyLines || !isBlankLine(s[i:])) {
			out.WriteString(prefix)
		}
		if i >= len(s) {
			break
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		out.WriteString(s[i : i+size])
		lineStart = isJSLineTerminator(r)
		i += size
	}
	return out.String()
}

// isBlankLine reports whether s holds only whitespace before its first line
// terminator, which is when /^(?!\s*$)/m fails to match at the start of s.
func isBlankLine(s string) bool {
	for _, r := range s {
		if isJSLineTerminator(r) {
			return true
		}
		if !isJSWhitespace(r) {
			return false
		}
	}
	return true
}

// WidestLine returns the StringWidth of the widest \n-separated line of s, as
// widest-line does.
func WidestLine(s string) int {
	widest := 0
	for _, line := range strings.Split(s, "\n") {
		widest = max(widest, StringWidth(line))
	}
	return widest
}
