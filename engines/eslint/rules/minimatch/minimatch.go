// Package minimatch matches paths against glob patterns as the minimatch
// npm package (9.0) does with its default options or with the dot option,
// for the rules that use it: the "adapters" options of
// @lwc/lwc/no-unknown-wire-adapters and no-unexpected-wire-adapter-usages
// and the "whitelist" option of @lwc/lwc-platform/no-inline-disable.
//
// It supports negation ("!" at the start), comments ("#" at the start),
// brace expansion ("{a,b}", "{1..3}", "{a..c}"), "*", "?", "**" as a whole
// path segment, character classes ("[a-z]", "[!a]", "[^a]", "[[:alpha:]]")
// and the extglobs "@(...)", "?(...)", "*(...)", "+(...)" and "!(...)". A
// segment that starts with "." is matched only by a pattern segment that
// starts with a literal "." unless Dot is set; "." and ".." are matched
// only literally. Patterns are matched segment by segment with
// backtracking instead of minimatch's regular expressions; the tests
// compare the results with minimatch's.
package minimatch

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Options are the minimatch options this port supports.
type Options struct {
	Dot bool
}

// Pattern is a compiled pattern.
type Pattern struct {
	negate  bool
	comment bool
	empty   bool
	set     [][]segment
	options Options
}

type segment struct {
	globstar bool
	literal  *string
	nodes    []node
}

type nodeKind int

const (
	nodeLiteral nodeKind = iota
	nodeAny              // ?
	nodeStar             // *
	nodeClass            // [...]
	nodeExt              // @( ?( *( +( !(
)

type node struct {
	kind nodeKind
	// nonEmpty is set for a star that is the only text between the
	// segment's boundaries and extglobs, which minimatch makes match at
	// least one character.
	nonEmpty bool
	text     string
	class    *charClass
	extType  byte
	alts     [][]node
}

type charClass struct {
	negate bool
	ranges [][2]rune
	tests  []func(rune) bool
}

func (c *charClass) matches(r rune) bool {
	in := false
	for _, rg := range c.ranges {
		if r >= rg[0] && r <= rg[1] {
			in = true
			break
		}
	}
	if !in {
		for _, t := range c.tests {
			if t(r) {
				in = true
				break
			}
		}
	}
	return in != c.negate
}

// New compiles a pattern.
func New(pattern string, options Options) *Pattern {
	p := &Pattern{options: options}
	if strings.HasPrefix(pattern, "#") {
		p.comment = true
		return p
	}
	if pattern == "" {
		p.empty = true
		return p
	}
	for strings.HasPrefix(pattern, "!") {
		p.negate = !p.negate
		pattern = pattern[1:]
	}
	for _, expanded := range expandBraces(pattern) {
		var parts []segment
		for _, part := range strings.Split(expanded, "/") {
			parts = append(parts, compileSegment(part))
		}
		p.set = append(p.set, parts)
	}
	return p
}

// Match reports whether a path matches the pattern.
func (p *Pattern) Match(path string) bool {
	if p.comment {
		return false
	}
	if p.empty {
		return path == ""
	}
	if path == "/" {
		return false
	}
	file := strings.Split(path, "/")
	for _, pattern := range p.set {
		if p.matchOne(file, pattern) {
			return !p.negate
		}
	}
	return p.negate
}

// Match compiles a pattern and matches a path against it.
func Match(path, pattern string, options Options) bool {
	return New(pattern, options).Match(path)
}

func (p *Pattern) matchOne(file []string, pattern []segment) bool {
	fi, pi := 0, 0
	for ; fi < len(file) && pi < len(pattern); fi, pi = fi+1, pi+1 {
		seg := pattern[pi]
		f := file[fi]
		if seg.globstar {
			if pi+1 == len(pattern) {
				for ; fi < len(file); fi++ {
					if file[fi] == "." || file[fi] == ".." || (!p.options.Dot && strings.HasPrefix(file[fi], ".")) {
						return false
					}
				}
				return true
			}
			for fr := fi; fr < len(file); fr++ {
				if p.matchOne(file[fr:], pattern[pi+1:]) {
					return true
				}
				swallowee := file[fr]
				if swallowee == "." || swallowee == ".." || (!p.options.Dot && strings.HasPrefix(swallowee, ".")) {
					break
				}
			}
			return false
		}
		if !p.matchSegment(seg, f) {
			return false
		}
	}
	if fi == len(file) && pi == len(pattern) {
		return true
	}
	if fi == len(file) {
		return false
	}
	return fi == len(file)-1 && file[fi] == ""
}

func (p *Pattern) matchSegment(seg segment, f string) bool {
	if seg.literal != nil {
		return f == *seg.literal
	}
	if f == "." || f == ".." {
		return false
	}
	startsWithDot := len(seg.nodes) > 0 && seg.nodes[0].kind == nodeLiteral && strings.HasPrefix(seg.nodes[0].text, ".")
	if !p.options.Dot && strings.HasPrefix(f, ".") && !startsWithDot {
		return false
	}
	return matchNodes(seg.nodes, []rune(f), 0, nil)
}

// matchNodes matches nodes at s[i:], followed by the continuation rest,
// which must consume the remainder of s.
func matchNodes(nodes []node, s []rune, i int, rest func(int) bool) bool {
	if len(nodes) == 0 {
		if rest == nil {
			return i == len(s)
		}
		return rest(i)
	}
	n := nodes[0]
	next := func(j int) bool { return matchNodes(nodes[1:], s, j, rest) }
	switch n.kind {
	case nodeLiteral:
		lit := []rune(n.text)
		if i+len(lit) > len(s) || string(s[i:i+len(lit)]) != n.text {
			return false
		}
		return next(i + len(lit))
	case nodeAny:
		if i >= len(s) {
			return false
		}
		return next(i + 1)
	case nodeClass:
		if i >= len(s) || !n.class.matches(s[i]) {
			return false
		}
		return next(i + 1)
	case nodeStar:
		start := i
		if n.nonEmpty {
			start++
		}
		for j := start; j <= len(s); j++ {
			if next(j) {
				return true
			}
		}
		return false
	case nodeExt:
		return matchExt(n, s, i, next)
	}
	return false
}

func matchExt(n node, s []rune, i int, next func(int) bool) bool {
	matchAltsTo := func(start int, k func(int) bool) bool {
		for _, alt := range n.alts {
			if matchNodes(alt, s, start, k) {
				return true
			}
		}
		return false
	}
	switch n.extType {
	case '@':
		return matchAltsTo(i, next)
	case '?':
		return next(i) || matchAltsTo(i, next)
	case '*', '+':
		var repeat func(start int, count int) bool
		repeat = func(start, count int) bool {
			if (count > 0 || n.extType == '*') && next(start) {
				return true
			}
			return matchAltsTo(start, func(j int) bool {
				if j == start {
					return false
				}
				return repeat(j, count+1)
			})
		}
		return repeat(i, 0)
	case '!':
		// minimatch: (?:(?!(?:alts)rest$)[^/]*?) followed by rest.
		if matchAltsTo(i, next) {
			return false
		}
		for j := i; j <= len(s); j++ {
			if next(j) {
				return true
			}
		}
		return false
	}
	return false
}

func compileSegment(part string) segment {
	if part == "**" {
		return segment{globstar: true}
	}
	nodes, magic := parseNodes(part, 0, false)
	if !magic {
		lit := unescape(part)
		return segment{literal: &lit}
	}
	merged := mergeStars(nodes.nodes)
	for i := range merged {
		if merged[i].kind == nodeStar && (i == 0 || merged[i-1].kind == nodeExt) && (i == len(merged)-1 || merged[i+1].kind == nodeExt) {
			merged[i].nonEmpty = true
		}
	}
	return segment{nodes: merged}
}

func mergeStars(nodes []node) []node {
	var out []node
	for _, n := range nodes {
		if n.kind == nodeStar && len(out) > 0 && out[len(out)-1].kind == nodeStar {
			continue
		}
		if n.kind == nodeLiteral && len(out) > 0 && out[len(out)-1].kind == nodeLiteral {
			out[len(out)-1].text += n.text
			continue
		}
		if n.kind == nodeExt {
			for k, alt := range n.alts {
				n.alts[k] = mergeStars(alt)
			}
		}
		out = append(out, n)
	}
	return out
}

func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

type parsed struct {
	nodes []node
	end   int
	alts  [][]node
}

// parseNodes parses s from i. Inside an extglob it stops at the closing
// parenthesis and splits alternatives at "|".
func parseNodes(s string, i int, inExt bool) (parsed, bool) {
	var res parsed
	var cur []node
	magic := false
	addLit := func(text string) { cur = append(cur, node{kind: nodeLiteral, text: text}) }
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			_, size := utf8.DecodeRuneInString(s[i+1:])
			addLit(s[i+1 : i+1+size])
			i += 1 + size
			continue
		case inExt && c == '|':
			res.alts = append(res.alts, cur)
			cur = nil
			i++
			continue
		case inExt && c == ')':
			res.alts = append(res.alts, cur)
			res.end = i + 1
			return res, true
		case strings.IndexByte("@?*+!", c) >= 0 && i+1 < len(s) && s[i+1] == '(':
			sub, ok := parseNodes(s, i+2, true)
			if ok {
				cur = append(cur, node{kind: nodeExt, extType: c, alts: sub.alts})
				magic = true
				i = sub.end
				continue
			}
		case c == '*':
			cur = append(cur, node{kind: nodeStar})
			magic = true
			i++
			continue
		case c == '?':
			cur = append(cur, node{kind: nodeAny})
			magic = true
			i++
			continue
		case c == '[':
			if class, end, ok := parseClass(s, i); ok {
				cur = append(cur, node{kind: nodeClass, class: class})
				magic = true
				i = end
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		addLit(s[i : i+size])
		i += size
	}
	if inExt {
		return res, false
	}
	res.nodes = cur
	return res, magic
}

var posixClasses = map[string]func(rune) bool{
	"alnum":  func(r rune) bool { return isAlpha(r) || (r >= '0' && r <= '9') },
	"alpha":  isAlpha,
	"ascii":  func(r rune) bool { return r <= 0x7f },
	"blank":  func(r rune) bool { return r == ' ' || r == '\t' },
	"cntrl":  func(r rune) bool { return r < 0x20 || r == 0x7f },
	"digit":  func(r rune) bool { return r >= '0' && r <= '9' },
	"graph":  func(r rune) bool { return r > 0x20 && r < 0x7f },
	"lower":  func(r rune) bool { return r >= 'a' && r <= 'z' },
	"print":  func(r rune) bool { return r >= 0x20 && r < 0x7f },
	"punct":  func(r rune) bool { return strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", r) },
	"space":  func(r rune) bool { return strings.ContainsRune(" \t\r\n\v\f", r) },
	"upper":  func(r rune) bool { return r >= 'A' && r <= 'Z' },
	"word":   func(r rune) bool { return isAlpha(r) || (r >= '0' && r <= '9') || r == '_' },
	"xdigit": func(r rune) bool { return strings.ContainsRune("0123456789abcdefABCDEF", r) },
}

func isAlpha(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

func parseClass(s string, start int) (*charClass, int, bool) {
	i := start + 1
	class := &charClass{}
	if i < len(s) && (s[i] == '!' || s[i] == '^') {
		class.negate = true
		i++
	}
	first := true
	for i < len(s) {
		c := s[i]
		if c == ']' && !first {
			return class, i + 1, true
		}
		first = false
		if c == '[' && i+1 < len(s) && s[i+1] == ':' {
			if end := strings.Index(s[i+2:], ":]"); end >= 0 {
				if test, ok := posixClasses[s[i+2:i+2+end]]; ok {
					class.tests = append(class.tests, test)
					i += 2 + end + 2
					continue
				}
			}
		}
		lo, size := utf8.DecodeRuneInString(s[i:])
		if c == '\\' && i+1 < len(s) {
			lo, size = utf8.DecodeRuneInString(s[i+1:])
			size++
		}
		i += size
		hi := lo
		if i+1 < len(s) && s[i] == '-' && s[i+1] != ']' {
			r, sz := utf8.DecodeRuneInString(s[i+1:])
			if s[i+1] == '\\' && i+2 < len(s) {
				r, sz = utf8.DecodeRuneInString(s[i+2:])
				sz++
			}
			hi = r
			i += 1 + sz
		}
		if hi >= lo {
			class.ranges = append(class.ranges, [2]rune{lo, hi})
		}
	}
	return nil, 0, false
}

// expandBraces ports the brace-expansion package: "a{b,c}d" gives "abd"
// and "acd"; "{1..3}" gives "1", "2" and "3".
func expandBraces(s string) []string {
	if strings.HasPrefix(s, "{}") {
		s = `\{\}` + s[2:]
	}
	return expandBracesInner(s, true)
}

func expandBracesInner(s string, top bool) []string {
	open, close := findBalancedBraces(s)
	if open < 0 {
		return []string{s}
	}
	pre, body, post := s[:open], s[open+1:close], s[close+1:]
	if strings.HasSuffix(pre, "$") {
		var out []string
		for _, p := range expandBracesInner(post, false) {
			out = append(out, pre+"{"+body+"}"+p)
		}
		return out
	}
	posts := []string{""}
	if post != "" {
		posts = expandBracesInner(post, false)
	}
	var items []string
	if seq := expandSequence(body); seq != nil {
		items = seq
	} else {
		parts := splitTopLevelCommas(body)
		if len(parts) == 1 {
			// "{a}" is literal, but its inside and the rest are expanded.
			inner := expandBracesInner(parts[0], false)
			var out []string
			for _, in := range inner {
				for _, p := range posts {
					out = append(out, pre+"{"+in+"}"+p)
				}
			}
			return out
		}
		for _, part := range parts {
			items = append(items, expandBracesInner(part, false)...)
		}
	}
	var out []string
	for _, item := range items {
		for _, p := range posts {
			out = append(out, pre+item+p)
		}
	}
	return out
}

func findBalancedBraces(s string) (int, int) {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] != '{' {
			continue
		}
		depth := 0
		for j := i; j < len(s); j++ {
			if s[j] == '\\' {
				j++
				continue
			}
			switch s[j] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return i, j
				}
			}
		}
		return -1, -1
	}
	return -1, -1
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[last:i])
				last = i + 1
			}
		}
	}
	return append(parts, s[last:])
}

func expandSequence(body string) []string {
	parts := strings.Split(body, "..")
	if len(parts) != 2 && len(parts) != 3 {
		return nil
	}
	step := 1
	if len(parts) == 3 {
		n, err := strconv.Atoi(parts[2])
		if err != nil {
			return nil
		}
		if n < 0 {
			n = -n
		}
		if n == 0 {
			n = 1
		}
		step = n
	}
	a, errA := strconv.Atoi(parts[0])
	b, errB := strconv.Atoi(parts[1])
	if errA == nil && errB == nil {
		var out []string
		width := 0
		if (len(parts[0]) > 1 && strings.HasPrefix(strings.TrimPrefix(parts[0], "-"), "0")) || (len(parts[1]) > 1 && strings.HasPrefix(strings.TrimPrefix(parts[1], "-"), "0")) {
			width = max(len(parts[0]), len(parts[1]))
		}
		format := func(n int) string {
			s := strconv.Itoa(n)
			if width > 0 {
				neg := n < 0
				if neg {
					s = s[1:]
				}
				for len(s) < width-btoi(neg) {
					s = "0" + s
				}
				if neg {
					s = "-" + s
				}
			}
			return s
		}
		if a <= b {
			for n := a; n <= b; n += step {
				out = append(out, format(n))
			}
		} else {
			for n := a; n >= b; n -= step {
				out = append(out, format(n))
			}
		}
		return out
	}
	if len(parts[0]) == 1 && len(parts[1]) == 1 {
		x, y := rune(parts[0][0]), rune(parts[1][0])
		var out []string
		if x <= y {
			for c := x; c <= y; c += rune(step) {
				if c == '\\' {
					out = append(out, "")
					continue
				}
				out = append(out, string(c))
			}
		} else {
			for c := x; c >= y; c -= rune(step) {
				if c == '\\' {
					out = append(out, "")
					continue
				}
				out = append(out, string(c))
			}
		}
		return out
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
