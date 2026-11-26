package jsregex

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Error messages of the V8 regular expression parser.
const (
	errUnterminatedGroup          = "Unterminated group"
	errUnmatchedParen             = "Unmatched ')'"
	errEscapeAtEndOfPattern       = "\\ at end of pattern"
	errInvalidPropertyName        = "Invalid property name"
	errInvalidEscape              = "Invalid escape"
	errInvalidDecimalEscape       = "Invalid decimal escape"
	errInvalidUnicodeEscape       = "Invalid Unicode escape"
	errNothingToRepeat            = "Nothing to repeat"
	errLoneQuantifierBrackets     = "Lone quantifier brackets"
	errRangeOutOfOrder            = "numbers out of order in {} quantifier"
	errIncompleteQuantifier       = "Incomplete quantifier"
	errInvalidQuantifier          = "Invalid quantifier"
	errInvalidGroup               = "Invalid group"
	errMultipleFlagDashes         = "Multiple dashes in flag group"
	errRepeatedFlag               = "Repeated flag in flag group"
	errInvalidFlagGroup           = "Invalid flag group"
	errInvalidCaptureGroupName    = "Invalid capture group name"
	errDuplicateCaptureGroupName  = "Duplicate capture group name"
	errInvalidNamedReference      = "Invalid named reference"
	errInvalidNamedCaptureRef     = "Invalid named capture referenced"
	errInvalidClassEscape         = "Invalid class escape"
	errInvalidClassPropertyName   = "Invalid property name in character class"
	errInvalidCharacterClass      = "Invalid character class"
	errUnterminatedCharacterClass = "Unterminated character class"
	errOutOfOrderCharacterClass   = "Range out of order in character class"
	errInvalidClassSetOperation   = "Invalid set operation in character class"
	errInvalidCharacterInClass    = "Invalid character in character class"
	errUnsupportedClassStrings    = "Strings in character classes (\\q{...}) are not supported"
)

type syntaxError string

func (e syntaxError) Error() string { return string(e) }

type termKind int

const (
	termAtom termKind = iota
	termAssertion
	termLookahead
	termLookbehind
)

type altPosition struct {
	disjunction int
	alternative int
}

type compiler struct {
	src        []rune
	pos        int
	unicode    bool
	vmode      bool
	ignoreCase bool
	multiline  bool
	dotAll     bool
	maxChar    rune

	captureCount   int
	hasNamedGroups bool
	// groupNames[i] is the name of capture group i, or "" when unnamed.
	groupNames []string
	// namePositions records where each named group was found, to tell
	// whether two groups with the same name are in different alternatives.
	namePositions map[string][][]altPosition
	altStack      []altPosition
	disjunctions  int
	// resolveNames is false in the first pass, which only collects group
	// names so that \k may refer to a group defined later.
	resolveNames bool
	knownNames   map[string][]int
}

func newCompiler(pattern string, f flags) *compiler {
	c := &compiler{
		unicode:    f.unicode || f.unicodeSets,
		vmode:      f.unicodeSets,
		ignoreCase: f.ignoreCase,
		multiline:  f.multiline,
		dotAll:     f.dotAll,
	}
	if c.unicode {
		c.maxChar = unicode.MaxRune
		c.src = []rune(pattern)
	} else {
		c.maxChar = 0xFFFF
		for _, u := range utf16.Encode([]rune(pattern)) {
			c.src = append(c.src, rune(u))
		}
	}
	return c
}

func (c *compiler) reset(f flags) {
	c.pos = 0
	c.ignoreCase = f.ignoreCase
	c.multiline = f.multiline
	c.dotAll = f.dotAll
	c.groupNames = []string{""}
	c.namePositions = map[string][][]altPosition{}
	c.altStack = nil
	c.disjunctions = 0
}

func (c *compiler) eof() bool  { return c.pos >= len(c.src) }
func (c *compiler) peek() rune { return c.src[c.pos] }
func (c *compiler) peekAt(n int) rune {
	if c.pos+n < len(c.src) {
		return c.src[c.pos+n]
	}
	return -1
}

// scanCaptures counts the capture groups of the pattern as V8 does before
// it decides whether \N is a back reference, and notes whether the pattern
// has named groups.
func (c *compiler) scanCaptures() {
	count := 0
	src := c.src
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '[':
			for i++; i < len(src); i++ {
				if src[i] == '\\' {
					i++
				} else if src[i] == ']' {
					break
				}
			}
		case '(':
			if i+1 < len(src) && src[i+1] == '?' {
				if i+2 >= len(src) || src[i+2] != '<' {
					continue
				}
				if i+3 < len(src) && (src[i+3] == '=' || src[i+3] == '!') {
					continue
				}
				c.hasNamedGroups = true
			}
			count++
		}
	}
	c.captureCount = count
}

func (c *compiler) compile() (string, error) {
	var b strings.Builder
	if err := c.parseDisjunction(&b, false); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (c *compiler) parseDisjunction(b *strings.Builder, inGroup bool) error {
	c.disjunctions++
	position := altPosition{disjunction: c.disjunctions}
	c.altStack = append(c.altStack, position)
	defer func() { c.altStack = c.altStack[:len(c.altStack)-1] }()
	for {
		if err := c.parseAlternative(b); err != nil {
			return err
		}
		if c.eof() {
			if inGroup {
				return syntaxError(errUnterminatedGroup)
			}
			return nil
		}
		switch c.peek() {
		case '|':
			c.pos++
			b.WriteByte('|')
			c.altStack[len(c.altStack)-1].alternative++
		case ')':
			if !inGroup {
				return syntaxError(errUnmatchedParen)
			}
			return nil
		}
	}
}

func (c *compiler) parseAlternative(b *strings.Builder) error {
	for !c.eof() && c.peek() != '|' && c.peek() != ')' {
		if err := c.parseTerm(b); err != nil {
			return err
		}
	}
	return nil
}

func (c *compiler) parseTerm(b *strings.Builder) error {
	atom, kind, err := c.parseAtom()
	if err != nil {
		return err
	}
	quantifier, ok, err := c.parseQuantifier()
	if err != nil {
		return err
	}
	if !ok {
		b.WriteString(atom)
		return nil
	}
	switch kind {
	case termAssertion:
		return syntaxError(errNothingToRepeat)
	case termLookbehind:
		return syntaxError(errInvalidQuantifier)
	case termLookahead:
		if c.unicode {
			return syntaxError(errInvalidQuantifier)
		}
		atom = "(?:" + atom + ")"
	}
	b.WriteString(atom)
	b.WriteString(quantifier)
	return nil
}

// parseIntervalQuantifier reads {n}, {n,} or {n,m} at the current
// position.  When the text there is not such a quantifier it returns false
// and leaves the position unchanged.
func (c *compiler) parseIntervalQuantifier() (lo, hi int, ok bool) {
	start := c.pos
	c.pos++
	readNumber := func() (int, bool) {
		if c.eof() || c.peek() < '0' || c.peek() > '9' {
			return 0, false
		}
		n := 0
		for !c.eof() && c.peek() >= '0' && c.peek() <= '9' {
			if n < 1<<30 {
				n = n*10 + int(c.peek()-'0')
			}
			c.pos++
		}
		return n, true
	}
	lo, ok = readNumber()
	if !ok {
		c.pos = start
		return 0, 0, false
	}
	hi = lo
	if !c.eof() && c.peek() == ',' {
		c.pos++
		if !c.eof() && c.peek() == '}' {
			hi = -1
		} else if hi, ok = readNumber(); !ok {
			c.pos = start
			return 0, 0, false
		}
	}
	if c.eof() || c.peek() != '}' {
		c.pos = start
		return 0, 0, false
	}
	c.pos++
	return lo, hi, true
}

func (c *compiler) parseQuantifier() (string, bool, error) {
	if c.eof() {
		return "", false, nil
	}
	var q string
	switch c.peek() {
	case '*', '+', '?':
		q = string(c.peek())
		c.pos++
	case '{':
		lo, hi, ok := c.parseIntervalQuantifier()
		if !ok {
			if c.unicode {
				return "", false, syntaxError(errIncompleteQuantifier)
			}
			return "", false, nil
		}
		if hi >= 0 && lo > hi {
			return "", false, syntaxError(errRangeOutOfOrder)
		}
		switch {
		case hi < 0:
			q = "{" + strconv.Itoa(lo) + ",}"
		case lo == hi:
			q = "{" + strconv.Itoa(lo) + "}"
		default:
			q = "{" + strconv.Itoa(lo) + "," + strconv.Itoa(hi) + "}"
		}
	default:
		return "", false, nil
	}
	if !c.eof() && c.peek() == '?' {
		c.pos++
		q += "?"
	}
	return q, true, nil
}

func (c *compiler) lineTerminators() charSet {
	return charSet{{'\n', '\n'}, {'\r', '\r'}, {0x2028, 0x2029}}
}

func (c *compiler) charAtom(r rune) string {
	var b strings.Builder
	if c.ignoreCase {
		writeClass(&b, caseVariants(r, c.unicode))
	} else {
		writeRune(&b, r)
	}
	return b.String()
}

func (c *compiler) setAtom(s charSet, negate bool) string {
	if c.ignoreCase {
		s = caseClosure(s, c.unicode)
	}
	if negate {
		s = s.complement(c.maxChar)
	}
	var b strings.Builder
	writeClass(&b, s.limit(c.maxChar))
	return b.String()
}

func (c *compiler) parseAtom() (string, termKind, error) {
	ch := c.peek()
	switch ch {
	case '^':
		c.pos++
		if c.multiline {
			return `(?:^|(?<=[\u000a\u000d\u2028\u2029]))`, termAssertion, nil
		}
		return `^`, termAssertion, nil
	case '$':
		c.pos++
		if c.multiline {
			return `(?=[\u000a\u000d\u2028\u2029]|$)`, termAssertion, nil
		}
		return `$`, termAssertion, nil
	case '.':
		c.pos++
		if c.dotAll {
			return c.setAtom(rangeChars(0, c.maxChar), false), termAtom, nil
		}
		return c.setAtom(c.lineTerminators(), true), termAtom, nil
	case '(':
		return c.parseGroup()
	case '[':
		c.pos++
		s, negate, err := c.parseClass()
		if err != nil {
			return "", termAtom, err
		}
		return c.setAtom(s, negate), termAtom, nil
	case '\\':
		return c.parseAtomEscape()
	case '*', '+', '?':
		return "", termAtom, syntaxError(errNothingToRepeat)
	case '{':
		if _, _, ok := c.parseIntervalQuantifier(); ok {
			return "", termAtom, syntaxError(errNothingToRepeat)
		}
		if c.unicode {
			return "", termAtom, syntaxError(errLoneQuantifierBrackets)
		}
	case '}', ']':
		if c.unicode {
			return "", termAtom, syntaxError(errLoneQuantifierBrackets)
		}
	}
	c.pos++
	return c.charAtom(ch), termAtom, nil
}

func (c *compiler) wordChars() charSet {
	s := charSet{{'0', '9'}, {'A', 'Z'}, {'_', '_'}, {'a', 'z'}}
	if c.unicode && c.ignoreCase {
		s = s.union(charSet{{0x017F, 0x017F}, {0x212A, 0x212A}})
	}
	return s
}

func (c *compiler) classEscapeSet(ch rune) charSet {
	switch ch {
	case 'd':
		return rangeChars('0', '9')
	case 'D':
		return rangeChars('0', '9').complement(c.maxChar)
	case 's':
		return whiteSpace
	case 'S':
		return whiteSpace.complement(c.maxChar)
	case 'w':
		return c.wordChars()
	case 'W':
		return c.wordChars().complement(c.maxChar)
	}
	return nil
}

var whiteSpace = normalize([]runeRange{
	{'\t', '\r'}, {' ', ' '}, {0xA0, 0xA0}, {0x1680, 0x1680}, {0x2000, 0x200A},
	{0x2028, 0x2029}, {0x202F, 0x202F}, {0x205F, 0x205F}, {0x3000, 0x3000}, {0xFEFF, 0xFEFF},
})

func (c *compiler) wordBoundary(negated bool) string {
	var w strings.Builder
	writeClass(&w, c.wordChars())
	word := w.String()
	if negated {
		return "(?:(?<=" + word + ")(?=" + word + ")|(?<!" + word + ")(?!" + word + "))"
	}
	return "(?:(?<=" + word + ")(?!" + word + ")|(?<!" + word + ")(?=" + word + "))"
}

func isSyntaxCharacter(r rune) bool {
	return strings.ContainsRune(`^$\.*+?()[]{}|/`, r)
}

func isASCIILetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func hexValue(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10
	}
	return -1
}

// parseHex reads exactly n hex digits at the current position.
func (c *compiler) parseHex(n int) (rune, bool) {
	if c.pos+n > len(c.src) {
		return 0, false
	}
	v := rune(0)
	for i := 0; i < n; i++ {
		d := hexValue(c.src[c.pos+i])
		if d < 0 {
			return 0, false
		}
		v = v*16 + rune(d)
	}
	c.pos += n
	return v, true
}

// parseUnicodeEscape reads the part of \u... after the u.
func (c *compiler) parseUnicodeEscape() (rune, bool) {
	start := c.pos
	if c.unicode && !c.eof() && c.peek() == '{' {
		c.pos++
		v := rune(0)
		digits := 0
		for !c.eof() && hexValue(c.peek()) >= 0 {
			v = v*16 + rune(hexValue(c.peek()))
			if v > unicode.MaxRune {
				c.pos = start
				return 0, false
			}
			digits++
			c.pos++
		}
		if digits == 0 || c.eof() || c.peek() != '}' {
			c.pos = start
			return 0, false
		}
		c.pos++
		return v, true
	}
	v, ok := c.parseHex(4)
	if !ok {
		return 0, false
	}
	if c.unicode && isHighSurrogate(v) && c.peekAt(0) == '\\' && c.peekAt(1) == 'u' {
		save := c.pos
		c.pos += 2
		if low, ok := c.parseHex(4); ok && isLowSurrogate(low) {
			return utf16.DecodeRune(v, low), true
		}
		c.pos = save
	}
	return v, true
}

// parseLegacyOctal reads up to three octal digits with a value below 256.
func (c *compiler) parseLegacyOctal() rune {
	v := c.peek() - '0'
	c.pos++
	if !c.eof() && c.peek() >= '0' && c.peek() <= '7' {
		v = v*8 + c.peek() - '0'
		c.pos++
		if v < 32 && !c.eof() && c.peek() >= '0' && c.peek() <= '7' {
			v = v*8 + c.peek() - '0'
			c.pos++
		}
	}
	return v
}

func (c *compiler) parseAtomEscape() (string, termKind, error) {
	c.pos++
	if c.eof() {
		return "", termAtom, syntaxError(errEscapeAtEndOfPattern)
	}
	ch := c.peek()
	switch ch {
	case 'b', 'B':
		c.pos++
		return c.wordBoundary(ch == 'B'), termAssertion, nil
	case 'd', 'D', 's', 'S', 'w', 'W':
		c.pos++
		return c.setAtom(c.classEscapeSet(ch), false), termAtom, nil
	case 'p', 'P':
		if c.unicode {
			c.pos++
			s, err := c.parsePropertyEscape(ch == 'P', false)
			if err != nil {
				return "", termAtom, err
			}
			return c.setAtom(s, false), termAtom, nil
		}
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		start := c.pos
		n := 0
		for !c.eof() && c.peek() >= '0' && c.peek() <= '9' {
			if n <= c.captureCount {
				n = n*10 + int(c.peek()-'0')
			}
			c.pos++
		}
		if n <= c.captureCount {
			return c.backReference([]int{n}), termAtom, nil
		}
		c.pos = start
		if c.unicode {
			return "", termAtom, syntaxError(errInvalidEscape)
		}
		if ch == '8' || ch == '9' {
			c.pos++
			return c.charAtom(ch), termAtom, nil
		}
		return c.charAtom(c.parseLegacyOctal()), termAtom, nil
	case '0':
		if c.unicode {
			c.pos++
			if !c.eof() && c.peek() >= '0' && c.peek() <= '9' {
				return "", termAtom, syntaxError(errInvalidDecimalEscape)
			}
			return c.charAtom(0), termAtom, nil
		}
		return c.charAtom(c.parseLegacyOctal()), termAtom, nil
	case 'k':
		if c.unicode || c.hasNamedGroups {
			c.pos++
			groups, err := c.parseNamedReference()
			if err != nil {
				return "", termAtom, err
			}
			return c.backReference(groups), termAtom, nil
		}
	}
	r, err := c.parseCharacterEscape(false)
	if err != nil {
		return "", termAtom, err
	}
	return c.charAtom(r), termAtom, nil
}

// parseCharacterEscape reads the character escape that starts at the
// current position, just after the backslash.  For \c without a control
// letter outside the u and v modes it returns the backslash and leaves the
// c to be read as the next character.
func (c *compiler) parseCharacterEscape(inClass bool) (rune, error) {
	ch := c.peek()
	invalid := errInvalidEscape
	if inClass {
		invalid = errInvalidClassEscape
	}
	switch ch {
	case 'f':
		c.pos++
		return '\f', nil
	case 'n':
		c.pos++
		return '\n', nil
	case 'r':
		c.pos++
		return '\r', nil
	case 't':
		c.pos++
		return '\t', nil
	case 'v':
		c.pos++
		return '\v', nil
	case 'c':
		next := c.peekAt(1)
		if isASCIILetter(next) {
			c.pos += 2
			return next % 32, nil
		}
		if inClass && !c.unicode && (next >= '0' && next <= '9' || next == '_') {
			c.pos += 2
			return next % 32, nil
		}
		if c.unicode {
			return 0, syntaxError(errInvalidUnicodeEscape)
		}
		return '\\', nil
	case 'x':
		c.pos++
		if v, ok := c.parseHex(2); ok {
			return v, nil
		}
		if c.unicode {
			return 0, syntaxError(invalid)
		}
		return 'x', nil
	case 'u':
		c.pos++
		if v, ok := c.parseUnicodeEscape(); ok {
			return v, nil
		}
		if c.unicode {
			return 0, syntaxError(errInvalidUnicodeEscape)
		}
		return 'u', nil
	}
	if c.unicode {
		if isSyntaxCharacter(ch) || inClass && ch == '-' {
			c.pos++
			return ch, nil
		}
		return 0, syntaxError(invalid)
	}
	c.pos++
	return ch, nil
}

func (c *compiler) parsePropertyEscape(negated, inClass bool) (charSet, error) {
	invalid := errInvalidPropertyName
	if inClass {
		invalid = errInvalidClassPropertyName
	}
	if c.eof() || c.peek() != '{' {
		return nil, syntaxError(invalid)
	}
	c.pos++
	var name strings.Builder
	for !c.eof() && c.peek() != '}' {
		r := c.peek()
		if !(isASCIILetter(r) || r >= '0' && r <= '9' || r == '_' || r == '=') {
			return nil, syntaxError(invalid)
		}
		name.WriteRune(r)
		c.pos++
	}
	if c.eof() {
		return nil, syntaxError(invalid)
	}
	c.pos++
	s, ok := unicodeProperty(name.String())
	if !ok {
		return nil, syntaxError(invalid)
	}
	if negated {
		s = s.complement(c.maxChar)
	}
	return s, nil
}

func (c *compiler) backReference(groups []int) string {
	var b strings.Builder
	ref := func(n int) string {
		if c.ignoreCase {
			return "(?i:\\" + strconv.Itoa(n) + ")"
		}
		return "(?:\\" + strconv.Itoa(n) + ")"
	}
	if len(groups) == 1 {
		return ref(groups[0])
	}
	// A name shared by groups in different alternatives refers to the group
	// that participated in the match.
	b.WriteString("(?:")
	for _, n := range groups[:len(groups)-1] {
		b.WriteString("(?(" + strconv.Itoa(n) + ")" + ref(n) + "|")
	}
	b.WriteString(ref(groups[len(groups)-1]))
	b.WriteString(strings.Repeat(")", len(groups)-1))
	b.WriteString(")")
	return b.String()
}

func (c *compiler) parseNamedReference() ([]int, error) {
	if c.eof() || c.peek() != '<' {
		return nil, syntaxError(errInvalidNamedReference)
	}
	c.pos++
	name, ok := c.parseGroupName()
	if !ok {
		return nil, syntaxError(errInvalidNamedReference)
	}
	if !c.resolveNames {
		return []int{1}, nil
	}
	groups, found := c.knownNames[name]
	if !found {
		return nil, syntaxError(errInvalidNamedCaptureRef)
	}
	return groups, nil
}

func isIDStart(r rune) bool {
	return r == '$' || r == '_' || unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Other_ID_Start, r)
}

func isIDContinue(r rune) bool {
	return isIDStart(r) || r == 0x200C || r == 0x200D || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue)
}

// parseGroupName reads an identifier and the closing '>'.
func (c *compiler) parseGroupName() (string, bool) {
	var name []rune
	for {
		if c.eof() {
			return "", false
		}
		r := c.peek()
		c.pos++
		if r == '>' {
			break
		}
		if r == '\\' {
			if c.eof() || c.peek() != 'u' {
				return "", false
			}
			c.pos++
			saved := c.unicode
			c.unicode = true
			v, ok := c.parseUnicodeEscape()
			c.unicode = saved
			if !ok {
				return "", false
			}
			r = v
		} else if isHighSurrogate(r) && !c.eof() && isLowSurrogate(c.peek()) {
			r = utf16.DecodeRune(r, c.peek())
			c.pos++
		}
		if len(name) == 0 && !isIDStart(r) || len(name) > 0 && !isIDContinue(r) {
			return "", false
		}
		name = append(name, r)
	}
	if len(name) == 0 {
		return "", false
	}
	return string(name), true
}

func positionsConflict(a, b []altPosition) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i].disjunction != b[i].disjunction {
			return true
		}
		if a[i].alternative != b[i].alternative {
			return false
		}
	}
	return true
}

func (c *compiler) parseGroup() (string, termKind, error) {
	c.pos++
	var prefix string
	kind := termAtom
	savedIgnoreCase, savedMultiline, savedDotAll := c.ignoreCase, c.multiline, c.dotAll
	if !c.eof() && c.peek() == '?' {
		c.pos++
		if c.eof() {
			return "", termAtom, syntaxError(errInvalidGroup)
		}
		switch c.peek() {
		case ':':
			c.pos++
			prefix = "(?:"
		case '=', '!':
			prefix = "(?" + string(c.peek())
			c.pos++
			kind = termLookahead
		case '<':
			c.pos++
			if !c.eof() && (c.peek() == '=' || c.peek() == '!') {
				prefix = "(?<" + string(c.peek())
				c.pos++
				kind = termLookbehind
				break
			}
			name, ok := c.parseGroupName()
			if !ok {
				return "", termAtom, syntaxError(errInvalidCaptureGroupName)
			}
			position := append([]altPosition(nil), c.altStack...)
			for _, other := range c.namePositions[name] {
				if positionsConflict(other, position) {
					return "", termAtom, syntaxError(errDuplicateCaptureGroupName)
				}
			}
			c.namePositions[name] = append(c.namePositions[name], position)
			c.groupNames = append(c.groupNames, name)
			prefix = "("
		default:
			if err := c.parseModifiers(); err != nil {
				return "", termAtom, err
			}
			prefix = "(?:"
		}
	} else {
		c.groupNames = append(c.groupNames, "")
		prefix = "("
	}
	var body strings.Builder
	err := c.parseDisjunction(&body, true)
	c.ignoreCase, c.multiline, c.dotAll = savedIgnoreCase, savedMultiline, savedDotAll
	if err != nil {
		return "", termAtom, err
	}
	c.pos++
	return prefix + body.String() + ")", kind, nil
}

// parseModifiers reads the flags of a (?ims-ims:...) group and applies
// them.
func (c *compiler) parseModifiers() error {
	seen := map[rune]bool{}
	dash := false
	adds, removes := 0, 0
	for {
		if c.eof() {
			return syntaxError(errInvalidGroup)
		}
		r := c.peek()
		switch r {
		case 'i', 'm', 's':
			if seen[r] {
				return syntaxError(errRepeatedFlag)
			}
			seen[r] = true
			on := !dash
			switch r {
			case 'i':
				c.ignoreCase = on
			case 'm':
				c.multiline = on
			case 's':
				c.dotAll = on
			}
			if dash {
				removes++
			} else {
				adds++
			}
			c.pos++
		case '-':
			if dash {
				return syntaxError(errMultipleFlagDashes)
			}
			dash = true
			c.pos++
		case ':':
			if dash && adds+removes == 0 {
				return syntaxError(errInvalidFlagGroup)
			}
			c.pos++
			return nil
		default:
			return syntaxError(errInvalidGroup)
		}
	}
}

// parseClass reads a character class after its '['.  It returns the
// characters listed and whether the class is negated.
func (c *compiler) parseClass() (charSet, bool, error) {
	negate := false
	if !c.eof() && c.peek() == '^' {
		negate = true
		c.pos++
	}
	if c.vmode {
		s, err := c.parseClassSetExpression()
		return s, negate, err
	}
	var s charSet
	for {
		if c.eof() {
			return nil, false, syntaxError(errUnterminatedCharacterClass)
		}
		if c.peek() == ']' {
			c.pos++
			return s, negate, nil
		}
		lo, loSet, err := c.parseClassAtom()
		if err != nil {
			return nil, false, err
		}
		if !c.eof() && c.peek() == '-' && c.peekAt(1) != ']' && c.peekAt(1) != -1 {
			c.pos++
			hi, hiSet, err := c.parseClassAtom()
			if err != nil {
				return nil, false, err
			}
			if loSet != nil || hiSet != nil {
				if c.unicode {
					return nil, false, syntaxError(errInvalidCharacterClass)
				}
				s = s.union(atomSet(lo, loSet)).addRune('-').union(atomSet(hi, hiSet))
				continue
			}
			if lo > hi {
				return nil, false, syntaxError(errOutOfOrderCharacterClass)
			}
			s = s.union(rangeChars(lo, hi))
			continue
		}
		s = s.union(atomSet(lo, loSet))
	}
}

func atomSet(r rune, set charSet) charSet {
	if set != nil {
		return set
	}
	return singleChar(r)
}

// parseClassAtom reads one character or class escape of a class.  A class
// escape such as \d is returned as a non-nil set.
func (c *compiler) parseClassAtom() (rune, charSet, error) {
	ch := c.peek()
	if ch != '\\' {
		c.pos++
		if c.unicode && isHighSurrogate(ch) && !c.eof() && isLowSurrogate(c.peek()) {
			low := c.peek()
			c.pos++
			return utf16.DecodeRune(ch, low), nil, nil
		}
		return ch, nil, nil
	}
	c.pos++
	if c.eof() {
		return 0, nil, syntaxError(errEscapeAtEndOfPattern)
	}
	ch = c.peek()
	switch ch {
	case 'b':
		c.pos++
		return '\b', nil, nil
	case '-':
		if c.unicode {
			c.pos++
			return '-', nil, nil
		}
	case 'd', 'D', 's', 'S', 'w', 'W':
		c.pos++
		s := c.classEscapeSet(ch)
		if s == nil {
			s = charSet{}
		}
		return 0, s, nil
	case 'p', 'P':
		if c.unicode {
			c.pos++
			s, err := c.parsePropertyEscape(ch == 'P', true)
			if err != nil {
				return 0, nil, err
			}
			if s == nil {
				s = charSet{}
			}
			return 0, s, nil
		}
	case '0', '1', '2', '3', '4', '5', '6', '7':
		if c.unicode {
			if ch == '0' && (c.peekAt(1) < '0' || c.peekAt(1) > '9') {
				c.pos++
				return 0, nil, nil
			}
			return 0, nil, syntaxError(errInvalidClassEscape)
		}
		return c.parseLegacyOctal(), nil, nil
	case '8', '9':
		if c.unicode {
			return 0, nil, syntaxError(errInvalidClassEscape)
		}
		c.pos++
		return ch, nil, nil
	case 'k':
		if c.unicode {
			return 0, nil, syntaxError(errInvalidClassEscape)
		}
	case 'B':
		if c.unicode {
			return 0, nil, syntaxError(errInvalidClassEscape)
		}
	}
	r, err := c.parseCharacterEscape(true)
	return r, nil, err
}

// parseClassSetExpression reads the contents of a class in the v mode,
// with nested classes, intersection (&&) and subtraction (--), up to and
// including the closing ']'.
func (c *compiler) parseClassSetExpression() (charSet, error) {
	var result charSet
	operator := ""
	first := true
	for {
		if c.eof() {
			return nil, syntaxError(errUnterminatedCharacterClass)
		}
		if c.peek() == ']' {
			c.pos++
			return result, nil
		}
		if c.peek() == '&' && c.peekAt(1) == '&' || c.peek() == '-' && c.peekAt(1) == '-' {
			op := string(c.src[c.pos : c.pos+2])
			if first || operator == "union" || operator != "" && operator != op {
				return nil, syntaxError(errInvalidClassSetOperation)
			}
			operator = op
			c.pos += 2
			if op == "&&" && !c.eof() && c.peek() == '&' {
				return nil, syntaxError(errInvalidCharacterInClass)
			}
			operand, err := c.parseClassSetOperand()
			if err != nil {
				return nil, err
			}
			if op == "&&" {
				result = result.intersect(operand)
			} else {
				result = result.subtract(operand, c.maxChar)
			}
			continue
		}
		if !first && operator != "" && operator != "union" {
			return nil, syntaxError(errInvalidClassSetOperation)
		}
		operand, isRangeStart, lo, err := c.parseClassSetOperandOrRangeStart()
		if err != nil {
			return nil, err
		}
		if isRangeStart && !c.eof() && c.peek() == '-' && c.peekAt(1) != '-' {
			c.pos++
			hi, hiSet, err := c.parseClassSetCharacter()
			if err != nil {
				return nil, err
			}
			if hiSet != nil {
				return nil, syntaxError(errInvalidCharacterClass)
			}
			if lo > hi {
				return nil, syntaxError(errOutOfOrderCharacterClass)
			}
			operand = rangeChars(lo, hi)
		}
		if !first {
			operator = "union"
		}
		result = result.union(operand)
		first = false
	}
}

func (c *compiler) parseClassSetOperand() (charSet, error) {
	s, _, _, err := c.parseClassSetOperandOrRangeStart()
	return s, err
}

func (c *compiler) parseClassSetOperandOrRangeStart() (charSet, bool, rune, error) {
	if c.eof() {
		return nil, false, 0, syntaxError(errUnterminatedCharacterClass)
	}
	if c.peek() == '[' {
		c.pos++
		negate := false
		if !c.eof() && c.peek() == '^' {
			negate = true
			c.pos++
		}
		s, err := c.parseClassSetExpression()
		if err != nil {
			return nil, false, 0, err
		}
		if negate {
			s = s.complement(c.maxChar)
		}
		return s, false, 0, nil
	}
	r, set, err := c.parseClassSetCharacter()
	if err != nil {
		return nil, false, 0, err
	}
	if set != nil {
		return set, false, 0, nil
	}
	return singleChar(r), true, r, nil
}

func (c *compiler) parseClassSetCharacter() (rune, charSet, error) {
	if c.eof() {
		return 0, nil, syntaxError(errUnterminatedCharacterClass)
	}
	ch := c.peek()
	if ch == '\\' {
		if c.peekAt(1) == 'q' {
			return 0, nil, syntaxError(errUnsupportedClassStrings)
		}
		next := c.peekAt(1)
		if next != -1 && strings.ContainsRune("&-!#%,:;<=>@`~", next) {
			c.pos += 2
			return next, nil, nil
		}
		return c.parseClassAtom()
	}
	if strings.ContainsRune("()[]{}/-|", ch) {
		return 0, nil, syntaxError(errInvalidCharacterInClass)
	}
	next := c.peekAt(1)
	if next == ch && strings.ContainsRune("&!#$%*+,.:;<=>?@^`~", ch) {
		return 0, nil, syntaxError(errInvalidClassSetOperation)
	}
	c.pos++
	return ch, nil, nil
}
