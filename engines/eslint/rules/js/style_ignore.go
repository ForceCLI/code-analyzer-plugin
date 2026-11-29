package js

import (
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file ports the gitignore pattern matching of the ignore package
// 5.3.2 (node-ignore), which no-restricted-imports uses for its
// patterns option, without the Windows path handling.

type ignoreReplacer struct {
	re      *jsregex.RegExp
	replace func(pattern string, groups []string, matched []bool, index int, str string) string
}

var (
	ignoreBlankLine            = jsregex.MustNew(`^\s+$`, "")
	ignoreInvalidTrailingSlash = jsregex.MustNew(`(?:[^\\]|^)\\$`, "")
	ignoreLeadingEscapedBang   = jsregex.MustNew(`^\\!`, "")
	ignoreLeadingEscapedHash   = jsregex.MustNew(`^\\#`, "")
	ignoreSplitCRLF            = jsregex.MustNew(`\r?\n`, "g")
	ignoreRegexpRange          = jsregex.MustNew(`([0-z])-([0-z])`, "g")
	ignoreSlashNotAtEnd        = jsregex.MustNew(`\/(?!$)`, "")
	ignoreEndsWithSlash        = jsregex.MustNew(`\/$`, "")
	ignoreEscapedStar          = jsregex.MustNew(`\\\*`, "g")
	ignoreReplacers            []ignoreReplacer
	ignoreRegexCache           = map[string]string{}
	// ignoreRegexCacheMu guards ignoreRegexCache, which rules running on
	// several files at once share.
	ignoreRegexCacheMu           sync.Mutex
	ignoreCleanRangeBackSlash    = func(s string) string { return s[:len(s)-len(s)%2] }
	ignoreSanitizeRangeReplacers = func(r string) string {
		return jsReplaceFunc(ignoreRegexpRange, r, func(g []string, _ []bool, _ int) string {
			if g[1][0] <= g[2][0] {
				return g[0]
			}
			return ""
		})
	}
)

func init() {
	add := func(pattern, flags string, f func(pattern string, g []string, matched []bool, index int, str string) string) {
		ignoreReplacers = append(ignoreReplacers, ignoreReplacer{jsregex.MustNew(pattern, flags), f})
	}
	add(`^\uFEFF`, "", func(string, []string, []bool, int, string) string { return "" })
	add(`((?:\\\\)*?)(\\?\s+)$`, "", func(_ string, g []string, _ []bool, _ int, _ string) string {
		if strings.HasPrefix(g[2], `\`) {
			return g[1] + " "
		}
		return g[1]
	})
	add(`(\\+?)\s`, "g", func(_ string, g []string, _ []bool, _ int, _ string) string {
		return g[1][:len(g[1])-len(g[1])%2] + " "
	})
	add(`[\\$.|*+(){^]`, "g", func(_ string, g []string, _ []bool, _ int, _ string) string { return `\` + g[0] })
	add(`(?!\\)\?`, "g", func(string, []string, []bool, int, string) string { return `[^/]` })
	add(`^\/`, "", func(string, []string, []bool, int, string) string { return `^` })
	add(`\/`, "g", func(string, []string, []bool, int, string) string { return `\/` })
	add(`^\^*\\\*\\\*\\\/`, "", func(string, []string, []bool, int, string) string { return `^(?:.*\/)?` })
	add(`^(?=[^^])`, "", func(pattern string, _ []string, _ []bool, _ int, _ string) string {
		if !jsTest(ignoreSlashNotAtEnd, pattern) {
			return `(?:^|\/)`
		}
		return `^`
	})
	add(`\\\/\\\*\\\*(?=\\\/|$)`, "g", func(_ string, _ []string, _ []bool, index int, str string) string {
		if index+6 < jsvalue.UTF16Len(str) {
			return `(?:\/[^\/]+)*`
		}
		return `\/.+`
	})
	add(`(^|[^\\]+)(\\\*)+(?=.+)`, "g", func(_ string, g []string, _ []bool, _ int, _ string) string {
		return g[1] + jsReplaceAll(ignoreEscapedStar, g[2], `[^\/]*`)
	})
	add(`\\\\\\(?=[$.|*+(){^])`, "g", func(string, []string, []bool, int, string) string { return `\` })
	add(`\\\\`, "g", func(string, []string, []bool, int, string) string { return `\` })
	add(`(\\)?\[([^\]/]*?)(\\*)($|\])`, "g", func(_ string, g []string, matched []bool, _ int, _ string) string {
		leadEscape, rangeText, endEscape, closing := g[1], g[2], g[3], g[4]
		if matched[1] && leadEscape == `\` {
			return `\[` + rangeText + ignoreCleanRangeBackSlash(endEscape) + closing
		}
		if closing == "]" && len(endEscape)%2 == 0 {
			return "[" + ignoreSanitizeRangeReplacers(rangeText) + endEscape + "]"
		}
		return "[]"
	})
	add(`(?:[^*])$`, "", func(_ string, g []string, _ []bool, _ int, _ string) string {
		if jsTest(ignoreEndsWithSlash, g[0]) {
			return g[0] + "$"
		}
		return g[0] + `(?=$|\/$)`
	})
	add(`(\^|\\\/)?\\\*$`, "", func(_ string, g []string, matched []bool, _ int, _ string) string {
		prefix := `[^/]*`
		if matched[1] && g[1] != "" {
			prefix = g[1] + `[^/]+`
		}
		return prefix + `(?=$|\/$)`
	})
}

type ignoreRule struct {
	negative bool
	regex    *jsregex.RegExp
}

// ignoreMatcher is an Ignore instance of the ignore package with
// allowRelativePaths.
type ignoreMatcher struct {
	rules      []ignoreRule
	ignoreCase bool
	cache      map[string]ignoreResult
}

type ignoreResult struct{ ignored, unignored bool }

func newIgnoreMatcher(ignoreCase bool) *ignoreMatcher {
	return &ignoreMatcher{ignoreCase: ignoreCase, cache: map[string]ignoreResult{}}
}

func ignoreMakeRegex(pattern string, ignoreCase bool) *jsregex.RegExp {
	ignoreRegexCacheMu.Lock()
	defer ignoreRegexCacheMu.Unlock()
	source, ok := ignoreRegexCache[pattern]
	if !ok {
		source = pattern
		for _, r := range ignoreReplacers {
			current := source
			source = jsReplaceFunc(r.re, current, func(g []string, matched []bool, index int) string {
				return r.replace(pattern, g, matched, index, current)
			})
		}
		ignoreRegexCache[pattern] = source
	}
	flags := ""
	if ignoreCase {
		flags = "i"
	}
	re, err := jsregex.New(source, flags)
	if err != nil {
		return nil
	}
	return re
}

// add adds patterns, as Ignore.add does with a string or an array of
// strings.
func (m *ignoreMatcher) add(patterns []string) {
	for _, p := range patterns {
		for _, pattern := range splitJS(ignoreSplitCRLF, p) {
			if pattern == "" || jsTest(ignoreBlankLine, pattern) || jsTest(ignoreInvalidTrailingSlash, pattern) || strings.HasPrefix(pattern, "#") {
				continue
			}
			negative := false
			if strings.HasPrefix(pattern, "!") {
				negative = true
				pattern = pattern[1:]
			}
			pattern = jsReplaceAll(ignoreLeadingEscapedBang, pattern, "!")
			pattern = jsReplaceAll(ignoreLeadingEscapedHash, pattern, "#")
			m.rules = append(m.rules, ignoreRule{negative: negative, regex: ignoreMakeRegex(pattern, m.ignoreCase)})
		}
	}
	m.cache = map[string]ignoreResult{}
}

func (m *ignoreMatcher) testOne(path string) ignoreResult {
	var r ignoreResult
	for _, rule := range m.rules {
		if (r.unignored == rule.negative && r.ignored != r.unignored) || (rule.negative && !r.ignored && !r.unignored) {
			continue
		}
		if rule.regex != nil && jsTest(rule.regex, path) {
			r.ignored = !rule.negative
			r.unignored = rule.negative
		}
	}
	return r
}

func (m *ignoreMatcher) t(path string, slices []string) ignoreResult {
	if r, ok := m.cache[path]; ok {
		return r
	}
	if slices == nil {
		slices = strings.Split(path, "/")
	}
	slices = slices[:len(slices)-1]
	if len(slices) == 0 {
		r := m.testOne(path)
		m.cache[path] = r
		return r
	}
	parent := m.t(strings.Join(slices, "/")+"/", slices)
	r := parent
	if !parent.ignored {
		r = m.testOne(path)
	}
	m.cache[path] = r
	return r
}

// ignores reports whether a path matches the patterns.
func (m *ignoreMatcher) ignores(path string) bool {
	return m.t(path, nil).ignored
}
