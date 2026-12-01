package css

// The generic types of CSSTree 3.6.9's lexer (lib/lexer/generic.js,
// generic-an-plus-b.js, generic-urange.js, generic-const.js and units.js,
// MIT license). A generic type is a function of the current token, a
// getter of the following tokens and the range options of the type; it
// returns the number of tokens it matches.

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

type genericFunc func(tok *token, next func(int) *token, opts *typeRange) int

var cssWideKeywords = []string{"initial", "inherit", "unset", "revert", "revert-layer"}

var unitGroups = map[string][]string{
	"length": {"cm", "mm", "q", "in", "pt", "pc", "px", "em", "rem", "ex", "rex", "cap", "rcap", "ch", "rch", "ic", "ric",
		"lh", "rlh", "vw", "svw", "lvw", "dvw", "vh", "svh", "lvh", "dvh", "vi", "svi", "lvi", "dvi", "vb", "svb", "lvb", "dvb",
		"vmin", "svmin", "lvmin", "dvmin", "vmax", "svmax", "lvmax", "dvmax", "cqw", "cqh", "cqi", "cqb", "cqmin", "cqmax"},
	"angle":      {"deg", "grad", "rad", "turn"},
	"time":       {"s", "ms"},
	"frequency":  {"hz", "khz"},
	"resolution": {"dpi", "dpcm", "dppx", "x"},
	"flex":       {"fr"},
	"decibel":    {"db"},
	"semitones":  {"st"},
}

var (
	calcFunctionNames                 = []string{"calc(", "-moz-calc(", "-webkit-calc("}
	comparisonFunctionNames           = []string{"min(", "max(", "clamp("}
	steppedValueFunctionNames         = []string{"round(", "mod(", "rem("}
	trigNumberFunctionNames           = []string{"sin(", "cos(", "tan("}
	trigAngleFunctionNames            = []string{"asin(", "acos(", "atan(", "atan2("}
	otherNumberFunctionNames          = []string{"pow(", "sqrt(", "log(", "exp(", "sign("}
	expNumberDimensionPercentageNames = []string{"hypot("}
	signFunctionNames                 = []string{"abs("}
	numberFunctionNames               = concat(calcFunctionNames, comparisonFunctionNames, steppedValueFunctionNames, trigNumberFunctionNames, otherNumberFunctionNames, expNumberDimensionPercentageNames, signFunctionNames)
	percentageFunctionNames           = concat(calcFunctionNames, comparisonFunctionNames, steppedValueFunctionNames, expNumberDimensionPercentageNames, signFunctionNames)
	dimensionFunctionNames            = concat(calcFunctionNames, comparisonFunctionNames, steppedValueFunctionNames, trigAngleFunctionNames, expNumberDimensionPercentageNames, signFunctionNames)
	balancePair                       = map[int]int{tFunction: tRightParenthesis, tLeftParenthesis: tRightParenthesis, tLeftSquareBracket: tRightSquareBracket, tLeftCurlyBracket: tRightCurlyBracket}
)

func concat(lists ...[]string) []string {
	var r []string
	for _, l := range lists {
		r = append(r, l...)
	}
	return r
}

func eqStr(actual, expected string) bool {
	s := toU16(actual)
	return cmpStr(s, 0, len(s), expected)
}

func eqStrAny(actual string, expected []string) bool {
	for _, e := range expected {
		if eqStr(actual, e) {
			return true
		}
	}
	return false
}

func isPostfixIEHack(s u16, offset int) bool {
	if offset != len(s)-2 {
		return false
	}
	return s.get(offset) == 0x5C && isDigit(s.get(offset+1))
}

// jsNumber is JavaScript's Number() of a string.
func jsNumber(s string) float64 { return jsvalue.StringToNumber(s) }

func outOfRange(opts *typeRange, value u16, numEnd int) bool {
	if opts == nil {
		return false
	}
	text := value
	if numEnd != len(value) {
		text = value[:numEnd]
	}
	num := jsNumber(text.String())
	if math.IsNaN(num) {
		return true
	}
	if min, ok := opts.Min.(float64); ok && num < min {
		return true
	}
	if max, ok := opts.Max.(float64); ok && num > max {
		return true
	}
	return false
}

func consumeFunction(tok *token, next func(int) *token) int {
	balanceCloseType := 0
	var balanceStash []int
	length := 0
scan:
	for tok != nil {
		switch tok.kind {
		case tRightCurlyBracket, tRightParenthesis, tRightSquareBracket:
			if tok.kind != balanceCloseType {
				break scan
			}
			balanceCloseType = balanceStash[len(balanceStash)-1]
			balanceStash = balanceStash[:len(balanceStash)-1]
			if len(balanceStash) == 0 {
				length++
				break scan
			}
		case tFunction, tLeftParenthesis, tLeftSquareBracket, tLeftCurlyBracket:
			balanceStash = append(balanceStash, balanceCloseType)
			balanceCloseType = balancePair[tok.kind]
		}
		length++
		tok = next(length)
	}
	return length
}

func mathFunc(next genericFunc, functionNames []string) genericFunc {
	return func(tok *token, getNext func(int) *token, opts *typeRange) int {
		if tok == nil {
			return 0
		}
		if tok.kind == tFunction && eqStrAny(tok.value, functionNames) {
			return consumeFunction(tok, getNext)
		}
		return next(tok, getNext, opts)
	}
}

func tokenType(kind int) genericFunc {
	return func(tok *token, _ func(int) *token, _ *typeRange) int {
		if tok == nil || tok.kind != kind {
			return 0
		}
		return 1
	}
}

func customIdent(tok *token, _ func(int) *token, _ *typeRange) int {
	if tok == nil || tok.kind != tIdent {
		return 0
	}
	name := strings.ToLower(tok.value)
	if eqStrAny(name, cssWideKeywords) || eqStr(name, "default") {
		return 0
	}
	return 1
}

func dashedIdent(tok *token, _ func(int) *token, _ *typeRange) int {
	if tok == nil || tok.kind != tIdent {
		return 0
	}
	v := toU16(tok.value)
	if v.get(0) != '-' || v.get(1) != '-' {
		return 0
	}
	return 1
}

func customPropertyName(tok *token, next func(int) *token, opts *typeRange) int {
	if dashedIdent(tok, next, opts) == 0 || tok.value == "--" {
		return 0
	}
	return 1
}

func hexColor(tok *token, _ func(int) *token, _ *typeRange) int {
	if tok == nil || tok.kind != tHash {
		return 0
	}
	v := toU16(tok.value)
	length := len(v)
	if length != 4 && length != 5 && length != 7 && length != 9 {
		return 0
	}
	for i := 1; i < length; i++ {
		if !isHexDigit(v.get(i)) {
			return 0
		}
	}
	return 1
}

func idSelector(tok *token, _ func(int) *token, _ *typeRange) int {
	if tok == nil || tok.kind != tHash {
		return 0
	}
	v := toU16(tok.value)
	if !isIdentifierStart(v.get(1), v.get(2), v.get(3)) {
		return 0
	}
	return 1
}

func declarationValue(allowSemicolonAndBang bool) genericFunc {
	return func(tok *token, next func(int) *token, _ *typeRange) int {
		if tok == nil {
			return 0
		}
		balanceCloseType := 0
		var balanceStash []int
		length := 0
	scan:
		for tok != nil {
			switch tok.kind {
			case tBadString, tBadURL:
				break scan
			case tRightCurlyBracket, tRightParenthesis, tRightSquareBracket:
				if tok.kind != balanceCloseType {
					break scan
				}
				balanceCloseType = balanceStash[len(balanceStash)-1]
				balanceStash = balanceStash[:len(balanceStash)-1]
			case tSemicolon:
				if !allowSemicolonAndBang && balanceCloseType == 0 {
					break scan
				}
			case tDelim:
				if !allowSemicolonAndBang && balanceCloseType == 0 && tok.value == "!" {
					break scan
				}
			case tFunction, tLeftParenthesis, tLeftSquareBracket, tLeftCurlyBracket:
				balanceStash = append(balanceStash, balanceCloseType)
				balanceCloseType = balancePair[tok.kind]
			}
			length++
			tok = next(length)
		}
		return length
	}
}

func dimension(units []string) genericFunc {
	var set map[string]bool
	if units != nil {
		set = map[string]bool{}
		for _, u := range units {
			set[u] = true
		}
	}
	return func(tok *token, _ func(int) *token, opts *typeRange) int {
		if tok == nil || tok.kind != tDimension {
			return 0
		}
		v := toU16(tok.value)
		numberEnd := consumeNumber(v, 0)
		if set != nil {
			reverseSolidus := -1
			for i := numberEnd; i < len(v); i++ {
				if v[i] == '\\' {
					reverseSolidus = i
					break
				}
			}
			var unit u16
			if reverseSolidus == -1 || !isPostfixIEHack(v, reverseSolidus) {
				unit = v[numberEnd:]
			} else {
				unit = v[numberEnd:reverseSolidus]
			}
			if !set[strings.ToLower(unit.String())] {
				return 0
			}
		}
		if outOfRange(opts, v, numberEnd) {
			return 0
		}
		return 1
	}
}

func percentage(tok *token, _ func(int) *token, opts *typeRange) int {
	if tok == nil || tok.kind != tPercentage {
		return 0
	}
	v := toU16(tok.value)
	if outOfRange(opts, v, len(v)-1) {
		return 0
	}
	return 1
}

func zero(next genericFunc) genericFunc {
	if next == nil {
		next = func(*token, func(int) *token, *typeRange) int { return 0 }
	}
	return func(tok *token, getNext func(int) *token, opts *typeRange) int {
		if tok != nil && tok.kind == tNumber && jsNumber(tok.value) == 0 {
			return 1
		}
		return next(tok, getNext, opts)
	}
}

func number(tok *token, _ func(int) *token, opts *typeRange) int {
	if tok == nil {
		return 0
	}
	v := toU16(tok.value)
	numberEnd := consumeNumber(v, 0)
	if numberEnd != len(v) && !isPostfixIEHack(v, numberEnd) {
		return 0
	}
	if outOfRange(opts, v, numberEnd) {
		return 0
	}
	return 1
}

func integer(tok *token, _ func(int) *token, opts *typeRange) int {
	if tok == nil || tok.kind != tNumber {
		return 0
	}
	v := toU16(tok.value)
	i := 0
	if c := v.get(0); c == '+' || c == '-' {
		i = 1
	}
	for ; i < len(v); i++ {
		if !isDigit(v.get(i)) {
			return 0
		}
	}
	if outOfRange(opts, v, i) {
		return 0
	}
	return 1
}

func isDelimCode(tok *token, code int) bool {
	return tok != nil && tok.kind == tDelim && toU16(tok.value).at(0) == code
}

func skipSC(tok *token, offset int, next func(int) *token) int {
	for tok != nil && (tok.kind == tWhiteSpace || tok.kind == tComment) {
		offset++
		tok = next(offset)
	}
	return offset
}

func checkInteger(tok *token, valueOffset int, disallowSign bool, offset int) int {
	if tok == nil {
		return 0
	}
	v := toU16(tok.value)
	if c := v.at(valueOffset); c == '+' || c == '-' {
		if disallowSign {
			return 0
		}
		valueOffset++
	}
	for ; valueOffset < len(v); valueOffset++ {
		if !isDigit(v.at(valueOffset)) {
			return 0
		}
	}
	return offset + 1
}

func consumeB(tok *token, offset0 int, next func(int) *token) int {
	sign := false
	offset := skipSC(tok, offset0, next)
	tok = next(offset)
	if tok == nil {
		return offset0
	}
	if tok.kind != tNumber {
		if isDelimCode(tok, '+') || isDelimCode(tok, '-') {
			sign = true
			offset++
			offset = skipSC(next(offset), offset, next)
			tok = next(offset)
			if tok == nil || tok.kind != tNumber {
				return 0
			}
		} else {
			return offset0
		}
	}
	if !sign {
		if c := toU16(tok.value).at(0); c != '+' && c != '-' {
			return 0
		}
	}
	valueOffset := 1
	if sign {
		valueOffset = 0
	}
	return checkInteger(tok, valueOffset, sign, offset)
}

func anPlusB(tok *token, next func(int) *token, _ *typeRange) int {
	offset := 0
	if tok == nil {
		return 0
	}
	v := toU16(tok.value)
	switch {
	case tok.kind == tNumber:
		return checkInteger(tok, 0, false, offset)
	case tok.kind == tIdent && v.at(0) == '-':
		if !cmpChar(v, 1, 'n') {
			return 0
		}
		switch len(v) {
		case 2:
			offset++
			return consumeB(next(offset), offset, next)
		case 3:
			if v.at(2) != '-' {
				return 0
			}
			offset++
			offset = skipSC(next(offset), offset, next)
			return checkInteger(next(offset), 0, true, offset)
		default:
			if v.at(2) != '-' {
				return 0
			}
			return checkInteger(tok, 3, true, offset)
		}
	case tok.kind == tIdent || (isDelimCode(tok, '+') && next(offset+1) != nil && next(offset+1).kind == tIdent):
		if tok.kind != tIdent {
			offset++
			tok = next(offset)
		}
		if tok == nil {
			return 0
		}
		v = toU16(tok.value)
		if !cmpChar(v, 0, 'n') {
			return 0
		}
		switch len(v) {
		case 1:
			offset++
			return consumeB(next(offset), offset, next)
		case 2:
			if v.at(1) != '-' {
				return 0
			}
			offset++
			offset = skipSC(next(offset), offset, next)
			return checkInteger(next(offset), 0, true, offset)
		default:
			if v.at(1) != '-' {
				return 0
			}
			return checkInteger(tok, 2, true, offset)
		}
	case tok.kind == tDimension:
		sign := 0
		if c := v.at(0); c == '+' || c == '-' {
			sign = 1
		}
		i := sign
		for ; i < len(v); i++ {
			if !isDigit(v.at(i)) {
				break
			}
		}
		if i == sign || !cmpChar(v, i, 'n') {
			return 0
		}
		if i+1 == len(v) {
			offset++
			return consumeB(next(offset), offset, next)
		}
		if v.at(i+1) != '-' {
			return 0
		}
		if i+2 == len(v) {
			offset++
			offset = skipSC(next(offset), offset, next)
			return checkInteger(next(offset), 0, true, offset)
		}
		return checkInteger(tok, i+2, true, offset)
	}
	return 0
}

func hexSequence(v u16, offset int, allowDash bool) int {
	hexlen := 0
	for pos := offset; pos < len(v); pos++ {
		code := int(v[pos])
		if code == '-' && allowDash && hexlen != 0 {
			hexSequence(v, offset+hexlen+1, false)
			return 6
		}
		if !isHexDigit(code) {
			return 0
		}
		hexlen++
		if hexlen > 6 {
			return 0
		}
	}
	return hexlen
}

func withQuestionMarkSequence(consumed, length int, next func(int) *token) int {
	if consumed == 0 {
		return 0
	}
	for isDelimCode(next(length), '?') {
		consumed++
		if consumed > 6 {
			return 0
		}
		length++
	}
	return length
}

func urange(tok *token, next func(int) *token, _ *typeRange) int {
	length := 0
	if tok == nil || tok.kind != tIdent || !cmpChar(toU16(tok.value), 0, 'u') {
		return 0
	}
	length++
	tok = next(length)
	if tok == nil {
		return 0
	}
	if isDelimCode(tok, '+') {
		length++
		tok = next(length)
		if tok == nil {
			return 0
		}
		if tok.kind == tIdent {
			length++
			return withQuestionMarkSequence(hexSequence(toU16(tok.value), 0, true), length, next)
		}
		if isDelimCode(tok, '?') {
			length++
			return withQuestionMarkSequence(1, length, next)
		}
		return 0
	}
	if tok.kind == tNumber {
		consumedHexLength := hexSequence(toU16(tok.value), 1, true)
		if consumedHexLength == 0 {
			return 0
		}
		length++
		tok = next(length)
		if tok == nil {
			return length
		}
		if tok.kind == tDimension || tok.kind == tNumber {
			v := toU16(tok.value)
			if v.at(0) != '-' || hexSequence(v, 1, false) == 0 {
				return 0
			}
			return length + 1
		}
		return withQuestionMarkSequence(consumedHexLength, length, next)
	}
	if tok.kind == tDimension {
		length++
		return withQuestionMarkSequence(hexSequence(toU16(tok.value), 1, true), length, next)
	}
	return 0
}

// genericTypes are the generic types of the lexer, which take the place
// of the data's types of the same names.
var genericTypes = func() map[string]genericFunc {
	m := map[string]genericFunc{
		"ident-token":      tokenType(tIdent),
		"function-token":   tokenType(tFunction),
		"at-keyword-token": tokenType(tAtKeyword),
		"hash-token":       tokenType(tHash),
		"string-token":     tokenType(tString),
		"bad-string-token": tokenType(tBadString),
		"url-token":        tokenType(tURL),
		"bad-url-token":    tokenType(tBadURL),
		"delim-token":      tokenType(tDelim),
		"number-token":     tokenType(tNumber),
		"percentage-token": tokenType(tPercentage),
		"dimension-token":  tokenType(tDimension),
		"whitespace-token": tokenType(tWhiteSpace),
		"CDO-token":        tokenType(tCDO),
		"CDC-token":        tokenType(tCDC),
		"colon-token":      tokenType(tColon),
		"semicolon-token":  tokenType(tSemicolon),
		"comma-token":      tokenType(tComma),
		"[-token":          tokenType(tLeftSquareBracket),
		"]-token":          tokenType(tRightSquareBracket),
		"(-token":          tokenType(tLeftParenthesis),
		")-token":          tokenType(tRightParenthesis),
		"{-token":          tokenType(tLeftCurlyBracket),
		"}-token":          tokenType(tRightCurlyBracket),

		"string":               tokenType(tString),
		"ident":                tokenType(tIdent),
		"percentage":           mathFunc(percentage, percentageFunctionNames),
		"zero":                 zero(nil),
		"number":               mathFunc(number, numberFunctionNames),
		"integer":              mathFunc(integer, numberFunctionNames),
		"custom-ident":         customIdent,
		"dashed-ident":         dashedIdent,
		"custom-property-name": customPropertyName,
		"hex-color":            hexColor,
		"id-selector":          idSelector,
		"an-plus-b":            anPlusB,
		"urange":               urange,
		"declaration-value":    declarationValue(false),
		"any-value":            declarationValue(true),

		"dimension": mathFunc(dimension(nil), dimensionFunctionNames),
		"length":    mathFunc(zero(dimension(unitGroups["length"])), dimensionFunctionNames),
	}
	for _, name := range []string{"angle", "decibel", "frequency", "flex", "resolution", "semitones", "time"} {
		m[name] = mathFunc(dimension(unitGroups[name]), dimensionFunctionNames)
	}
	return m
}()
