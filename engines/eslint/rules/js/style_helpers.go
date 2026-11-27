package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// jsTest reports whether a JavaScript regular expression matches s, as
// RegExp.prototype.test does from index 0.
func jsTest(re *jsregex.RegExp, s string) bool {
	ok, _ := re.Test(jsregex.TextFromString(s))
	return ok
}

// jsExec returns the first match of a JavaScript regular expression in s,
// or nil.
func jsExec(re *jsregex.RegExp, s string) *jsregex.Match {
	m, _ := re.ExecAt(jsregex.TextFromString(s), 0)
	return m
}

// jsReplaceAll replaces every match of a global JavaScript regular
// expression in s with replacement, which may hold $ patterns.
func jsReplaceAll(re *jsregex.RegExp, s, replacement string) string {
	t := jsregex.TextFromString(s)
	matches, _ := re.MatchAll(t)
	if len(matches) == 0 {
		return s
	}
	units := t.Units()
	repl := jsregex.TextFromString(replacement).Units()
	var out []uint16
	last := 0
	for _, m := range matches {
		out = append(out, units[last:m.Index()]...)
		out = append(out, repl...)
		last = m.End()
	}
	out = append(out, units[last:]...)
	return jsregex.NewText(out).String()
}

// optionString returns a string option, or def.
func optionString(options map[string]any, key, def string) string {
	if s, ok := options[key].(string); ok {
		return s
	}
	return def
}

// optionBool returns a boolean option, or def.
func optionBool(options map[string]any, key string, def bool) bool {
	if b, ok := options[key].(bool); ok {
		return b
	}
	return def
}

// styleUTF16Slice returns s[start:end] with the indices in UTF-16 code units,
// as String.prototype.slice does; end -1 means the end of s.
func styleUTF16Slice(s string, start, end int) string {
	units := jsregex.TextFromString(s).Units()
	if end < 0 || end > len(units) {
		end = len(units)
	}
	if start > end {
		return ""
	}
	return jsregex.NewText(units[start:end]).String()
}

// escapeRegExp escapes a string for a regular expression as
// escape-string-regexp 4 does.
func escapeRegExp(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '|', '\\', '{', '}', '(', ')', '[', ']', '^', '$', '+', '*', '?', '.':
			b = append(b, '\\', c)
		case '-':
			b = append(b, `\x2d`...)
		default:
			b = append(b, c)
		}
	}
	return string(b)
}

// jsReplaceFunc replaces the first match of re in s, or every match when re
// is global, with the result of replace, as String.prototype.replace does
// with a function. replace receives the groups (group 0 is the match; an
// unmatched group is "" with false in matched) and the index of the match
// in UTF-16 code units.
func jsReplaceFunc(re *jsregex.RegExp, s string, replace func(groups []string, matched []bool, index int) string) string {
	t := jsregex.TextFromString(s)
	var matches []*jsregex.Match
	if re.Global() {
		matches, _ = re.MatchAll(t)
	} else if m, _ := re.ExecAt(t, 0); m != nil {
		matches = []*jsregex.Match{m}
	}
	if len(matches) == 0 {
		return s
	}
	units := t.Units()
	var out []uint16
	last := 0
	for _, m := range matches {
		groups := make([]string, re.GroupCount()+1)
		matched := make([]bool, len(groups))
		for i := range groups {
			groups[i], matched[i] = m.GroupString(i)
		}
		out = append(out, units[last:m.Index()]...)
		out = append(out, jsregex.TextFromString(replace(groups, matched, m.Index())).Units()...)
		last = m.End()
	}
	out = append(out, units[last:]...)
	return jsregex.NewText(out).String()
}
