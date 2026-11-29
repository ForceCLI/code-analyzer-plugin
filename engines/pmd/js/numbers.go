package js

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// javaDouble formats a double as Java's Double.toString does: decimal
// notation with at least one digit after the point for magnitudes from
// 10^-3 to 10^7, and computerized scientific notation ("1.0E21") outside
// that range. The digits are the shortest that identify the value.
func javaDouble(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	abs := math.Abs(f)
	if abs >= 1e-3 && abs < 1e7 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	mant, exp, _ := strings.Cut(s, "e")
	if !strings.Contains(mant, ".") {
		mant += ".0"
	}
	e, _ := strconv.Atoi(exp)
	return mant + "E" + strconv.Itoa(e)
}

// numberInfo returns the NormalizedImage and Inaccurate attributes of a
// NumberLiteral (ASTNumberLiteral.getNormalizedImage and isInaccurate):
// the literal without separators, hexadecimal, binary and octal literals
// in decimal, "e" as "E" and ".0" added to an integer; it is inaccurate
// when the double nearest to it does not have its exact value.
//
// PMD converts the radix literals with Integer.parseInt, which throws for
// a value above 2^31-1, and compares with BigDecimal.valueOf, which throws
// for an infinite double; the attributes are then null (see "Upstream
// bugs not reproduced"). The port converts any value.
func (n *Node) numberInfo() (normalized string, inaccurate bool) {
	image := strings.ReplaceAll(n.Value, "_", "")
	for _, p := range []struct {
		prefix string
		base   int
	}{{"0x", 16}, {"0X", 16}, {"0b", 2}, {"0B", 2}, {"0o", 8}, {"0O", 8}} {
		if strings.HasPrefix(image, p.prefix) {
			if v, ok := new(big.Int).SetString(image[2:], p.base); ok {
				image = v.String()
			}
			break
		}
	}
	image = strings.ReplaceAll(image, "e", "E")
	if !strings.Contains(image, ".") && !strings.Contains(image, "E") {
		image += ".0"
	}
	exact, ok := new(big.Rat).SetString(strings.Replace(image, "E", "e", 1))
	if !ok {
		return image, false
	}
	f, _ := exact.Float64()
	if math.IsInf(f, 0) {
		return image, true
	}
	converted, _ := new(big.Rat).SetString(strings.Replace(javaDouble(f), "E", "e", 1))
	return image, exact.Cmp(converted) != 0
}
