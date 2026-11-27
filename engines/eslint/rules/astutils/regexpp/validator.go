package regexpp

import (
	"math"
)

const (
	backspace            = 0x08
	characterTabulation  = 0x09
	lineFeed             = 0x0a
	lineTabulation       = 0x0b
	formFeed             = 0x0c
	carriageReturn       = 0x0d
	exclamationMark      = 0x21
	numberSign           = 0x23
	dollarSign           = 0x24
	percentSign          = 0x25
	ampersand            = 0x26
	leftParenthesis      = 0x28
	rightParenthesis     = 0x29
	asterisk             = 0x2a
	plusSign             = 0x2b
	comma                = 0x2c
	hyphenMinus          = 0x2d
	fullStop             = 0x2e
	solidus              = 0x2f
	digitZero            = 0x30
	digitOne             = 0x31
	digitSeven           = 0x37
	digitNine            = 0x39
	colon                = 0x3a
	semicolon            = 0x3b
	lessThanSign         = 0x3c
	equalsSign           = 0x3d
	greaterThanSign      = 0x3e
	questionMark         = 0x3f
	commercialAt         = 0x40
	latinCapitalA        = 0x41
	latinCapitalB        = 0x42
	latinCapitalD        = 0x44
	latinCapitalF        = 0x46
	latinCapitalP        = 0x50
	latinCapitalS        = 0x53
	latinCapitalW        = 0x57
	latinCapitalZ        = 0x5a
	lowLine              = 0x5f
	latinSmallA          = 0x61
	latinSmallB          = 0x62
	latinSmallC          = 0x63
	latinSmallD          = 0x64
	latinSmallF          = 0x66
	latinSmallG          = 0x67
	latinSmallI          = 0x69
	latinSmallK          = 0x6b
	latinSmallM          = 0x6d
	latinSmallN          = 0x6e
	latinSmallP          = 0x70
	latinSmallQ          = 0x71
	latinSmallR          = 0x72
	latinSmallS          = 0x73
	latinSmallT          = 0x74
	latinSmallU          = 0x75
	latinSmallV          = 0x76
	latinSmallW          = 0x77
	latinSmallX          = 0x78
	latinSmallY          = 0x79
	latinSmallZ          = 0x7a
	leftSquareBracket    = 0x5b
	reverseSolidus       = 0x5c
	rightSquareBracket   = 0x5d
	circumflexAccent     = 0x5e
	graveAccent          = 0x60
	leftCurlyBracket     = 0x7b
	verticalLine         = 0x7c
	rightCurlyBracket    = 0x7d
	tilde                = 0x7e
	zeroWidthNonJoiner   = 0x200c
	zeroWidthJoiner      = 0x200d
	lineSeparator        = 0x2028
	paragraphSeparator   = 0x2029
	maxCodePoint         = 0x10ffff
	maxSafeDecimalNumber = 1 << 53
)

func isLatinLetter(c int) bool {
	return (c >= latinCapitalA && c <= latinCapitalZ) || (c >= latinSmallA && c <= latinSmallZ)
}
func isDecimalDigit(c int) bool { return c >= digitZero && c <= digitNine }
func isOctalDigit(c int) bool   { return c >= digitZero && c <= digitSeven }
func isHexDigit(c int) bool {
	return (c >= digitZero && c <= digitNine) || (c >= latinCapitalA && c <= latinCapitalF) || (c >= latinSmallA && c <= latinSmallF)
}
func isLineTerminator(c int) bool {
	return c == lineFeed || c == carriageReturn || c == lineSeparator || c == paragraphSeparator
}
func isValidUnicode(c int) bool { return c >= 0 && c <= maxCodePoint }
func digitToInt(c int) int {
	if c >= latinSmallA && c <= latinSmallF {
		return c - latinSmallA + 10
	}
	if c >= latinCapitalA && c <= latinCapitalF {
		return c - latinCapitalA + 10
	}
	return c - digitZero
}
func isLeadSurrogate(c int) bool  { return c >= 0xd800 && c <= 0xdbff }
func isTrailSurrogate(c int) bool { return c >= 0xdc00 && c <= 0xdfff }
func combineSurrogatePair(lead, trail int) int {
	return (lead-0xd800)*0x400 + (trail - 0xdc00) + 0x10000
}

func isSyntaxCharacter(cp int) bool {
	switch cp {
	case circumflexAccent, dollarSign, reverseSolidus, fullStop, asterisk, plusSign, questionMark,
		leftParenthesis, rightParenthesis, leftSquareBracket, rightSquareBracket, leftCurlyBracket,
		rightCurlyBracket, verticalLine:
		return true
	}
	return false
}

func isClassSetReservedDoublePunctuatorCharacter(cp int) bool {
	switch cp {
	case ampersand, exclamationMark, numberSign, dollarSign, percentSign, asterisk, plusSign, comma,
		fullStop, colon, semicolon, lessThanSign, equalsSign, greaterThanSign, questionMark,
		commercialAt, circumflexAccent, graveAccent, tilde:
		return true
	}
	return false
}

func isClassSetSyntaxCharacter(cp int) bool {
	switch cp {
	case leftParenthesis, rightParenthesis, leftSquareBracket, rightSquareBracket, leftCurlyBracket,
		rightCurlyBracket, solidus, hyphenMinus, reverseSolidus, verticalLine:
		return true
	}
	return false
}

func isClassSetReservedPunctuator(cp int) bool {
	switch cp {
	case ampersand, hyphenMinus, exclamationMark, numberSign, percentSign, comma, colon, semicolon,
		lessThanSign, equalsSign, greaterThanSign, commercialAt, graveAccent, tilde:
		return true
	}
	return false
}

func isIdentifierStartChar(cp int) bool {
	return isIDStart(cp) || cp == dollarSign || cp == lowLine
}

func isIdentifierPartChar(cp int) bool {
	return isIDContinue(cp) || cp == dollarSign || cp == zeroWidthNonJoiner || cp == zeroWidthJoiner
}

func isUnicodePropertyNameCharacter(cp int) bool { return isLatinLetter(cp) || cp == lowLine }
func isUnicodePropertyValueCharacter(cp int) bool {
	return isUnicodePropertyNameCharacter(cp) || isDecimalDigit(cp)
}
func isRegularExpressionModifier(ch int) bool {
	return ch == latinSmallI || ch == latinSmallM || ch == latinSmallS
}

// reader reads code units, or code points in unicode mode.
type reader struct {
	unicode bool
	s       []uint16
	i, end  int
	cp1     int
	w1      int
	cp2     int
	w2      int
	cp3     int
	w3      int
	cp4     int
}

func (r *reader) at(i int) int {
	if i >= r.end {
		return -1
	}
	c := int(r.s[i])
	if r.unicode && isLeadSurrogate(c) && i+1 < len(r.s) && isTrailSurrogate(int(r.s[i+1])) {
		return combineSurrogatePair(c, int(r.s[i+1]))
	}
	return c
}

func (r *reader) width(c int) int {
	if r.unicode && c > 0xffff {
		return 2
	}
	return 1
}

func (r *reader) reset(source []uint16, start, end int, uFlag bool) {
	r.unicode = uFlag
	r.s = source
	r.end = end
	r.rewind(start)
}

func (r *reader) rewind(index int) {
	r.i = index
	r.cp1 = r.at(index)
	r.w1 = r.width(r.cp1)
	r.cp2 = r.at(index + r.w1)
	r.w2 = r.width(r.cp2)
	r.cp3 = r.at(index + r.w1 + r.w2)
	r.w3 = r.width(r.cp3)
	r.cp4 = r.at(index + r.w1 + r.w2 + r.w3)
}

func (r *reader) advance() {
	if r.cp1 != -1 {
		r.i += r.w1
		r.cp1 = r.cp2
		r.w1 = r.w2
		r.cp2 = r.cp3
		r.w2 = r.width(r.cp2)
		r.cp3 = r.cp4
		r.w3 = r.width(r.cp3)
		r.cp4 = r.at(r.i + r.w1 + r.w2 + r.w3)
	}
}

func (r *reader) eat(cp int) bool {
	if r.cp1 == cp {
		r.advance()
		return true
	}
	return false
}

func (r *reader) eat2(cp1, cp2 int) bool {
	if r.cp1 == cp1 && r.cp2 == cp2 {
		r.advance()
		r.advance()
		return true
	}
	return false
}

func (r *reader) eat3(cp1, cp2, cp3 int) bool {
	if r.cp1 == cp1 && r.cp2 == cp2 && r.cp3 == cp3 {
		r.advance()
		r.advance()
		r.advance()
		return true
	}
	return false
}

// SyntaxError is regexpp's RegExpSyntaxError.
type SyntaxError struct {
	Message string
	// Index is the offset of the error in UTF-16 code units.
	Index int
}

func (e *SyntaxError) Error() string { return e.Message }

type sourceContext struct {
	source     []uint16
	start, end int
	kind       string
}

func newSyntaxError(ctx sourceContext, unicode, unicodeSets bool, index int, message string) *SyntaxError {
	source := ""
	switch ctx.kind {
	case "literal":
		if literal := FromUTF16(ctx.source[ctx.start:ctx.end]); literal != "" {
			source = ": " + literal
		}
	case "pattern":
		flags := ""
		if unicode {
			flags += "u"
		}
		if unicodeSets {
			flags += "v"
		}
		source = ": /" + FromUTF16(ctx.source[ctx.start:ctx.end]) + "/" + flags
	}
	return &SyntaxError{Message: "Invalid regular expression" + source + ": " + message, Index: index}
}

// groupSpecifiers tracks the names of capturing groups.
type groupSpecifiers interface {
	clear()
	isEmpty() bool
	hasInPattern(name string) bool
	hasInScope(name string) bool
	addToScope(name string)
	enterDisjunction()
	enterAlternative(index int)
	leaveDisjunction()
}

type groupSpecifiersES2018 struct{ names map[string]bool }

func (g *groupSpecifiersES2018) clear()                        { g.names = map[string]bool{} }
func (g *groupSpecifiersES2018) isEmpty() bool                 { return len(g.names) == 0 }
func (g *groupSpecifiersES2018) hasInPattern(name string) bool { return g.names[name] }
func (g *groupSpecifiersES2018) hasInScope(name string) bool   { return g.names[name] }
func (g *groupSpecifiersES2018) addToScope(name string)        { g.names[name] = true }
func (g *groupSpecifiersES2018) enterDisjunction()             {}
func (g *groupSpecifiersES2018) enterAlternative(int)          {}
func (g *groupSpecifiersES2018) leaveDisjunction()             {}

type branchID struct {
	parent *branchID
	base   *branchID
}

func newBranchID(parent, base *branchID) *branchID {
	b := &branchID{parent: parent, base: base}
	if base == nil {
		b.base = b
	}
	return b
}

func (b *branchID) separatedFrom(other *branchID) bool {
	if b.base == other.base && b != other {
		return true
	}
	if other.parent != nil && b.separatedFrom(other.parent) {
		return true
	}
	if b.parent != nil {
		return b.parent.separatedFrom(other)
	}
	return false
}

func (b *branchID) child() *branchID   { return newBranchID(b, nil) }
func (b *branchID) sibling() *branchID { return newBranchID(b.parent, b.base) }

type groupSpecifiersES2025 struct {
	branch *branchID
	names  map[string][]*branchID
}

func (g *groupSpecifiersES2025) clear() {
	g.branch = newBranchID(nil, nil)
	g.names = map[string][]*branchID{}
}
func (g *groupSpecifiersES2025) isEmpty() bool                 { return len(g.names) == 0 }
func (g *groupSpecifiersES2025) enterDisjunction()             { g.branch = g.branch.child() }
func (g *groupSpecifiersES2025) leaveDisjunction()             { g.branch = g.branch.parent }
func (g *groupSpecifiersES2025) hasInPattern(name string) bool { return len(g.names[name]) > 0 }
func (g *groupSpecifiersES2025) enterAlternative(index int) {
	if index != 0 {
		g.branch = g.branch.sibling()
	}
}
func (g *groupSpecifiersES2025) hasInScope(name string) bool {
	for _, b := range g.names[name] {
		if !b.separatedFrom(g.branch) {
			return true
		}
	}
	return false
}
func (g *groupSpecifiersES2025) addToScope(name string) {
	g.names[name] = append(g.names[name], g.branch)
}

// Options are the options of a Validator or Parser.
type Options struct {
	// EcmaVersion is the ECMAScript version, 5 or 2015 to 2025. Zero is
	// LatestEcmaVersion.
	EcmaVersion int
	// Strict disables Annex B syntax.
	Strict bool
}

// PatternFlags are the flags that change how a pattern is parsed.
type PatternFlags struct {
	Unicode, UnicodeSets bool
}

// Validator is regexpp's RegExpValidator.
type Validator struct {
	h       Handler
	options Options
	r       reader

	unicodeMode, unicodeSetsMode, nFlag bool
	lastIntValue                        int
	lastRangeMin, lastRangeMax          float64
	lastStrValue                        string
	lastAssertionIsQuantifiable         bool
	numCapturingParens                  int
	backreferenceNames                  []string
	srcCtx                              sourceContext
	groupSpecifiers                     groupSpecifiers
}

// NewValidator returns a validator that calls h for each part of the
// pattern; h may be nil.
func NewValidator(options Options, h Handler) *Validator {
	if h == nil {
		h = NopHandler{}
	}
	v := &Validator{h: h, options: options}
	if v.ecmaVersion() >= 2025 {
		v.groupSpecifiers = &groupSpecifiersES2025{}
	} else {
		v.groupSpecifiers = &groupSpecifiersES2018{}
	}
	v.groupSpecifiers.clear()
	return v
}

func (v *Validator) ecmaVersion() int {
	if v.options.EcmaVersion == 0 {
		return LatestEcmaVersion
	}
	return v.options.EcmaVersion
}

func (v *Validator) strict() bool { return v.options.Strict || v.unicodeMode }

func catch(err *error) {
	if r := recover(); r != nil {
		if e, ok := r.(*SyntaxError); ok {
			*err = e
			return
		}
		panic(r)
	}
}

// ValidateLiteral validates a regular expression literal such as /a/u.
func (v *Validator) ValidateLiteral(source string) (err error) {
	defer catch(&err)
	units := ToUTF16(source)
	v.validateLiteral(units, 0, len(units))
	return nil
}

func (v *Validator) validateLiteral(source []uint16, start, end int) {
	v.srcCtx = sourceContext{source, start, end, "literal"}
	v.unicodeSetsMode, v.unicodeMode, v.nFlag = false, false, false
	v.reset(source, start, end)
	v.h.OnLiteralEnter(start)
	if v.eat(solidus) && v.eatRegExpBody() && v.eat(solidus) {
		flagStart := v.index()
		unicode, unicodeSets := false, false
		for _, c := range source[flagStart:] {
			if c == 'u' {
				unicode = true
			}
			if c == 'v' {
				unicodeSets = true
			}
		}
		v.validateFlagsInternal(source, flagStart, end)
		v.validatePatternInternal(source, start+1, flagStart-1, &PatternFlags{Unicode: unicode, UnicodeSets: unicodeSets})
	} else if start >= end {
		v.raise("Empty")
	} else {
		v.raise("Unexpected character '" + FromCodePoint(v.r.cp1) + "'")
	}
	v.h.OnLiteralLeave(start, end)
}

// ValidateFlags validates the flags of a regular expression.
func (v *Validator) ValidateFlags(source string) (err error) {
	defer catch(&err)
	units := ToUTF16(source)
	v.srcCtx = sourceContext{units, 0, len(units), "flags"}
	v.validateFlagsInternal(units, 0, len(units))
	return nil
}

// ValidatePattern validates the pattern of a regular expression. flags
// nil is regexpp's undefined.
func (v *Validator) ValidatePattern(source string, flags *PatternFlags) (err error) {
	defer catch(&err)
	units := ToUTF16(source)
	v.srcCtx = sourceContext{units, 0, len(units), "pattern"}
	v.validatePatternInternal(units, 0, len(units), flags)
	return nil
}

func (v *Validator) validatePatternInternal(source []uint16, start, end int, flags *PatternFlags) {
	unicode, unicodeSets := false, false
	if flags != nil && v.ecmaVersion() >= 2015 {
		unicode = flags.Unicode
		if v.ecmaVersion() >= 2024 {
			unicodeSets = flags.UnicodeSets
		}
	}
	if unicode && unicodeSets {
		v.raiseWith("Invalid regular expression flags", end+1, unicode, unicodeSets)
	}
	v.unicodeMode = unicode || unicodeSets
	v.nFlag = (unicode && v.ecmaVersion() >= 2018) || unicodeSets || (v.options.Strict && v.ecmaVersion() >= 2023)
	v.unicodeSetsMode = unicodeSets
	v.reset(source, start, end)
	v.consumePattern()
	if !v.nFlag && v.ecmaVersion() >= 2018 && !v.groupSpecifiers.isEmpty() {
		v.nFlag = true
		v.rewind(start)
		v.consumePattern()
	}
}

func (v *Validator) validateFlagsInternal(source []uint16, start, end int) {
	flags := v.parseFlags(source, start, end)
	v.h.OnRegExpFlags(start, end, flags)
}

func (v *Validator) index() int { return v.r.i }
func (v *Validator) reset(s []uint16, start, end int) {
	v.r.reset(s, start, end, v.unicodeMode)
}
func (v *Validator) rewind(i int)           { v.r.rewind(i) }
func (v *Validator) advance()               { v.r.advance() }
func (v *Validator) eat(cp int) bool        { return v.r.eat(cp) }
func (v *Validator) eat2(cp1, cp2 int) bool { return v.r.eat2(cp1, cp2) }
func (v *Validator) eat3(a, b, c int) bool  { return v.r.eat3(a, b, c) }

func (v *Validator) raise(message string) {
	v.raiseWith(message, v.index(), v.unicodeMode && !v.unicodeSetsMode, v.unicodeSetsMode)
}

func (v *Validator) raiseWith(message string, index int, unicode, unicodeSets bool) {
	panic(newSyntaxError(v.srcCtx, unicode, unicodeSets, index, message))
}

func (v *Validator) eatRegExpBody() bool {
	start := v.index()
	inClass, escaped := false, false
	for {
		cp := v.r.cp1
		if cp == -1 || isLineTerminator(cp) {
			kind := "regular expression"
			if inClass {
				kind = "character class"
			}
			v.raise("Unterminated " + kind)
		}
		if escaped {
			escaped = false
		} else if cp == reverseSolidus {
			escaped = true
		} else if cp == leftSquareBracket {
			inClass = true
		} else if cp == rightSquareBracket {
			inClass = false
		} else if (cp == solidus && !inClass) || (cp == asterisk && v.index() == start) {
			break
		}
		v.advance()
	}
	return v.index() != start
}

func (v *Validator) consumePattern() {
	start := v.index()
	v.numCapturingParens = v.countCapturingParens()
	v.groupSpecifiers.clear()
	v.backreferenceNames = v.backreferenceNames[:0]
	v.h.OnPatternEnter(start)
	v.consumeDisjunction()
	cp := v.r.cp1
	if cp != -1 {
		if cp == rightParenthesis {
			v.raise("Unmatched ')'")
		}
		if cp == reverseSolidus {
			v.raise("\\ at end of pattern")
		}
		if cp == rightSquareBracket || cp == rightCurlyBracket {
			v.raise("Lone quantifier brackets")
		}
		v.raise("Unexpected character '" + FromCodePoint(cp) + "'")
	}
	for _, name := range v.backreferenceNames {
		if !v.groupSpecifiers.hasInPattern(name) {
			v.raise("Invalid named capture referenced")
		}
	}
	v.h.OnPatternLeave(start, v.index())
}

func (v *Validator) countCapturingParens() int {
	start := v.index()
	inClass, escaped := false, false
	count := 0
	for cp := v.r.cp1; cp != -1; cp = v.r.cp1 {
		if escaped {
			escaped = false
		} else if cp == reverseSolidus {
			escaped = true
		} else if cp == leftSquareBracket {
			inClass = true
		} else if cp == rightSquareBracket {
			inClass = false
		} else if cp == leftParenthesis && !inClass &&
			(v.r.cp2 != questionMark || (v.r.cp3 == lessThanSign && v.r.cp4 != equalsSign && v.r.cp4 != exclamationMark)) {
			count++
		}
		v.advance()
	}
	v.rewind(start)
	return count
}

func (v *Validator) consumeDisjunction() {
	start := v.index()
	i := 0
	v.groupSpecifiers.enterDisjunction()
	v.h.OnDisjunctionEnter(start)
	for {
		v.consumeAlternative(i)
		i++
		if !v.eat(verticalLine) {
			break
		}
	}
	if v.consumeQuantifier(true) {
		v.raise("Nothing to repeat")
	}
	if v.eat(leftCurlyBracket) {
		v.raise("Lone quantifier brackets")
	}
	v.h.OnDisjunctionLeave(start, v.index())
	v.groupSpecifiers.leaveDisjunction()
}

func (v *Validator) consumeAlternative(i int) {
	start := v.index()
	v.groupSpecifiers.enterAlternative(i)
	v.h.OnAlternativeEnter(start, i)
	for v.r.cp1 != -1 && v.consumeTerm() {
	}
	v.h.OnAlternativeLeave(start, v.index(), i)
}

func (v *Validator) consumeTerm() bool {
	if v.unicodeMode || v.strict() {
		return v.consumeAssertion() || (v.consumeAtom() && v.consumeOptionalQuantifier())
	}
	return (v.consumeAssertion() && (!v.lastAssertionIsQuantifiable || v.consumeOptionalQuantifier())) ||
		(v.consumeExtendedAtom() && v.consumeOptionalQuantifier())
}

func (v *Validator) consumeOptionalQuantifier() bool {
	v.consumeQuantifier(false)
	return true
}

func (v *Validator) consumeAssertion() bool {
	start := v.index()
	v.lastAssertionIsQuantifiable = false
	if v.eat(circumflexAccent) {
		v.h.OnEdgeAssertion(start, v.index(), "start")
		return true
	}
	if v.eat(dollarSign) {
		v.h.OnEdgeAssertion(start, v.index(), "end")
		return true
	}
	if v.eat2(reverseSolidus, latinCapitalB) {
		v.h.OnWordBoundaryAssertion(start, v.index(), "word", true)
		return true
	}
	if v.eat2(reverseSolidus, latinSmallB) {
		v.h.OnWordBoundaryAssertion(start, v.index(), "word", false)
		return true
	}
	if v.eat2(leftParenthesis, questionMark) {
		lookbehind := v.ecmaVersion() >= 2018 && v.eat(lessThanSign)
		negate := false
		if v.eat(equalsSign) || func() bool { negate = v.eat(exclamationMark); return negate }() {
			kind := "lookahead"
			if lookbehind {
				kind = "lookbehind"
			}
			v.h.OnLookaroundAssertionEnter(start, kind, negate)
			v.consumeDisjunction()
			if !v.eat(rightParenthesis) {
				v.raise("Unterminated group")
			}
			v.lastAssertionIsQuantifiable = !lookbehind && !v.strict()
			v.h.OnLookaroundAssertionLeave(start, v.index(), kind, negate)
			return true
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) consumeQuantifier(noConsume bool) bool {
	start := v.index()
	var min, max float64
	switch {
	case v.eat(asterisk):
		min, max = 0, math.Inf(1)
	case v.eat(plusSign):
		min, max = 1, math.Inf(1)
	case v.eat(questionMark):
		min, max = 0, 1
	case v.eatBracedQuantifier(noConsume):
		min, max = v.lastRangeMin, v.lastRangeMax
	default:
		return false
	}
	greedy := !v.eat(questionMark)
	if !noConsume {
		v.h.OnQuantifier(start, v.index(), min, max, greedy)
	}
	return true
}

func (v *Validator) eatBracedQuantifier(noError bool) bool {
	start := v.index()
	if v.eat(leftCurlyBracket) {
		if n, ok := v.eatDecimalDigitsNumber(); ok {
			min, max := n, n
			if v.eat(comma) {
				if n, ok := v.eatDecimalDigitsNumber(); ok {
					max = n
				} else {
					max = math.Inf(1)
				}
			}
			if v.eat(rightCurlyBracket) {
				if !noError && max < min {
					v.raise("numbers out of order in {} quantifier")
				}
				v.lastRangeMin, v.lastRangeMax = min, max
				return true
			}
		}
		if !noError && (v.unicodeMode || v.strict()) {
			v.raise("Incomplete quantifier")
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) consumeAtom() bool {
	return v.consumePatternCharacter() || v.consumeDot() || v.consumeReverseSolidusAtomEscape() ||
		v.consumeCharacterClass() != nil || v.consumeCapturingGroup() || v.consumeUncapturingGroup()
}

func (v *Validator) consumeDot() bool {
	if v.eat(fullStop) {
		v.h.OnAnyCharacterSet(v.index()-1, v.index(), "any")
		return true
	}
	return false
}

func (v *Validator) consumeReverseSolidusAtomEscape() bool {
	start := v.index()
	if v.eat(reverseSolidus) {
		if v.consumeAtomEscape() {
			return true
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) consumeUncapturingGroup() bool {
	start := v.index()
	if v.eat2(leftParenthesis, questionMark) {
		v.h.OnGroupEnter(start)
		if v.ecmaVersion() >= 2025 {
			v.consumeModifiers()
		}
		if !v.eat(colon) {
			v.rewind(start + 1)
			v.raise("Invalid group")
		}
		v.consumeDisjunction()
		if !v.eat(rightParenthesis) {
			v.raise("Unterminated group")
		}
		v.h.OnGroupLeave(start, v.index())
		return true
	}
	return false
}

func (v *Validator) consumeModifiers() bool {
	start := v.index()
	hasAddModifiers := v.eatModifiers()
	addModifiersEnd := v.index()
	hasHyphen := v.eat(hyphenMinus)
	if !hasAddModifiers && !hasHyphen {
		return false
	}
	v.h.OnModifiersEnter(start)
	addModifiers := v.parseModifiers(start, addModifiersEnd)
	v.h.OnAddModifiers(start, addModifiersEnd, addModifiers)
	if hasHyphen {
		modifiersStart := v.index()
		if !v.eatModifiers() && !hasAddModifiers && v.r.cp1 == colon {
			v.raise("Invalid empty flags")
		}
		modifiers := v.parseModifiers(modifiersStart, v.index())
		if modifiers.IgnoreCase && addModifiers.IgnoreCase {
			v.raise("Duplicated flag 'i'")
		}
		if modifiers.Multiline && addModifiers.Multiline {
			v.raise("Duplicated flag 'm'")
		}
		if modifiers.DotAll && addModifiers.DotAll {
			v.raise("Duplicated flag 's'")
		}
		v.h.OnRemoveModifiers(modifiersStart, v.index(), modifiers)
	}
	v.h.OnModifiersLeave(start, v.index())
	return true
}

func (v *Validator) consumeCapturingGroup() bool {
	start := v.index()
	if v.eat(leftParenthesis) {
		var name *string
		if v.ecmaVersion() >= 2018 {
			if v.consumeGroupSpecifier() {
				s := v.lastStrValue
				name = &s
			} else if v.r.cp1 == questionMark {
				v.rewind(start)
				return false
			}
		} else if v.r.cp1 == questionMark {
			v.rewind(start)
			return false
		}
		v.h.OnCapturingGroupEnter(start, name)
		v.consumeDisjunction()
		if !v.eat(rightParenthesis) {
			v.raise("Unterminated group")
		}
		v.h.OnCapturingGroupLeave(start, v.index(), name)
		return true
	}
	return false
}

func (v *Validator) consumeExtendedAtom() bool {
	return v.consumeDot() || v.consumeReverseSolidusAtomEscape() || v.consumeReverseSolidusFollowedByC() ||
		v.consumeCharacterClass() != nil || v.consumeCapturingGroup() || v.consumeUncapturingGroup() ||
		v.consumeInvalidBracedQuantifier() || v.consumeExtendedPatternCharacter()
}

func (v *Validator) consumeReverseSolidusFollowedByC() bool {
	start := v.index()
	if v.r.cp1 == reverseSolidus && v.r.cp2 == latinSmallC {
		v.lastIntValue = v.r.cp1
		v.advance()
		v.h.OnCharacter(start, v.index(), reverseSolidus)
		return true
	}
	return false
}

func (v *Validator) consumeInvalidBracedQuantifier() bool {
	if v.eatBracedQuantifier(true) {
		v.raise("Nothing to repeat")
	}
	return false
}

func (v *Validator) consumePatternCharacter() bool {
	start := v.index()
	cp := v.r.cp1
	if cp != -1 && !isSyntaxCharacter(cp) {
		v.advance()
		v.h.OnCharacter(start, v.index(), cp)
		return true
	}
	return false
}

func (v *Validator) consumeExtendedPatternCharacter() bool {
	start := v.index()
	cp := v.r.cp1
	switch cp {
	case -1, circumflexAccent, dollarSign, reverseSolidus, fullStop, asterisk, plusSign, questionMark,
		leftParenthesis, rightParenthesis, leftSquareBracket, verticalLine:
		return false
	}
	v.advance()
	v.h.OnCharacter(start, v.index(), cp)
	return true
}

func (v *Validator) consumeGroupSpecifier() bool {
	start := v.index()
	if v.eat(questionMark) {
		if v.eatGroupName() {
			if !v.groupSpecifiers.hasInScope(v.lastStrValue) {
				v.groupSpecifiers.addToScope(v.lastStrValue)
				return true
			}
			v.raise("Duplicate capture group name")
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) consumeAtomEscape() bool {
	if v.consumeBackreference() || v.consumeCharacterClassEscape() != nil || v.consumeCharacterEscape() ||
		(v.nFlag && v.consumeKGroupName()) {
		return true
	}
	if v.strict() || v.unicodeMode {
		v.raise("Invalid escape")
	}
	return false
}

func (v *Validator) consumeBackreference() bool {
	start := v.index()
	if v.eatDecimalEscape() {
		n := v.lastIntValue
		if n <= v.numCapturingParens {
			v.h.OnBackreference(start-1, v.index(), n, "", false)
			return true
		}
		if v.strict() || v.unicodeMode {
			v.raise("Invalid escape")
		}
		v.rewind(start)
	}
	return false
}

// classResult is the result of consuming a class or class operand.
type classResult struct{ mayContainStrings bool }

func (v *Validator) consumeCharacterClassEscape() *classResult {
	start := v.index()
	escapes := []struct {
		cp     int
		kind   string
		negate bool
	}{
		{latinSmallD, "digit", false}, {latinCapitalD, "digit", true},
		{latinSmallS, "space", false}, {latinCapitalS, "space", true},
		{latinSmallW, "word", false}, {latinCapitalW, "word", true},
	}
	for _, e := range escapes {
		if v.eat(e.cp) {
			v.lastIntValue = -1
			v.h.OnEscapeCharacterSet(start-1, v.index(), e.kind, e.negate)
			return &classResult{}
		}
	}
	negate := false
	if v.unicodeMode && v.ecmaVersion() >= 2018 && (v.eat(latinSmallP) || func() bool { negate = v.eat(latinCapitalP); return negate }()) {
		v.lastIntValue = -1
		if v.eat(leftCurlyBracket) {
			if result := v.eatUnicodePropertyValueExpression(); result != nil && v.eat(rightCurlyBracket) {
				if negate && result.strings {
					v.raise("Invalid property name")
				}
				v.h.OnUnicodePropertyCharacterSet(start-1, v.index(), "property", result.key, result.value, negate, result.strings)
				return &classResult{mayContainStrings: result.strings}
			}
		}
		v.raise("Invalid property name")
	}
	return nil
}

func (v *Validator) consumeCharacterEscape() bool {
	start := v.index()
	if v.eatControlEscape() || v.eatCControlLetter() || v.eatZero() || v.eatHexEscapeSequence() ||
		v.eatRegExpUnicodeEscapeSequence(false) ||
		(!v.strict() && !v.unicodeMode && v.eatLegacyOctalEscapeSequence()) ||
		v.eatIdentityEscape() {
		v.h.OnCharacter(start-1, v.index(), v.lastIntValue)
		return true
	}
	return false
}

func (v *Validator) consumeKGroupName() bool {
	start := v.index()
	if v.eat(latinSmallK) {
		if v.eatGroupName() {
			name := v.lastStrValue
			found := false
			for _, n := range v.backreferenceNames {
				if n == name {
					found = true
				}
			}
			if !found {
				v.backreferenceNames = append(v.backreferenceNames, name)
			}
			v.h.OnBackreference(start-1, v.index(), 0, name, true)
			return true
		}
		v.raise("Invalid named reference")
	}
	return false
}

func (v *Validator) consumeCharacterClass() *classResult {
	start := v.index()
	if v.eat(leftSquareBracket) {
		negate := v.eat(circumflexAccent)
		v.h.OnCharacterClassEnter(start, negate, v.unicodeSetsMode)
		result := v.consumeClassContents()
		if !v.eat(rightSquareBracket) {
			if v.r.cp1 == -1 {
				v.raise("Unterminated character class")
			}
			v.raise("Invalid character in character class")
		}
		if negate && result.mayContainStrings {
			v.raise("Negated character class may contain strings")
		}
		v.h.OnCharacterClassLeave(start, v.index(), negate)
		return result
	}
	return nil
}

func (v *Validator) consumeClassContents() *classResult {
	if v.unicodeSetsMode {
		if v.r.cp1 == rightSquareBracket {
			return &classResult{}
		}
		return v.consumeClassSetExpression()
	}
	strict := v.strict() || v.unicodeMode
	for {
		rangeStart := v.index()
		if !v.consumeClassAtom() {
			break
		}
		min := v.lastIntValue
		if !v.eat(hyphenMinus) {
			continue
		}
		v.h.OnCharacter(v.index()-1, v.index(), hyphenMinus)
		if !v.consumeClassAtom() {
			break
		}
		max := v.lastIntValue
		if min == -1 || max == -1 {
			if strict {
				v.raise("Invalid character class")
			}
			continue
		}
		if min > max {
			v.raise("Range out of order in character class")
		}
		v.h.OnCharacterClassRange(rangeStart, v.index(), min, max)
	}
	return &classResult{}
}

func (v *Validator) consumeClassAtom() bool {
	start := v.index()
	cp := v.r.cp1
	if cp != -1 && cp != reverseSolidus && cp != rightSquareBracket {
		v.advance()
		v.lastIntValue = cp
		v.h.OnCharacter(start, v.index(), v.lastIntValue)
		return true
	}
	if v.eat(reverseSolidus) {
		if v.consumeClassEscape() {
			return true
		}
		if !v.strict() && v.r.cp1 == latinSmallC {
			v.lastIntValue = reverseSolidus
			v.h.OnCharacter(start, v.index(), v.lastIntValue)
			return true
		}
		if v.strict() || v.unicodeMode {
			v.raise("Invalid escape")
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) consumeClassEscape() bool {
	start := v.index()
	if v.eat(latinSmallB) {
		v.lastIntValue = backspace
		v.h.OnCharacter(start-1, v.index(), v.lastIntValue)
		return true
	}
	if v.unicodeMode && v.eat(hyphenMinus) {
		v.lastIntValue = hyphenMinus
		v.h.OnCharacter(start-1, v.index(), v.lastIntValue)
		return true
	}
	if !v.strict() && !v.unicodeMode && v.r.cp1 == latinSmallC {
		if cp := v.r.cp2; isDecimalDigit(cp) || cp == lowLine {
			v.advance()
			v.advance()
			v.lastIntValue = cp % 0x20
			v.h.OnCharacter(start-1, v.index(), v.lastIntValue)
			return true
		}
	}
	return v.consumeCharacterClassEscape() != nil || v.consumeCharacterEscape()
}

func (v *Validator) consumeClassSetExpression() *classResult {
	start := v.index()
	mayContainStrings := false
	if v.consumeClassSetCharacter() {
		if v.consumeClassSetRangeFromOperator(start) {
			v.consumeClassUnionRight(false)
			return &classResult{}
		}
		mayContainStrings = false
	} else if result := v.consumeClassSetOperand(); result != nil {
		mayContainStrings = result.mayContainStrings
	} else {
		cp := v.r.cp1
		if cp == reverseSolidus {
			v.advance()
			v.raise("Invalid escape")
		}
		if cp == v.r.cp2 && isClassSetReservedDoublePunctuatorCharacter(cp) {
			v.raise("Invalid set operation in character class")
		}
		v.raise("Invalid character in character class")
	}
	if v.eat2(ampersand, ampersand) {
		for v.r.cp1 != ampersand {
			result := v.consumeClassSetOperand()
			if result == nil {
				break
			}
			v.h.OnClassIntersection(start, v.index())
			if !result.mayContainStrings {
				mayContainStrings = false
			}
			if v.eat2(ampersand, ampersand) {
				continue
			}
			return &classResult{mayContainStrings: mayContainStrings}
		}
		v.raise("Invalid character in character class")
	}
	if v.eat2(hyphenMinus, hyphenMinus) {
		for v.consumeClassSetOperand() != nil {
			v.h.OnClassSubtraction(start, v.index())
			if v.eat2(hyphenMinus, hyphenMinus) {
				continue
			}
			return &classResult{mayContainStrings: mayContainStrings}
		}
		v.raise("Invalid character in character class")
	}
	return v.consumeClassUnionRight(mayContainStrings)
}

func (v *Validator) consumeClassUnionRight(mayContainStrings bool) *classResult {
	for {
		start := v.index()
		if v.consumeClassSetCharacter() {
			v.consumeClassSetRangeFromOperator(start)
			continue
		}
		if result := v.consumeClassSetOperand(); result != nil {
			if result.mayContainStrings {
				mayContainStrings = true
			}
			continue
		}
		break
	}
	return &classResult{mayContainStrings: mayContainStrings}
}

func (v *Validator) consumeClassSetRangeFromOperator(start int) bool {
	currentStart := v.index()
	min := v.lastIntValue
	if v.eat(hyphenMinus) {
		if v.consumeClassSetCharacter() {
			max := v.lastIntValue
			if min == -1 || max == -1 {
				v.raise("Invalid character class")
			}
			if min > max {
				v.raise("Range out of order in character class")
			}
			v.h.OnCharacterClassRange(start, v.index(), min, max)
			return true
		}
		v.rewind(currentStart)
	}
	return false
}

func (v *Validator) consumeClassSetOperand() *classResult {
	if result := v.consumeNestedClass(); result != nil {
		return result
	}
	if result := v.consumeClassStringDisjunction(); result != nil {
		return result
	}
	if v.consumeClassSetCharacter() {
		return &classResult{}
	}
	return nil
}

func (v *Validator) consumeNestedClass() *classResult {
	start := v.index()
	if v.eat(leftSquareBracket) {
		negate := v.eat(circumflexAccent)
		v.h.OnCharacterClassEnter(start, negate, true)
		result := v.consumeClassContents()
		if !v.eat(rightSquareBracket) {
			v.raise("Unterminated character class")
		}
		if negate && result.mayContainStrings {
			v.raise("Negated character class may contain strings")
		}
		v.h.OnCharacterClassLeave(start, v.index(), negate)
		return result
	}
	if v.eat(reverseSolidus) {
		if result := v.consumeCharacterClassEscape(); result != nil {
			return result
		}
		v.rewind(start)
	}
	return nil
}

func (v *Validator) consumeClassStringDisjunction() *classResult {
	start := v.index()
	if v.eat3(reverseSolidus, latinSmallQ, leftCurlyBracket) {
		v.h.OnClassStringDisjunctionEnter(start)
		i := 0
		mayContainStrings := false
		for {
			if v.consumeClassString(i) {
				mayContainStrings = true
			}
			i++
			if !v.eat(verticalLine) {
				break
			}
		}
		if v.eat(rightCurlyBracket) {
			v.h.OnClassStringDisjunctionLeave(start, v.index())
			return &classResult{mayContainStrings: mayContainStrings}
		}
		v.raise("Unterminated class string disjunction")
	}
	return nil
}

// consumeClassString reports whether the string may contain strings
// (is not exactly one character).
func (v *Validator) consumeClassString(i int) bool {
	start := v.index()
	count := 0
	v.h.OnStringAlternativeEnter(start, i)
	for v.r.cp1 != -1 && v.consumeClassSetCharacter() {
		count++
	}
	v.h.OnStringAlternativeLeave(start, v.index(), i)
	return count != 1
}

func (v *Validator) consumeClassSetCharacter() bool {
	start := v.index()
	cp := v.r.cp1
	if cp != v.r.cp2 || !isClassSetReservedDoublePunctuatorCharacter(cp) {
		if cp != -1 && !isClassSetSyntaxCharacter(cp) {
			v.lastIntValue = cp
			v.advance()
			v.h.OnCharacter(start, v.index(), v.lastIntValue)
			return true
		}
	}
	if v.eat(reverseSolidus) {
		if v.consumeCharacterEscape() {
			return true
		}
		if isClassSetReservedPunctuator(v.r.cp1) {
			v.lastIntValue = v.r.cp1
			v.advance()
			v.h.OnCharacter(start, v.index(), v.lastIntValue)
			return true
		}
		if v.eat(latinSmallB) {
			v.lastIntValue = backspace
			v.h.OnCharacter(start, v.index(), v.lastIntValue)
			return true
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) eatGroupName() bool {
	if v.eat(lessThanSign) {
		if v.eatRegExpIdentifierName() && v.eat(greaterThanSign) {
			return true
		}
		v.raise("Invalid capture group name")
	}
	return false
}

func (v *Validator) eatRegExpIdentifierName() bool {
	if v.eatRegExpIdentifierStart() {
		v.lastStrValue = FromCodePoint(v.lastIntValue)
		for v.eatRegExpIdentifierPart() {
			v.lastStrValue += FromCodePoint(v.lastIntValue)
		}
		return true
	}
	return false
}

func (v *Validator) eatRegExpIdentifierStart() bool {
	return v.eatRegExpIdentifierChar(isIdentifierStartChar)
}

func (v *Validator) eatRegExpIdentifierPart() bool {
	return v.eatRegExpIdentifierChar(isIdentifierPartChar)
}

func (v *Validator) eatRegExpIdentifierChar(valid func(int) bool) bool {
	start := v.index()
	forceUFlag := !v.unicodeMode && v.ecmaVersion() >= 2020
	cp := v.r.cp1
	v.advance()
	if cp == reverseSolidus && v.eatRegExpUnicodeEscapeSequence(forceUFlag) {
		cp = v.lastIntValue
	} else if forceUFlag && isLeadSurrogate(cp) && isTrailSurrogate(v.r.cp1) {
		cp = combineSurrogatePair(cp, v.r.cp1)
		v.advance()
	}
	if valid(cp) {
		v.lastIntValue = cp
		return true
	}
	if v.index() != start {
		v.rewind(start)
	}
	return false
}

func (v *Validator) eatCControlLetter() bool {
	start := v.index()
	if v.eat(latinSmallC) {
		if v.eatControlLetter() {
			return true
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) eatZero() bool {
	if v.r.cp1 == digitZero && !isDecimalDigit(v.r.cp2) {
		v.lastIntValue = 0
		v.advance()
		return true
	}
	return false
}

func (v *Validator) eatControlEscape() bool {
	switch {
	case v.eat(latinSmallF):
		v.lastIntValue = formFeed
	case v.eat(latinSmallN):
		v.lastIntValue = lineFeed
	case v.eat(latinSmallR):
		v.lastIntValue = carriageReturn
	case v.eat(latinSmallT):
		v.lastIntValue = characterTabulation
	case v.eat(latinSmallV):
		v.lastIntValue = lineTabulation
	default:
		return false
	}
	return true
}

func (v *Validator) eatControlLetter() bool {
	cp := v.r.cp1
	if isLatinLetter(cp) {
		v.advance()
		v.lastIntValue = cp % 0x20
		return true
	}
	return false
}

func (v *Validator) eatRegExpUnicodeEscapeSequence(forceUFlag bool) bool {
	start := v.index()
	uFlag := forceUFlag || v.unicodeMode
	if v.eat(latinSmallU) {
		if (uFlag && v.eatRegExpUnicodeSurrogatePairEscape()) || v.eatFixedHexDigits(4) ||
			(uFlag && v.eatRegExpUnicodeCodePointEscape()) {
			return true
		}
		if v.strict() || uFlag {
			v.raise("Invalid unicode escape")
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) eatRegExpUnicodeSurrogatePairEscape() bool {
	start := v.index()
	if v.eatFixedHexDigits(4) {
		lead := v.lastIntValue
		if isLeadSurrogate(lead) && v.eat(reverseSolidus) && v.eat(latinSmallU) && v.eatFixedHexDigits(4) {
			trail := v.lastIntValue
			if isTrailSurrogate(trail) {
				v.lastIntValue = combineSurrogatePair(lead, trail)
				return true
			}
		}
		v.rewind(start)
	}
	return false
}

func (v *Validator) eatRegExpUnicodeCodePointEscape() bool {
	start := v.index()
	if v.eat(leftCurlyBracket) && v.eatHexDigits() && v.eat(rightCurlyBracket) && isValidUnicode(v.lastIntValue) {
		return true
	}
	v.rewind(start)
	return false
}

func (v *Validator) eatIdentityEscape() bool {
	cp := v.r.cp1
	if v.isValidIdentityEscape(cp) {
		v.lastIntValue = cp
		v.advance()
		return true
	}
	return false
}

func (v *Validator) isValidIdentityEscape(cp int) bool {
	if cp == -1 {
		return false
	}
	if v.unicodeMode {
		return isSyntaxCharacter(cp) || cp == solidus
	}
	if v.strict() {
		return !isIDContinue(cp)
	}
	if v.nFlag {
		return !(cp == latinSmallC || cp == latinSmallK)
	}
	return cp != latinSmallC
}

func (v *Validator) eatDecimalEscape() bool {
	v.lastIntValue = 0
	cp := v.r.cp1
	if cp >= digitOne && cp <= digitNine {
		for {
			if v.lastIntValue < maxSafeDecimalNumber {
				v.lastIntValue = 10*v.lastIntValue + (cp - digitZero)
			}
			v.advance()
			cp = v.r.cp1
			if cp < digitZero || cp > digitNine {
				break
			}
		}
		return true
	}
	return false
}

type propertyResult struct {
	key     string
	value   *string
	strings bool
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (v *Validator) eatUnicodePropertyValueExpression() *propertyResult {
	start := v.index()
	if v.eatUnicodePropertyName() && v.eat(equalsSign) {
		key := v.lastStrValue
		if v.eatUnicodePropertyValue() {
			value := v.lastStrValue
			if isValidUnicodeProperty(v.ecmaVersion(), key, value) {
				return &propertyResult{key: key, value: strPtr(value)}
			}
			v.raise("Invalid property name")
		}
	}
	v.rewind(start)
	if v.eatUnicodePropertyValue() {
		nameOrValue := v.lastStrValue
		if isValidUnicodeProperty(v.ecmaVersion(), "General_Category", nameOrValue) {
			return &propertyResult{key: "General_Category", value: strPtr(nameOrValue)}
		}
		if isValidLoneUnicodeProperty(v.ecmaVersion(), nameOrValue) {
			return &propertyResult{key: nameOrValue}
		}
		if v.unicodeSetsMode && isValidLoneUnicodePropertyOfString(v.ecmaVersion(), nameOrValue) {
			return &propertyResult{key: nameOrValue, strings: true}
		}
		v.raise("Invalid property name")
	}
	return nil
}

func (v *Validator) eatUnicodePropertyName() bool {
	v.lastStrValue = ""
	for isUnicodePropertyNameCharacter(v.r.cp1) {
		v.lastStrValue += FromCodePoint(v.r.cp1)
		v.advance()
	}
	return v.lastStrValue != ""
}

func (v *Validator) eatUnicodePropertyValue() bool {
	v.lastStrValue = ""
	for isUnicodePropertyValueCharacter(v.r.cp1) {
		v.lastStrValue += FromCodePoint(v.r.cp1)
		v.advance()
	}
	return v.lastStrValue != ""
}

func (v *Validator) eatHexEscapeSequence() bool {
	start := v.index()
	if v.eat(latinSmallX) {
		if v.eatFixedHexDigits(2) {
			return true
		}
		if v.unicodeMode || v.strict() {
			v.raise("Invalid escape")
		}
		v.rewind(start)
	}
	return false
}

// eatDecimalDigitsNumber reads decimal digits as a number, as JavaScript
// does with doubles.
func (v *Validator) eatDecimalDigitsNumber() (float64, bool) {
	start := v.index()
	n := 0.0
	for isDecimalDigit(v.r.cp1) {
		n = 10*n + float64(digitToInt(v.r.cp1))
		v.advance()
	}
	if n < maxSafeDecimalNumber {
		v.lastIntValue = int(n)
	}
	return n, v.index() != start
}

func (v *Validator) eatHexDigits() bool {
	start := v.index()
	v.lastIntValue = 0
	for isHexDigit(v.r.cp1) {
		if v.lastIntValue < maxSafeDecimalNumber {
			v.lastIntValue = 16*v.lastIntValue + digitToInt(v.r.cp1)
		}
		v.advance()
	}
	return v.index() != start
}

func (v *Validator) eatLegacyOctalEscapeSequence() bool {
	if v.eatOctalDigit() {
		n1 := v.lastIntValue
		if v.eatOctalDigit() {
			n2 := v.lastIntValue
			if n1 <= 3 && v.eatOctalDigit() {
				v.lastIntValue = n1*64 + n2*8 + v.lastIntValue
			} else {
				v.lastIntValue = n1*8 + n2
			}
		} else {
			v.lastIntValue = n1
		}
		return true
	}
	return false
}

func (v *Validator) eatOctalDigit() bool {
	cp := v.r.cp1
	if isOctalDigit(cp) {
		v.advance()
		v.lastIntValue = cp - digitZero
		return true
	}
	v.lastIntValue = 0
	return false
}

func (v *Validator) eatFixedHexDigits(length int) bool {
	start := v.index()
	v.lastIntValue = 0
	for i := 0; i < length; i++ {
		cp := v.r.cp1
		if !isHexDigit(cp) {
			v.rewind(start)
			return false
		}
		v.lastIntValue = 16*v.lastIntValue + digitToInt(cp)
		v.advance()
	}
	return true
}

func (v *Validator) eatModifiers() bool {
	ate := false
	for isRegularExpressionModifier(v.r.cp1) {
		v.advance()
		ate = true
	}
	return ate
}

func (v *Validator) parseModifiers(start, end int) Flags {
	f := v.parseFlags(v.r.s, start, end)
	return Flags{IgnoreCase: f.IgnoreCase, Multiline: f.Multiline, DotAll: f.DotAll}
}

func (v *Validator) parseFlags(source []uint16, start, end int) Flags {
	var flags Flags
	valid := map[int]*bool{latinSmallG: &flags.Global, latinSmallI: &flags.IgnoreCase, latinSmallM: &flags.Multiline}
	if v.ecmaVersion() >= 2015 {
		valid[latinSmallU] = &flags.Unicode
		valid[latinSmallY] = &flags.Sticky
		if v.ecmaVersion() >= 2018 {
			valid[latinSmallS] = &flags.DotAll
			if v.ecmaVersion() >= 2022 {
				valid[latinSmallD] = &flags.HasIndices
				if v.ecmaVersion() >= 2024 {
					valid[latinSmallV] = &flags.UnicodeSets
				}
			}
		}
	}
	for i := start; i < end; i++ {
		flag := int(source[i])
		ch := FromCodePoint(flag)
		if p, ok := valid[flag]; ok {
			if *p {
				v.raiseWith("Duplicated flag '"+ch+"'", start, v.unicodeMode && !v.unicodeSetsMode, v.unicodeSetsMode)
			}
			*p = true
		} else {
			v.raiseWith("Invalid flag '"+ch+"'", start, v.unicodeMode && !v.unicodeSetsMode, v.unicodeSetsMode)
		}
	}
	return flags
}
