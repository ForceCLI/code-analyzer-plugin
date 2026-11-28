package tseslint

import (
	"strconv"
	"unicode/utf16"
)

// naturalCompare ports natural-compare 1.4.0 (without String.alphabet):
// it compares strings by UTF-16 code units in its own character order,
// with runs of digits that start with 1-9 compared as numbers.
func naturalCompare(a, b string) int {
	if a == b {
		return 0
	}
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	getCode := func(s []uint16, pos int) float64 {
		code := 0
		if pos < len(s) {
			code = int(s[pos])
		}
		switch {
		case code < 45 || code > 127:
		case code < 46:
			code = 65
		case code < 48:
			code--
		case code < 58:
			code += 18
		case code < 65:
			code -= 11
		case code < 91:
			code += 11
		case code < 97:
			code -= 37
		case code < 123:
			code += 5
		default:
			code -= 63
		}
		return float64(code)
	}
	number := func(s []uint16, pos int) (float64, int) {
		i := pos
		for {
			c := getCode(s, i)
			if !(c < 76 && c > 65) {
				break
			}
			i++
		}
		n, _ := strconv.ParseFloat(string(utf16.Decode(s[pos-1:i])), 64)
		return n, i
	}
	var codeA float64
	codeB := 1.0
	posA, posB := 0, 0
	for codeB != 0 {
		codeA = getCode(ua, posA)
		posA++
		codeB = getCode(ub, posB)
		posB++
		if codeA < 76 && codeB < 76 && codeA > 66 && codeB > 66 {
			codeA, posA = number(ua, posA)
			codeB, posB = number(ub, posB)
		}
		if codeA != codeB {
			if codeA < codeB {
				return -1
			}
			return 1
		}
	}
	return 0
}
