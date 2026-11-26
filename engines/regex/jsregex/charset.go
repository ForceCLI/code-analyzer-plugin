package jsregex

import (
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type runeRange struct {
	lo, hi rune
}

// charSet is a set of characters held as sorted, non-overlapping,
// non-adjacent ranges.
type charSet []runeRange

func singleChar(r rune) charSet {
	return charSet{{r, r}}
}

func rangeChars(lo, hi rune) charSet {
	return charSet{{lo, hi}}
}

func normalize(ranges []runeRange) charSet {
	if len(ranges) == 0 {
		return nil
	}
	sorted := append([]runeRange(nil), ranges...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].lo < sorted[j].lo })
	out := charSet{sorted[0]}
	for _, r := range sorted[1:] {
		last := &out[len(out)-1]
		if r.lo <= last.hi+1 {
			if r.hi > last.hi {
				last.hi = r.hi
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

func (s charSet) union(other charSet) charSet {
	if len(other) == 0 {
		return s
	}
	if len(s) == 0 {
		return other
	}
	combined := make([]runeRange, 0, len(s)+len(other))
	combined = append(combined, s...)
	combined = append(combined, other...)
	return normalize(combined)
}

func (s charSet) addRune(r rune) charSet {
	return s.union(singleChar(r))
}

// complement returns the characters from 0 to max that are not in s.
func (s charSet) complement(max rune) charSet {
	var out charSet
	next := rune(0)
	for _, r := range s {
		if r.lo > max {
			break
		}
		if r.lo > next {
			out = append(out, runeRange{next, r.lo - 1})
		}
		next = r.hi + 1
	}
	if next <= max {
		out = append(out, runeRange{next, max})
	}
	return out
}

func (s charSet) intersect(other charSet) charSet {
	var out charSet
	i, j := 0, 0
	for i < len(s) && j < len(other) {
		lo := max(s[i].lo, other[j].lo)
		hi := min(s[i].hi, other[j].hi)
		if lo <= hi {
			out = append(out, runeRange{lo, hi})
		}
		if s[i].hi < other[j].hi {
			i++
		} else {
			j++
		}
	}
	return out
}

func (s charSet) subtract(other charSet, max rune) charSet {
	return s.intersect(other.complement(max))
}

func (s charSet) contains(r rune) bool {
	i := sort.Search(len(s), func(i int) bool { return s[i].hi >= r })
	return i < len(s) && s[i].lo <= r
}

func (s charSet) limit(max rune) charSet {
	var out charSet
	for _, r := range s {
		if r.lo > max {
			break
		}
		if r.hi > max {
			r.hi = max
		}
		out = append(out, r)
	}
	return out
}

func fromTable(table *unicode.RangeTable) charSet {
	var ranges []runeRange
	for _, r := range table.R16 {
		ranges = appendStrided(ranges, rune(r.Lo), rune(r.Hi), rune(r.Stride))
	}
	for _, r := range table.R32 {
		ranges = appendStrided(ranges, rune(r.Lo), rune(r.Hi), rune(r.Stride))
	}
	return normalize(ranges)
}

func appendStrided(ranges []runeRange, lo, hi, stride rune) []runeRange {
	if stride == 1 {
		return append(ranges, runeRange{lo, hi})
	}
	for r := lo; r <= hi; r += stride {
		ranges = append(ranges, runeRange{r, r})
	}
	return ranges
}

// writeRune writes one character so that regexp2 reads it as that
// character both inside and outside a character class.
func writeRune(b *strings.Builder, r rune) {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		b.WriteRune(r)
	case r < 0x10000:
		b.WriteString(`\u`)
		hex := strconv.FormatInt(int64(r), 16)
		b.WriteString(strings.Repeat("0", 4-len(hex)))
		b.WriteString(hex)
	default:
		b.WriteRune(r)
	}
}

// writeClass writes s as one regexp2 atom.
func writeClass(b *strings.Builder, s charSet) {
	if len(s) == 0 {
		b.WriteString(`(?:(?!))`)
		return
	}
	if len(s) == 1 && s[0].lo == s[0].hi {
		writeRune(b, s[0].lo)
		return
	}
	b.WriteByte('[')
	for _, r := range s {
		writeRune(b, r.lo)
		if r.hi != r.lo {
			if r.hi > r.lo+1 {
				b.WriteByte('-')
			}
			writeRune(b, r.hi)
		}
	}
	b.WriteByte(']')
}
