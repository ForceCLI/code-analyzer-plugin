package summit

import (
	"math"
	"strconv"
	"strings"
)

// JavaDoubleToString formats a double as java.lang.Double.toString does,
// using the shortest decimal representation that round-trips (the JDK 19+
// algorithm; older JDKs sometimes print more digits).
func JavaDoubleToString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		if math.Signbit(v) {
			return "-0.0"
		}
		return "0.0"
	}
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	s := strconv.FormatFloat(v, 'e', -1, 64)
	mant, expStr, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	if v >= 1e-3 && v < 1e7 {
		point := exp + 1
		switch {
		case point <= 0:
			return sign + "0." + strings.Repeat("0", -point) + digits
		case point >= len(digits):
			return sign + digits + strings.Repeat("0", point-len(digits)) + ".0"
		default:
			return sign + digits[:point] + "." + digits[point:]
		}
	}
	frac := digits[1:]
	if frac == "" {
		frac = "0"
	}
	return sign + digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
}

// JavaBigDecimalToString returns new java.math.BigDecimal(text).toString()
// for a decimal literal of the form digits? '.' digits.
func JavaBigDecimalToString(text string) (string, bool) {
	intPart, fracPart, _ := strings.Cut(text, ".")
	all := intPart + fracPart
	if all == "" {
		return "", false
	}
	for _, r := range all {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	coeff := strings.TrimLeft(all, "0")
	if coeff == "" {
		coeff = "0"
	}
	scale := len(fracPart)
	if scale == 0 {
		return coeff, true
	}
	adjusted := -scale + (len(coeff) - 1)
	if adjusted >= -6 {
		if len(coeff) > scale {
			return coeff[:len(coeff)-scale] + "." + coeff[len(coeff)-scale:], true
		}
		return "0." + strings.Repeat("0", scale-len(coeff)) + coeff, true
	}
	out := coeff[:1]
	if len(coeff) > 1 {
		out += "." + coeff[1:]
	}
	out += "E"
	if adjusted >= 0 {
		out += "+"
	}
	return out + strconv.Itoa(adjusted), true
}
