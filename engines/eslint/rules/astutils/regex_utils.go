package astutils

import (
	"strconv"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
)

// This file ports ESLint 9.39.5's lib/rules/utils/regular-expressions.js,
// char-source.js and unicode/.

// RegexppLatestEcmaVersion is the latest ECMAScript version of regexpp
// (REGEXPP_LATEST_ECMA_VERSION).
const RegexppLatestEcmaVersion = regexpp.LatestEcmaVersion

// IsValidWithUnicodeFlag reports whether pattern would be valid with the u
// flag (flag "u") or the v flag (flag "v") in ecmaVersion.
func IsValidWithUnicodeFlag(ecmaVersion int, pattern string, flag string) bool {
	if flag == "u" && ecmaVersion <= 5 {
		return false
	}
	if flag == "v" && ecmaVersion <= 2023 {
		return false
	}
	flags := &regexpp.PatternFlags{UnicodeSets: true}
	if flag == "u" {
		flags = &regexpp.PatternFlags{Unicode: true}
	}
	validator := regexpp.NewValidator(regexpp.Options{EcmaVersion: min(ecmaVersion, RegexppLatestEcmaVersion)}, nil)
	return validator.ValidatePattern(pattern, flags) == nil
}

// CodeUnit is a code unit of the value of a string literal or template,
// with the offsets (in UTF-16 code units) of the source text that writes
// it.
type CodeUnit struct {
	Start, End int
}

var simpleEscapeSequences = map[uint16]bool{'b': true, 'f': true, 'n': true, 'r': true, 't': true, 'v': true}

type textReader struct {
	source []uint16
	pos    int
}

func (r *textReader) at(offset int) int {
	i := r.pos + offset
	if i < 0 || i >= len(r.source) {
		return -1
	}
	return int(r.source[i])
}

func isHexUnit(c int) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// readEscapeSequenceOrLineContinuation reads an escape sequence at a
// backslash and returns the number of code units it stands for.
func (r *textReader) readEscapeSequenceOrLineContinuation() int {
	char := r.at(1)
	r.pos += 2
	if char >= 0 && simpleEscapeSequences[uint16(char)] {
		return 1
	}
	switch char {
	case 'x':
		r.pos += 2
		return 1
	case 'u':
		if r.at(0) == '{' {
			end := r.pos + 1
			for end < len(r.source) && isHexUnit(int(r.source[end])) {
				end++
			}
			if end > r.pos+1 && end < len(r.source) && r.source[end] == '}' {
				cp, _ := strconv.ParseInt(regexpp.FromUTF16(r.source[r.pos+1:end]), 16, 64)
				r.pos = end + 1
				if cp > 0xffff {
					return 2
				}
				return 1
			}
		}
		r.pos += 4
		return 1
	case '\r':
		if r.at(0) == '\n' {
			r.pos++
		}
		return 0
	case '\n', 0x2028, 0x2029:
		return 0
	case '0', '1', '2', '3', '4', '5', '6', '7':
		maxLength := 3
		if char >= '4' {
			maxLength = 2
		}
		n := 0
		for n < maxLength && r.at(n-1) >= '0' && r.at(n-1) <= '7' {
			n++
		}
		r.pos += n - 1
		return 1
	}
	return 1
}

func (r *textReader) mapEscapeSequenceOrLineContinuation() []CodeUnit {
	start := r.pos
	length := r.readEscapeSequenceOrLineContinuation()
	unit := CodeUnit{Start: start, End: r.pos}
	switch length {
	case 0:
		return nil
	case 1:
		return []CodeUnit{unit}
	}
	return []CodeUnit{unit, unit}
}

// ParseStringLiteral returns the code units of the value of a string
// literal's source text, with the offsets of the text that writes each.
func ParseStringLiteral(source []uint16) []CodeUnit {
	r := &textReader{source: source}
	quote := r.at(0)
	r.pos++
	var codeUnits []CodeUnit
	for {
		char := r.at(0)
		if char == quote || char == -1 {
			break
		}
		if char == '\\' {
			codeUnits = append(codeUnits, r.mapEscapeSequenceOrLineContinuation()...)
		} else {
			codeUnits = append(codeUnits, CodeUnit{Start: r.pos, End: r.pos + 1})
			r.pos++
		}
	}
	return codeUnits
}

// ParseTemplateToken returns the code units of the first quasi of a
// template literal's source text.
func ParseTemplateToken(source []uint16) []CodeUnit {
	r := &textReader{source: source, pos: 1}
	var codeUnits []CodeUnit
	for {
		char := r.at(0)
		if char == '`' || char == -1 || (char == '$' && r.at(1) == '{') {
			break
		}
		if char == '\\' {
			codeUnits = append(codeUnits, r.mapEscapeSequenceOrLineContinuation()...)
		} else {
			length := 1
			if char == '\r' && r.at(1) == '\n' {
				length = 2
			}
			codeUnits = append(codeUnits, CodeUnit{Start: r.pos, End: r.pos + length})
			r.pos += length
		}
	}
	return codeUnits
}

// IsCombiningCharacter reports whether a code point is a mark (Mc, Me or
// Mn).
func IsCombiningCharacter(codePoint int) bool {
	return unicode.In(rune(codePoint), unicode.Mc, unicode.Me, unicode.Mn)
}

// IsEmojiModifier reports whether a code point is an emoji modifier.
func IsEmojiModifier(code int) bool {
	return code >= 0x1f3fb && code <= 0x1f3ff
}

// IsRegionalIndicatorSymbol reports whether a code point is a regional
// indicator symbol.
func IsRegionalIndicatorSymbol(code int) bool {
	return code >= 0x1f1e6 && code <= 0x1f1ff
}

// IsSurrogatePair reports whether two code units form a surrogate pair.
func IsSurrogatePair(lead, tail int) bool {
	return lead >= 0xd800 && lead < 0xdc00 && tail >= 0xdc00 && tail < 0xe000
}
