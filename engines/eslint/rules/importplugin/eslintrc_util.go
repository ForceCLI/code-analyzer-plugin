package importplugin

import (
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// eslintrcReplace ports String.prototype.replace with a regular expression of
// the pattern and flags and a replacer function, which gets the match and
// its offset. With the g flag every match is replaced.
func eslintrcReplace(pattern, flags, s string, replacer func(m *jsregex.Match, offset int) string) string {
	re := jsregex.MustNew(pattern, flags)
	text := jsregex.TextFromString(s)
	units := text.Units()
	matches, err := re.MatchAll(text)
	if err != nil {
		return s
	}
	var out []uint16
	last := 0
	for _, m := range matches {
		out = append(out, units[last:m.Index()]...)
		out = append(out, utf16.Encode([]rune(replacer(m, m.Index())))...)
		last = m.End()
	}
	out = append(out, units[last:]...)
	return string(utf16.Decode(out))
}

// eslintrcGroup returns a group of a match, and whether it took part in it.
func eslintrcGroup(m *jsregex.Match, i int) (string, bool) {
	return m.GroupString(i)
}

// eslintrcTest ports RegExp.prototype.test of a new expression.
func eslintrcTest(pattern, flags, s string) bool {
	matched, err := jsregex.MustNew(pattern, flags).Test(jsregex.TextFromString(s))
	return err == nil && matched
}

// eslintrcGlobParent ports glob-parent 6.0.2 on POSIX systems: the folder of a
// glob pattern before its first glob segment.
func eslintrcGlobParent(str string) string {
	if eslintrcIsEnclosure(str) {
		str += "/"
	}
	str += "a"
	for {
		str = posixDirname(str)
		if !eslintrcIsGlobby(str) {
			break
		}
	}
	return eslintrcReplace(`\\([!*?|[\](){}])`, "g", str, func(m *jsregex.Match, _ int) string {
		g, _ := m.GroupString(1)
		return g
	})
}

func eslintrcIsEnclosure(str string) bool {
	if str == "" {
		return false
	}
	var start string
	switch str[len(str)-1] {
	case '}':
		start = "{"
	case ']':
		start = "["
	default:
		return false
	}
	found := strings.Index(str, start)
	if found < 0 {
		return false
	}
	return strings.Contains(str[found+1:len(str)-1], "/")
}

func eslintrcIsGlobby(str string) bool {
	if eslintrcTest(`\([^()]+$`, "", str) {
		return true
	}
	if str != "" && (str[0] == '{' || str[0] == '[') {
		return true
	}
	if eslintrcTest(`[^\\][{[]`, "", str) {
		return true
	}
	return isGlob(str)
}
