package css

// The tokenizer of CSSTree 3.6.9 (lib/tokenizer/index.js, utils.js and
// char-code-definitions.js, MIT license), which the lexer runs on the
// values it matches. It works on UTF-16 code units, as CSSTree does on
// JavaScript strings.

import (
	"unicode/utf16"
)

// Token types of CSSTree (lib/tokenizer/types.js).
const (
	tEOF = iota
	tIdent
	tFunction
	tAtKeyword
	tHash
	tString
	tBadString
	tURL
	tBadURL
	tDelim
	tNumber
	tPercentage
	tDimension
	tWhiteSpace
	tCDO
	tCDC
	tColon
	tSemicolon
	tComma
	tLeftSquareBracket
	tRightSquareBracket
	tLeftParenthesis
	tRightParenthesis
	tLeftCurlyBracket
	tRightCurlyBracket
	tComment
)

// u16 is a string as UTF-16 code units.
type u16 []uint16

func toU16(s string) u16 { return utf16.Encode([]rune(s)) }

func (s u16) String() string { return string(utf16.Decode(s)) }

// at returns the code unit at i, or -1 past the end, as charCodeAt gives
// NaN, which equals no code.
func (s u16) at(i int) int {
	if i < 0 || i >= len(s) {
		return -1
	}
	return int(s[i])
}

// get returns the code unit at i, or 0 past the end (getCharCode).
func (s u16) get(i int) int {
	if i < 0 || i >= len(s) {
		return 0
	}
	return int(s[i])
}

func u16len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func isDigit(c int) bool { return c >= 0x30 && c <= 0x39 }
func isHexDigit(c int) bool {
	return isDigit(c) || (c >= 0x41 && c <= 0x46) || (c >= 0x61 && c <= 0x66)
}
func isUppercaseLetter(c int) bool { return c >= 0x41 && c <= 0x5A }
func isLetter(c int) bool          { return isUppercaseLetter(c) || (c >= 0x61 && c <= 0x7A) }
func isNameStart(c int) bool       { return isLetter(c) || c >= 0x80 || c == 0x5F }
func isName(c int) bool            { return isNameStart(c) || isDigit(c) || c == 0x2D }
func isNewline(c int) bool         { return c == 0x0A || c == 0x0D || c == 0x0C }
func isWhiteSpace(c int) bool      { return isNewline(c) || c == 0x20 || c == 0x09 }
func isNonPrintable(c int) bool {
	return (c >= 0 && c <= 8) || c == 0x0B || (c >= 0x0E && c <= 0x1F) || c == 0x7F
}

func isValidEscape(first, second int) bool {
	return first == 0x5C && !isNewline(second) && second != 0
}

func isIdentifierStart(first, second, third int) bool {
	if first == 0x2D {
		return isNameStart(second) || second == 0x2D || isValidEscape(second, third)
	}
	if isNameStart(first) {
		return true
	}
	if first == 0x5C {
		return isValidEscape(first, second)
	}
	return false
}

func isNumberStart(first, second, third int) bool {
	if first == 0x2B || first == 0x2D {
		return isDigit(second) || (second == 0x2E && isDigit(third))
	}
	if first == 0x2E {
		return isDigit(second)
	}
	return isDigit(first)
}

const (
	whiteSpaceCategory   = 0x82
	digitCategory        = 0x83
	nameStartCategory    = 0x84
	nonPrintableCategory = 0x85
	eofCategory          = 0x80
)

func charCodeCategory(c int) int {
	if c >= 0x80 {
		return nameStartCategory
	}
	switch {
	case isWhiteSpace(c):
		return whiteSpaceCategory
	case isDigit(c):
		return digitCategory
	case isNameStart(c):
		return nameStartCategory
	case isNonPrintable(c):
		return nonPrintableCategory
	case c == 0:
		return eofCategory
	}
	return c
}

func getNewlineLength(s u16, offset, code int) int {
	if code == 13 && s.get(offset+1) == 10 {
		return 2
	}
	return 1
}

func cmpChar(s u16, offset, reference int) bool {
	c := s.at(offset)
	if isUppercaseLetter(c) {
		c |= 32
	}
	return c == reference
}

// cmpStr compares s[start:end] with a lower case ASCII reference, ignoring
// the case of s.
func cmpStr(s u16, start, end int, reference string) bool {
	if end-start != len(reference) || start < 0 || end > len(s) {
		return false
	}
	for i := start; i < end; i++ {
		c := int(s[i])
		if isUppercaseLetter(c) {
			c |= 32
		}
		if c != int(reference[i-start]) {
			return false
		}
	}
	return true
}

func findWhiteSpaceEnd(s u16, offset int) int {
	for ; offset < len(s); offset++ {
		if !isWhiteSpace(int(s[offset])) {
			break
		}
	}
	return offset
}

func findDecimalNumberEnd(s u16, offset int) int {
	for ; offset < len(s); offset++ {
		if !isDigit(int(s[offset])) {
			break
		}
	}
	return offset
}

func consumeEscaped(s u16, offset int) int {
	offset += 2
	if isHexDigit(s.get(offset - 1)) {
		for maxOffset := min(len(s), offset+5); offset < maxOffset; offset++ {
			if !isHexDigit(s.get(offset)) {
				break
			}
		}
		code := s.get(offset)
		if isWhiteSpace(code) {
			offset += getNewlineLength(s, offset, code)
		}
	}
	return offset
}

func consumeName(s u16, offset int) int {
	for ; offset < len(s); offset++ {
		code := int(s[offset])
		if isName(code) {
			continue
		}
		if isValidEscape(code, s.get(offset+1)) {
			offset = consumeEscaped(s, offset) - 1
			continue
		}
		break
	}
	return offset
}

func consumeNumber(s u16, offset int) int {
	code := s.at(offset)
	if code == 0x2B || code == 0x2D {
		offset++
		code = s.at(offset)
	}
	if isDigit(code) {
		offset = findDecimalNumberEnd(s, offset+1)
		code = s.at(offset)
	}
	if code == 0x2E && isDigit(s.at(offset+1)) {
		offset += 2
		offset = findDecimalNumberEnd(s, offset)
	}
	if cmpChar(s, offset, 'e') {
		sign := 0
		code = s.at(offset + 1)
		if code == 0x2D || code == 0x2B {
			sign = 1
			code = s.at(offset + 2)
		}
		if isDigit(code) {
			offset = findDecimalNumberEnd(s, offset+1+sign+1)
		}
	}
	return offset
}

func consumeBadURLRemnants(s u16, offset int) int {
	for ; offset < len(s); offset++ {
		code := int(s[offset])
		if code == 0x29 {
			offset++
			break
		}
		if isValidEscape(code, s.get(offset+1)) {
			offset = consumeEscaped(s, offset)
		}
	}
	return offset
}

func indexOfU16(s u16, sub string, from int) int {
	needle := toU16(sub)
	for i := from; i+len(needle) <= len(s); i++ {
		match := true
		for j := range needle {
			if s[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// tokenize calls onToken with the type, start and end of each token of
// source, in UTF-16 offsets.
func tokenize(source u16, onToken func(kind, start, end int)) {
	n := len(source)
	get := source.get
	offset := 0
	if c := get(0); c == 0xFEFF || c == 0xFFFE {
		offset = 1
	}
	start := offset
	var kind int

	consumeNumericToken := func() {
		offset = consumeNumber(source, offset)
		if isIdentifierStart(get(offset), get(offset+1), get(offset+2)) {
			kind = tDimension
			offset = consumeName(source, offset)
			return
		}
		if get(offset) == 0x25 {
			kind = tPercentage
			offset++
			return
		}
		kind = tNumber
	}
	consumeURLToken := func() {
		kind = tURL
		offset = findWhiteSpaceEnd(source, offset)
		for ; offset < n; offset++ {
			code := int(source[offset])
			switch charCodeCategory(code) {
			case 0x29:
				offset++
				return
			case whiteSpaceCategory:
				offset = findWhiteSpaceEnd(source, offset)
				if get(offset) == 0x29 || offset >= n {
					if offset < n {
						offset++
					}
					return
				}
				offset = consumeBadURLRemnants(source, offset)
				kind = tBadURL
				return
			case 0x22, 0x27, 0x28, nonPrintableCategory:
				offset = consumeBadURLRemnants(source, offset)
				kind = tBadURL
				return
			case 0x5C:
				if isValidEscape(code, get(offset+1)) {
					offset = consumeEscaped(source, offset) - 1
					break
				}
				offset = consumeBadURLRemnants(source, offset)
				kind = tBadURL
				return
			}
		}
	}
	consumeIdentLikeToken := func() {
		nameStart := offset
		offset = consumeName(source, offset)
		if cmpStr(source, nameStart, offset, "url") && get(offset) == 0x28 {
			offset = findWhiteSpaceEnd(source, offset+1)
			if get(offset) == 0x22 || get(offset) == 0x27 {
				kind = tFunction
				offset = nameStart + 4
				return
			}
			consumeURLToken()
			return
		}
		if get(offset) == 0x28 {
			kind = tFunction
			offset++
			return
		}
		kind = tIdent
	}
	consumeStringToken := func() {
		ending := get(offset)
		offset++
		kind = tString
		for ; offset < n; offset++ {
			code := int(source[offset])
			switch charCodeCategory(code) {
			case ending:
				offset++
				return
			case whiteSpaceCategory:
				if isNewline(code) {
					offset += getNewlineLength(source, offset, code)
					kind = tBadString
					return
				}
			case 0x5C:
				if offset == n-1 {
					break
				}
				next := get(offset + 1)
				if isNewline(next) {
					offset += getNewlineLength(source, offset+1, next)
				} else if isValidEscape(code, next) {
					offset = consumeEscaped(source, offset) - 1
				}
			}
		}
	}

	for offset < n {
		code := int(source[offset])
		switch charCodeCategory(code) {
		case whiteSpaceCategory:
			kind = tWhiteSpace
			offset = findWhiteSpaceEnd(source, offset+1)
		case 0x22, 0x27:
			consumeStringToken()
		case 0x23:
			if isName(get(offset+1)) || isValidEscape(get(offset+1), get(offset+2)) {
				kind = tHash
				offset = consumeName(source, offset+1)
			} else {
				kind = tDelim
				offset++
			}
		case 0x28:
			kind = tLeftParenthesis
			offset++
		case 0x29:
			kind = tRightParenthesis
			offset++
		case 0x2B, 0x2E:
			if isNumberStart(code, get(offset+1), get(offset+2)) {
				consumeNumericToken()
			} else {
				kind = tDelim
				offset++
			}
		case 0x2C:
			kind = tComma
			offset++
		case 0x2D:
			switch {
			case isNumberStart(code, get(offset+1), get(offset+2)):
				consumeNumericToken()
			case get(offset+1) == 0x2D && get(offset+2) == 0x3E:
				kind = tCDC
				offset += 3
			case isIdentifierStart(code, get(offset+1), get(offset+2)):
				consumeIdentLikeToken()
			default:
				kind = tDelim
				offset++
			}
		case 0x2F:
			if get(offset+1) == 0x2A {
				kind = tComment
				offset = indexOfU16(source, "*/", offset+2)
				if offset == -1 {
					offset = n
				} else {
					offset += 2
				}
			} else {
				kind = tDelim
				offset++
			}
		case 0x3A:
			kind = tColon
			offset++
		case 0x3B:
			kind = tSemicolon
			offset++
		case 0x3C:
			if get(offset+1) == 0x21 && get(offset+2) == 0x2D && get(offset+3) == 0x2D {
				kind = tCDO
				offset += 4
			} else {
				kind = tDelim
				offset++
			}
		case 0x40:
			if isIdentifierStart(get(offset+1), get(offset+2), get(offset+3)) {
				kind = tAtKeyword
				offset = consumeName(source, offset+1)
			} else {
				kind = tDelim
				offset++
			}
		case 0x5B:
			kind = tLeftSquareBracket
			offset++
		case 0x5C:
			if isValidEscape(code, get(offset+1)) {
				consumeIdentLikeToken()
			} else {
				kind = tDelim
				offset++
			}
		case 0x5D:
			kind = tRightSquareBracket
			offset++
		case 0x7B:
			kind = tLeftCurlyBracket
			offset++
		case 0x7D:
			kind = tRightCurlyBracket
			offset++
		case digitCategory:
			consumeNumericToken()
		case nameStartCategory:
			consumeIdentLikeToken()
		default:
			kind = tDelim
			offset++
		}
		onToken(kind, start, offset)
		start = offset
	}
}
