package jsregex

import (
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// Text is a string as JavaScript holds it: a sequence of UTF-16 code
// units.  Indices into a Text, including those of matches, count code
// units, as JavaScript string indices do.  Several goroutines may match
// regular expressions against one Text at the same time.
type Text struct {
	units []uint16

	// codePoints and unitIndex are built on first use by regular
	// expressions with the u or v flag, which match code points.
	// unitIndex[i] is the code unit index of codePoints[i], with one extra
	// entry for the end of the text.
	codePoints []rune
	unitIndex  []int
	// unitRunes holds the code units as runes for regular expressions
	// without the u or v flag.
	unitRunes []rune

	codePointsOnce sync.Once
	unitRunesOnce  sync.Once
}

// NewText wraps UTF-16 code units.
func NewText(units []uint16) *Text {
	return &Text{units: units}
}

// TextFromString converts a Go string to a Text.  Invalid UTF-8 bytes
// become U+FFFD as in DecodeUTF8.
func TextFromString(s string) *Text {
	return NewText(DecodeUTF8([]byte(s)))
}

// Units returns the code units of the text.
func (t *Text) Units() []uint16 {
	return t.units
}

// Len returns the length of the text in code units.
func (t *Text) Len() int {
	return len(t.units)
}

// String converts the text to a Go string.  Unpaired surrogates become
// U+FFFD.
func (t *Text) String() string {
	return UnitsToString(t.units)
}

// Slice returns the code units from start to end.
func (t *Text) Slice(start, end int) []uint16 {
	return t.units[start:end]
}

func (t *Text) runesFor(unicodeMode bool) []rune {
	if unicodeMode {
		t.buildCodePoints()
		return t.codePoints
	}
	t.unitRunesOnce.Do(func() {
		t.unitRunes = make([]rune, len(t.units))
		for i, u := range t.units {
			t.unitRunes[i] = rune(u)
		}
	})
	return t.unitRunes
}

func (t *Text) buildCodePoints() {
	t.codePointsOnce.Do(t.buildCodePointsOnce)
}

func (t *Text) buildCodePointsOnce() {
	t.codePoints = make([]rune, 0, len(t.units))
	t.unitIndex = make([]int, 0, len(t.units)+1)
	for i := 0; i < len(t.units); i++ {
		u := t.units[i]
		t.unitIndex = append(t.unitIndex, i)
		if isHighSurrogate(rune(u)) && i+1 < len(t.units) && isLowSurrogate(rune(t.units[i+1])) {
			t.codePoints = append(t.codePoints, utf16.DecodeRune(rune(u), rune(t.units[i+1])))
			i++
			continue
		}
		t.codePoints = append(t.codePoints, rune(u))
	}
	t.unitIndex = append(t.unitIndex, len(t.units))
}

// codePointIndex returns the index of the code point that contains the
// code unit at unitIndex.
func (t *Text) codePointIndex(unitIndex int) int {
	t.buildCodePoints()
	lo, hi := 0, len(t.unitIndex)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if t.unitIndex[mid] <= unitIndex {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

func isHighSurrogate(r rune) bool { return r >= 0xD800 && r <= 0xDBFF }
func isLowSurrogate(r rune) bool  { return r >= 0xDC00 && r <= 0xDFFF }

// DecodeUTF8 decodes bytes to UTF-16 code units the way Node.js decodes a
// Buffer with the 'utf8' encoding (the WHATWG UTF-8 decoder): each maximal
// invalid subsequence becomes one U+FFFD, and a byte order mark is kept.
func DecodeUTF8(b []byte) []uint16 {
	out := make([]uint16, 0, len(b))
	emit := func(cp rune) {
		if cp >= 0x10000 {
			r1, r2 := utf16.EncodeRune(cp)
			out = append(out, uint16(r1), uint16(r2))
		} else {
			out = append(out, uint16(cp))
		}
	}
	needed, seen := 0, 0
	var cp rune
	lower, upper := byte(0x80), byte(0xBF)
	for i := 0; i < len(b); i++ {
		c := b[i]
		if needed == 0 {
			switch {
			case c <= 0x7F:
				out = append(out, uint16(c))
			case c >= 0xC2 && c <= 0xDF:
				needed, cp = 1, rune(c&0x1F)
			case c >= 0xE0 && c <= 0xEF:
				if c == 0xE0 {
					lower = 0xA0
				} else if c == 0xED {
					upper = 0x9F
				}
				needed, cp = 2, rune(c&0x0F)
			case c >= 0xF0 && c <= 0xF4:
				if c == 0xF0 {
					lower = 0x90
				} else if c == 0xF4 {
					upper = 0x8F
				}
				needed, cp = 3, rune(c&0x07)
			default:
				out = append(out, 0xFFFD)
			}
			continue
		}
		if c < lower || c > upper {
			needed, seen, cp = 0, 0, 0
			lower, upper = 0x80, 0xBF
			out = append(out, 0xFFFD)
			i--
			continue
		}
		lower, upper = 0x80, 0xBF
		cp = cp<<6 | rune(c&0x3F)
		seen++
		if seen == needed {
			emit(cp)
			needed, seen, cp = 0, 0, 0
		}
	}
	if needed != 0 {
		out = append(out, 0xFFFD)
	}
	return out
}

// EncodeUTF8 encodes code units as UTF-8 the way Node.js does when hashing
// or writing a string: unpaired surrogates become U+FFFD.
func EncodeUTF8(units []uint16) []byte {
	out := make([]byte, 0, len(units))
	var buf [4]byte
	for i := 0; i < len(units); i++ {
		r := rune(units[i])
		if isHighSurrogate(r) && i+1 < len(units) && isLowSurrogate(rune(units[i+1])) {
			r = utf16.DecodeRune(r, rune(units[i+1]))
			i++
		} else if isHighSurrogate(r) || isLowSurrogate(r) {
			r = utf8.RuneError
		}
		n := utf8.EncodeRune(buf[:], r)
		out = append(out, buf[:n]...)
	}
	return out
}

// UnitsToString converts UTF-16 code units to a Go string.  Unpaired
// surrogates become U+FFFD.
func UnitsToString(units []uint16) string {
	return string(EncodeUTF8(units))
}

// IndexOfUnits returns the index of the first occurrence of needle in
// haystack, as String.prototype.indexOf does, or -1.
func IndexOfUnits(haystack, needle []uint16) int {
	n := len(needle)
	for i := 0; i+n <= len(haystack); i++ {
		match := true
		for j := 0; j < n; j++ {
			if haystack[i+j] != needle[j] {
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
