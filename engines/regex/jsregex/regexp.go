// Package jsregex implements JavaScript regular expressions on top of
// github.com/dlclark/regexp2.  A pattern is parsed with the ECMAScript
// grammar (including the Annex B extensions that V8 accepts without the u
// flag), checked with the error messages V8 reports, and translated to an
// equivalent regexp2 pattern in which every character class, case
// insensitive character, anchor and word boundary is spelled out
// explicitly.  Matching runs on UTF-16 code units, or on code points with
// the u or v flag, and reports indices in UTF-16 code units, as JavaScript
// does.
package jsregex

import (
	"fmt"
	"strings"

	"github.com/dlclark/regexp2"
)

type flags struct {
	hasIndices, global, ignoreCase, multiline, dotAll, unicode, unicodeSets, sticky bool
}

func (f flags) String() string {
	var b strings.Builder
	for _, p := range []struct {
		set bool
		ch  byte
	}{{f.hasIndices, 'd'}, {f.global, 'g'}, {f.ignoreCase, 'i'}, {f.multiline, 'm'}, {f.dotAll, 's'}, {f.unicode, 'u'}, {f.unicodeSets, 'v'}, {f.sticky, 'y'}} {
		if p.set {
			b.WriteByte(p.ch)
		}
	}
	return b.String()
}

func parseFlags(s string) (flags, bool) {
	var f flags
	for _, r := range s {
		var p *bool
		switch r {
		case 'd':
			p = &f.hasIndices
		case 'g':
			p = &f.global
		case 'i':
			p = &f.ignoreCase
		case 'm':
			p = &f.multiline
		case 's':
			p = &f.dotAll
		case 'u':
			p = &f.unicode
		case 'v':
			p = &f.unicodeSets
		case 'y':
			p = &f.sticky
		default:
			return f, false
		}
		if *p {
			return f, false
		}
		*p = true
	}
	if f.unicode && f.unicodeSets {
		return f, false
	}
	return f, true
}

// RegExp is a compiled JavaScript regular expression.  It is safe for
// concurrent use; it has no lastIndex state.
type RegExp struct {
	pattern string
	flags   flags
	re      *regexp2.Regexp
	// groupNames[i] is the name of capture group i, or "" when unnamed.
	groupNames     []string
	hasNamedGroups bool
	// translated is the regexp2 pattern, for diagnostics.
	translated string
}

// New compiles pattern with flags as new RegExp(pattern, flags) does.  The
// error messages are those of V8, such as
// "Invalid regular expression: /a(/: Unterminated group" and
// "Invalid flags supplied to RegExp constructor 'gg'".
func New(pattern, flagString string) (*RegExp, error) {
	f, ok := parseFlags(flagString)
	if !ok {
		return nil, fmt.Errorf("Invalid flags supplied to RegExp constructor '%s'", flagString)
	}
	wrap := func(err error) error {
		return fmt.Errorf("Invalid regular expression: /%s/%s: %s", pattern, f.String(), err.Error())
	}
	c := newCompiler(pattern, f)
	c.scanCaptures()
	c.reset(f)
	if _, err := c.compile(); err != nil {
		return nil, wrap(err)
	}
	c.knownNames = map[string][]int{}
	for i, name := range c.groupNames {
		if name != "" {
			c.knownNames[name] = append(c.knownNames[name], i)
		}
	}
	c.resolveNames = true
	c.reset(f)
	translated, err := c.compile()
	if err != nil {
		return nil, wrap(err)
	}
	if f.sticky {
		translated = `\G(?:` + translated + `)`
	}
	re, err := regexp2.Compile(translated, regexp2.ECMAScript)
	if err != nil {
		return nil, wrap(err)
	}
	return &RegExp{
		pattern:        pattern,
		flags:          f,
		re:             re,
		groupNames:     c.groupNames,
		hasNamedGroups: len(c.knownNames) > 0,
		translated:     translated,
	}, nil
}

// MustNew is New for patterns known to be valid.
func MustNew(pattern, flagString string) *RegExp {
	r, err := New(pattern, flagString)
	if err != nil {
		panic(err)
	}
	return r
}

// Source returns the source property: the pattern with '/' and line
// terminators escaped, or "(?:)" for an empty pattern.
func (r *RegExp) Source() string {
	return EscapeSource(r.pattern)
}

// Flags returns the flags in the order JavaScript reports them.
func (r *RegExp) Flags() string {
	return r.flags.String()
}

// String returns what RegExp.prototype.toString returns: /source/flags.
func (r *RegExp) String() string {
	return "/" + r.Source() + "/" + r.Flags()
}

// Global reports whether the g flag is set.
func (r *RegExp) Global() bool { return r.flags.global }

// Sticky reports whether the y flag is set.
func (r *RegExp) Sticky() bool { return r.flags.sticky }

// GroupCount returns the number of capture groups.
func (r *RegExp) GroupCount() int { return len(r.groupNames) - 1 }

// HasNamedGroups reports whether the pattern has a named group, in which
// case a match has a groups object.
func (r *RegExp) HasNamedGroups() bool { return r.hasNamedGroups }

func (r *RegExp) unicodeMode() bool { return r.flags.unicode || r.flags.unicodeSets }

func isLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

// EscapeSource escapes a pattern as V8 does for the source property.
func EscapeSource(pattern string) string {
	if pattern == "" {
		return "(?:)"
	}
	src := []rune(pattern)
	var b strings.Builder
	inClass := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		switch {
		case ch == '\\':
			if i+1 < len(src) && isLineTerminator(src[i+1]) {
				continue
			}
			b.WriteRune(ch)
			if i+1 < len(src) {
				i++
				b.WriteRune(src[i])
			}
		case ch == '/' && !inClass:
			b.WriteString(`\/`)
		case ch == '[':
			inClass = true
			b.WriteRune(ch)
		case ch == ']':
			inClass = false
			b.WriteRune(ch)
		case ch == '\n':
			b.WriteString(`\n`)
		case ch == '\r':
			b.WriteString(`\r`)
		case ch == 0x2028:
			b.WriteString(` `)
		case ch == 0x2029:
			b.WriteString(` `)
		default:
			b.WriteRune(ch)
		}
	}
	return b.String()
}

// Match is the result of a successful match.
type Match struct {
	text  *Text
	re    *RegExp
	spans [][2]int
}

// Index returns the code unit index where the match starts.
func (m *Match) Index() int { return m.spans[0][0] }

// End returns the code unit index where the match ends.
func (m *Match) End() int { return m.spans[0][1] }

// Span returns the code unit indices of capture group i (0 for the whole
// match), and false when the group did not participate in the match.
func (m *Match) Span(i int) (int, int, bool) {
	if i < 0 || i >= len(m.spans) || m.spans[i][0] < 0 {
		return 0, 0, false
	}
	return m.spans[i][0], m.spans[i][1], true
}

// Group returns the code units of capture group i, and false when the
// group did not participate in the match (its value is undefined).
func (m *Match) Group(i int) ([]uint16, bool) {
	start, end, ok := m.Span(i)
	if !ok {
		return nil, false
	}
	return m.text.units[start:end], true
}

// GroupString is Group converted to a Go string.
func (m *Match) GroupString(i int) (string, bool) {
	units, ok := m.Group(i)
	if !ok {
		return "", false
	}
	return UnitsToString(units), true
}

// NamedGroup returns the value of match.groups[name]: the code units of the
// participating group with that name, and false when no such group
// participated.
func (m *Match) NamedGroup(name string) ([]uint16, bool) {
	for i, n := range m.re.groupNames {
		if n == name {
			if units, ok := m.Group(i); ok {
				return units, true
			}
		}
	}
	return nil, false
}

// ExecAt runs the expression on t as RegExp.prototype.exec does when the
// lastIndex property is lastIndex.  Without the g and y flags the search
// starts at 0.  It returns nil when there is no match.
func (r *RegExp) ExecAt(t *Text, lastIndex int) (*Match, error) {
	if !r.flags.global && !r.flags.sticky {
		lastIndex = 0
	}
	if lastIndex > t.Len() {
		return nil, nil
	}
	unicodeMode := r.unicodeMode()
	runes := t.runesFor(unicodeMode)
	start := lastIndex
	if unicodeMode {
		start = t.codePointIndex(lastIndex)
	}
	m, err := r.re.FindRunesMatchStartingAt(runes, start)
	if err != nil || m == nil {
		return nil, err
	}
	if r.flags.sticky && m.Index != start {
		return nil, nil
	}
	toUnits := func(i int) int {
		if unicodeMode {
			return t.unitIndex[i]
		}
		return i
	}
	spans := make([][2]int, len(r.groupNames))
	for i := range spans {
		g := m.GroupByNumber(i)
		if g == nil || len(g.Captures) == 0 {
			spans[i] = [2]int{-1, -1}
			continue
		}
		spans[i] = [2]int{toUnits(g.Index), toUnits(g.Index + g.Length)}
	}
	return &Match{text: t, re: r, spans: spans}, nil
}

// Test is RegExp.prototype.test with lastIndex 0.
func (r *RegExp) Test(t *Text) (bool, error) {
	m, err := r.ExecAt(t, 0)
	return m != nil, err
}

// AdvanceStringIndex returns the index after the character at index, as
// the specification operation of that name does.
func AdvanceStringIndex(t *Text, index int, unicodeMode bool) int {
	if !unicodeMode || index+1 >= t.Len() {
		return index + 1
	}
	if isHighSurrogate(rune(t.units[index])) && isLowSurrogate(rune(t.units[index+1])) {
		return index + 2
	}
	return index + 1
}

// MatchAll returns the matches String.prototype.matchAll returns for a
// global expression, or the successive matches of exec for a sticky one.
func (r *RegExp) MatchAll(t *Text) ([]*Match, error) {
	var matches []*Match
	lastIndex := 0
	for lastIndex <= t.Len() {
		m, err := r.ExecAt(t, lastIndex)
		if err != nil {
			return nil, err
		}
		if m == nil {
			break
		}
		matches = append(matches, m)
		if !r.flags.global {
			break
		}
		lastIndex = m.End()
		if m.End() == m.Index() {
			lastIndex = AdvanceStringIndex(t, lastIndex, r.unicodeMode())
		}
	}
	return matches, nil
}

// ReplaceFirst returns t with the first match after index 0 replaced, as
// String.prototype.replace does with a non-global expression and a
// replacement string, including the $ patterns of GetSubstitution.
func (r *RegExp) ReplaceFirst(t *Text, replacement []uint16) ([]uint16, error) {
	m, err := r.ExecAt(t, 0)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return append([]uint16(nil), t.units...), nil
	}
	out := append([]uint16(nil), t.units[:m.Index()]...)
	out = append(out, m.substitution(replacement)...)
	return append(out, t.units[m.End():]...), nil
}

func (m *Match) substitution(replacement []uint16) []uint16 {
	var out []uint16
	groupCount := len(m.spans) - 1
	for i := 0; i < len(replacement); i++ {
		c := replacement[i]
		if c != '$' || i+1 >= len(replacement) {
			out = append(out, c)
			continue
		}
		next := replacement[i+1]
		switch {
		case next == '$':
			out = append(out, '$')
			i++
		case next == '&':
			units, _ := m.Group(0)
			out = append(out, units...)
			i++
		case next == '`':
			out = append(out, m.text.units[:m.Index()]...)
			i++
		case next == '\'':
			out = append(out, m.text.units[m.End():]...)
			i++
		case next >= '0' && next <= '9':
			digits := 1
			n := int(next - '0')
			if i+2 < len(replacement) && replacement[i+2] >= '0' && replacement[i+2] <= '9' {
				two := n*10 + int(replacement[i+2]-'0')
				if two >= 1 && two <= groupCount {
					n, digits = two, 2
				}
			}
			if n < 1 || n > groupCount {
				out = append(out, c)
				continue
			}
			units, _ := m.Group(n)
			out = append(out, units...)
			i += digits
		case next == '<':
			if !m.re.hasNamedGroups {
				out = append(out, c)
				continue
			}
			end := -1
			for j := i + 2; j < len(replacement); j++ {
				if replacement[j] == '>' {
					end = j
					break
				}
			}
			if end < 0 {
				out = append(out, c)
				continue
			}
			name := UnitsToString(replacement[i+2 : end])
			units, _ := m.NamedGroup(name)
			out = append(out, units...)
			i = end
		default:
			out = append(out, c)
		}
	}
	return out
}
