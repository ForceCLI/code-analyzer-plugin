package rules

import (
	"github.com/dlclark/regexp2"
)

// Regex is a java.util.regex.Pattern of a Regex property. It is compiled
// with regexp2, whose syntax agrees with Java's for the constructs rule
// patterns use (classes, quantifiers, groups, alternation, anchors,
// lookaround).
type Regex struct {
	source string
	// whole matches the entire input, as Matcher.matches does.
	whole *regexp2.Regexp
	// find matches anywhere, as Matcher.find does.
	find *regexp2.Regexp
}

// CompileRegex compiles a Java regular expression.
func CompileRegex(source string) (*Regex, error) {
	find, err := regexp2.Compile(source, regexp2.None)
	if err != nil {
		return nil, err
	}
	whole, err := regexp2.Compile(`\A(?:`+source+`)\z`, regexp2.None)
	if err != nil {
		return nil, err
	}
	return &Regex{source: source, whole: whole, find: find}, nil
}

// MustCompileRegex is CompileRegex for patterns known to compile.
func MustCompileRegex(source string) *Regex {
	re, err := CompileRegex(source)
	if err != nil {
		panic(err)
	}
	return re
}

// Matches reports whether the pattern matches the whole string
// (Pattern.matcher(s).matches()).
func (r *Regex) Matches(s string) bool {
	ok, err := r.whole.MatchString(s)
	return err == nil && ok
}

// Find reports whether the pattern matches a part of the string
// (Pattern.matcher(s).find()).
func (r *Regex) Find(s string) bool {
	ok, err := r.find.MatchString(s)
	return err == nil && ok
}

// String returns the pattern as Pattern.toString does.
func (r *Regex) String() string { return r.source }
