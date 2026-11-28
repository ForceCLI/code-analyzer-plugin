package reactlayout

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// jsSpace is the set of characters of JavaScript's \s, for character
// classes of Go regular expressions.
const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// jsRegexp compiles a pattern in which \s and \S stand for JavaScript's
// white space classes.
func jsRegexp(pattern string) *regexp.Regexp {
	pattern = strings.ReplaceAll(pattern, `\S`, `[^`+jsSpace+`]`)
	pattern = strings.ReplaceAll(pattern, `\s`, `[`+jsSpace+`]`)
	return regexp.MustCompile(pattern)
}

// leadingSpace returns the length in UTF-16 code units of the white space
// at the start of s (/^\s*/).
func leadingSpace(s string) int {
	n := 0
	for _, r := range s {
		if !isJSSpace(r) {
			break
		}
		n++
	}
	return n
}

// isJSSpace reports whether r is in JavaScript's \s.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func isLineTerminator(c byte) bool {
	return c == '\n' || c == '\r'
}

// replaceLastNewlines ports s.replace(/(sep)(?!.*\1)/g, replacement), where
// sep is "\n" or "\n\n": an occurrence of sep is replaced when the rest of
// its line is not followed by sep.
func replaceLastNewlines(s, sep, replacement string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		if !strings.HasPrefix(s[i:], sep) {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i + len(sep)
		for j < len(s) && !isLineTerminator(s[j]) && !strings.HasPrefix(s[j:], "\u2028") && !strings.HasPrefix(s[j:], "\u2029") {
			j++
		}
		if strings.HasPrefix(s[j:], sep) {
			b.WriteString(sep)
		} else {
			b.WriteString(replacement)
		}
		i += len(sep)
	}
	return b.String()
}

// jsTrim is JavaScript's String.prototype.trim.
func jsTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return isJSSpace(r) })
}

// repeat is JavaScript's String.prototype.repeat, which throws a
// RangeError for a negative count.
func repeat(s string, count int) string {
	if count < 0 {
		panic(linter.RangeError("Invalid count value: " + strconv.Itoa(count)))
	}
	return strings.Repeat(s, count)
}

// leadingSpaceText returns the white space at the start of s (/^\s*/).
func leadingSpaceText(s string) string {
	for i, r := range s {
		if !isJSSpace(r) {
			return s[:i]
		}
	}
	return s
}
