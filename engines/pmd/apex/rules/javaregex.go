package rules

import (
	"regexp"
	"strings"
)

// This file holds what the rules need to write java.util.regex patterns
// for Go's regexp with Java's meaning.

// javaSpace is the class of Java's \s: space, tab, line feed, vertical
// tab, form feed and carriage return. Go's \s does not contain the
// vertical tab.
const javaSpace = `[ \t\n\x0B\f\r]`

// asciiFold writes the letters of a word as classes of both cases, as
// Java's CASE_INSENSITIVE without UNICODE_CASE compares them. Go's (?i)
// also folds non-ASCII letters such as U+017F (long s) to "s".
func asciiFold(word string) string {
	var b strings.Builder
	for _, r := range word {
		lower, upper := strings.ToLower(string(r)), strings.ToUpper(string(r))
		if lower == upper {
			b.WriteString(regexp.QuoteMeta(string(r)))
			continue
		}
		b.WriteString("[" + upper + lower + "]")
	}
	return b.String()
}
