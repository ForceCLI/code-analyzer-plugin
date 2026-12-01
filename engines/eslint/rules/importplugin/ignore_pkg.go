package importplugin

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file ports the ignore package 5.3.2 (gitignore matching), which
// @eslint/eslintrc's IgnorePattern uses for ignorePatterns, .eslintignore
// and ESLint's default patterns, with its options ignorecase (true) and
// allowRelativePaths.

// ignorePkgRule is an IgnoreRule of the ignore package.
type ignorePkgRule struct {
	negative bool
	regex    *jsregex.RegExp
}

// ignorePkgReplacer is one of the ignore package's REPLACERS: a regular
// expression with its flags and a replacer. The replacer gets the match,
// its offset and the whole string, and the original pattern as this.
type ignorePkgReplacer struct {
	pattern, flags string
	replace        func(m *jsregex.Match, offset int, str, origin string) string
}

func ignorePkgGroup(m *jsregex.Match, i int) string {
	s, _ := m.GroupString(i)
	return s
}

var ignorePkgReplacers = []ignorePkgReplacer{
	{`^\uFEFF`, "", func(*jsregex.Match, int, string, string) string { return "" }},
	{`((?:\\\\)*?)(\\?\s+)$`, "", func(m *jsregex.Match, _ int, _, _ string) string {
		m1, m2 := ignorePkgGroup(m, 1), ignorePkgGroup(m, 2)
		if strings.HasPrefix(m2, `\`) {
			return m1 + " "
		}
		return m1
	}},
	{`(\\+?)\s`, "g", func(m *jsregex.Match, _ int, _, _ string) string {
		m1 := ignorePkgGroup(m, 1)
		return m1[:len(m1)-len(m1)%2] + " "
	}},
	{`[\\$.|*+(){^]`, "g", func(m *jsregex.Match, _ int, _, _ string) string {
		return `\` + ignorePkgGroup(m, 0)
	}},
	{`(?!\\)\?`, "g", func(*jsregex.Match, int, string, string) string { return "[^/]" }},
	{`^\/`, "", func(*jsregex.Match, int, string, string) string { return "^" }},
	{`\/`, "g", func(*jsregex.Match, int, string, string) string { return `\/` }},
	{`^\^*\\\*\\\*\\\/`, "", func(*jsregex.Match, int, string, string) string { return `^(?:.*\/)?` }},
	{`^(?=[^^])`, "", func(_ *jsregex.Match, _ int, _, origin string) string {
		if !eslintrcTest(`\/(?!$)`, "", origin) {
			return `(?:^|\/)`
		}
		return "^"
	}},
	{`\\\/\\\*\\\*(?=\\\/|$)`, "g", func(_ *jsregex.Match, offset int, str, _ string) string {
		if offset+6 < len(str) {
			return `(?:\/[^\/]+)*`
		}
		return `\/.+`
	}},
	{`(^|[^\\]+)(\\\*)+(?=.+)`, "g", func(m *jsregex.Match, _ int, _, _ string) string {
		p2 := ignorePkgGroup(m, 2)
		return ignorePkgGroup(m, 1) + strings.ReplaceAll(p2, `\*`, `[^\/]*`)
	}},
	{`\\\\\\(?=[$.|*+(){^])`, "g", func(*jsregex.Match, int, string, string) string { return `\` }},
	{`\\\\`, "g", func(*jsregex.Match, int, string, string) string { return `\` }},
	{`(\\)?\[([^\]/]*?)(\\*)($|\])`, "g", func(m *jsregex.Match, _ int, _, _ string) string {
		leadEscape, rng, endEscape, closer := ignorePkgGroup(m, 1), ignorePkgGroup(m, 2), ignorePkgGroup(m, 3), ignorePkgGroup(m, 4)
		if leadEscape == `\` {
			return `\[` + rng + endEscape[:len(endEscape)-len(endEscape)%2] + closer
		}
		if closer == "]" && len(endEscape)%2 == 0 {
			return "[" + ignorePkgSanitizeRange(rng) + endEscape + "]"
		}
		return "[]"
	}},
	{`(?:[^*])$`, "", func(m *jsregex.Match, _ int, _, _ string) string {
		match := ignorePkgGroup(m, 0)
		if strings.HasSuffix(match, "/") {
			return match + "$"
		}
		return match + `(?=$|\/$)`
	}},
	{`(\^|\\\/)?\\\*$`, "", func(m *jsregex.Match, _ int, _, _ string) string {
		prefix := "[^/]*"
		if p1, ok := m.GroupString(1); ok && p1 != "" {
			prefix = p1 + "[^/]+"
		}
		return prefix + `(?=$|\/$)`
	}},
}

// ignorePkgSanitizeRange removes the ranges of a character class whose
// ends are out of order.
func ignorePkgSanitizeRange(rng string) string {
	return eslintrcReplace(`([0-z])-([0-z])`, "g", rng, func(m *jsregex.Match, _ int) string {
		from, to := ignorePkgGroup(m, 1), ignorePkgGroup(m, 2)
		if from[0] <= to[0] {
			return ignorePkgGroup(m, 0)
		}
		return ""
	})
}

// ignorePkgMakeRegex ports makeRegex: the replacers applied in order, each
// to the result of the previous one.
func ignorePkgMakeRegex(pattern string) *jsregex.RegExp {
	source := pattern
	for _, r := range ignorePkgReplacers {
		str := source
		source = eslintrcReplace(r.pattern, r.flags, str, func(m *jsregex.Match, offset int) string {
			return r.replace(m, offset, str, pattern)
		})
	}
	re, err := jsregex.New(source, "i")
	if err != nil {
		return nil
	}
	return re
}

// ignorePkg is an Ignore instance of the ignore package.
type ignorePkg struct {
	rules []ignorePkgRule
	cache map[string]ignorePkgResult
}

type ignorePkgResult struct{ ignored, unignored bool }

// add ports Ignore#add for a list of patterns: blank patterns, comments
// and patterns that end with an odd backslash are skipped.
func (ig *ignorePkg) add(patterns []string) {
	for _, pattern := range patterns {
		if pattern == "" || eslintrcTest(`^\s+$`, "", pattern) || eslintrcTest(`(?:[^\\]|^)\\$`, "", pattern) || strings.HasPrefix(pattern, "#") {
			continue
		}
		negative := false
		if strings.HasPrefix(pattern, "!") {
			negative = true
			pattern = pattern[1:]
		}
		if strings.HasPrefix(pattern, `\!`) {
			pattern = "!" + pattern[2:]
		} else if strings.HasPrefix(pattern, `\#`) {
			pattern = "#" + pattern[2:]
		}
		re := ignorePkgMakeRegex(pattern)
		if re == nil {
			continue
		}
		ig.rules = append(ig.rules, ignorePkgRule{negative: negative, regex: re})
	}
	ig.cache = nil
}

func (ig *ignorePkg) testOne(path string) ignorePkgResult {
	var r ignorePkgResult
	text := jsregex.TextFromString(path)
	for _, rule := range ig.rules {
		if (r.unignored == rule.negative && r.ignored != r.unignored) || (rule.negative && !r.ignored && !r.unignored) {
			continue
		}
		if matched, err := rule.regex.Test(text); err == nil && matched {
			r.ignored = !rule.negative
			r.unignored = rule.negative
		}
	}
	return r
}

// test ports Ignore#_t: a path is ignored when a folder that contains it
// is ignored, or else by its own rules.
func (ig *ignorePkg) test(path string, slices []string) ignorePkgResult {
	if ig.cache == nil {
		ig.cache = map[string]ignorePkgResult{}
	}
	if r, ok := ig.cache[path]; ok {
		return r
	}
	if slices == nil {
		slices = strings.Split(path, "/")
	}
	slices = slices[:len(slices)-1]
	if len(slices) == 0 {
		r := ig.testOne(path)
		ig.cache[path] = r
		return r
	}
	parent := ig.test(strings.Join(slices, "/")+"/", slices)
	r := parent
	if !parent.ignored {
		r = ig.testOne(path)
	}
	ig.cache[path] = r
	return r
}

// ignores ports Ignore#ignores.
func (ig *ignorePkg) ignores(path string) bool {
	return ig.test(path, nil).ignored
}
