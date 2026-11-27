package regexpp

import (
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	largeIDStartOnce, largeIDContinueOnce sync.Once
	largeIDStartRanges                    []int
	largeIDContinueRanges                 []int
)

func restoreRanges(data string) []int {
	fields := strings.Fields(data)
	ranges := make([]int, len(fields))
	last := 0
	for i, f := range fields {
		n, _ := strconv.ParseInt(f, 36, 64)
		last += int(n)
		ranges[i] = last
	}
	return ranges
}

func isInRange(cp int, ranges []int) bool {
	l, r := 0, len(ranges)/2
	for l < r {
		i := (l + r) / 2
		min, max := ranges[2*i], ranges[2*i+1]
		switch {
		case cp < min:
			r = i
		case cp > max:
			l = i + 1
		default:
			return true
		}
	}
	return false
}

func isLargeIDStart(cp int) bool {
	largeIDStartOnce.Do(func() { largeIDStartRanges = restoreRanges(largeIDStartData) })
	return isInRange(cp, largeIDStartRanges)
}

func isLargeIDContinue(cp int) bool {
	largeIDContinueOnce.Do(func() { largeIDContinueRanges = restoreRanges(largeIDContinueData) })
	return isInRange(cp, largeIDContinueRanges)
}

func isIDStart(cp int) bool {
	switch {
	case cp < 0x41:
		return false
	case cp < 0x5b:
		return true
	case cp < 0x61:
		return false
	case cp < 0x7b:
		return true
	}
	return isLargeIDStart(cp)
}

func isIDContinue(cp int) bool {
	switch {
	case cp < 0x30:
		return false
	case cp < 0x3a:
		return true
	case cp < 0x41:
		return false
	case cp < 0x5b:
		return true
	case cp == 0x5f:
		return true
	case cp < 0x61:
		return false
	case cp < 0x7b:
		return true
	}
	return isLargeIDStart(cp) || isLargeIDContinue(cp)
}

// dataSet holds the names of each ECMAScript version, 2018 to 2026.
type dataSet struct {
	once sync.Once
	raw  *[9]string
	sets [9]map[string]bool
}

func (d *dataSet) has(version int, value string) bool {
	d.once.Do(func() {
		for i, raw := range d.raw {
			d.sets[i] = map[string]bool{}
			for _, w := range strings.Split(raw, " ") {
				d.sets[i][w] = true
			}
		}
	})
	return d.sets[version-2018][value]
}

var (
	gcValueSets              = &dataSet{raw: &gcValueData}
	scValueSets              = &dataSet{raw: &scValueData}
	binPropertySets          = &dataSet{raw: &binPropertyData}
	binPropertyOfStringsSets = &dataSet{raw: &binPropertyOfStringsData}
)

func isValidUnicodeProperty(version int, name, value string) bool {
	switch name {
	case "General_Category", "gc":
		return version >= 2018 && gcValueSets.has(2018, value)
	case "Script", "Script_Extensions", "sc", "scx":
		for v := 2018; v <= 2023; v++ {
			if version >= v && scValueSets.has(v, value) {
				return true
			}
		}
	}
	return false
}

func isValidLoneUnicodeProperty(version int, value string) bool {
	return (version >= 2018 && binPropertySets.has(2018, value)) ||
		(version >= 2019 && binPropertySets.has(2019, value)) ||
		(version >= 2021 && binPropertySets.has(2021, value))
}

func isValidLoneUnicodePropertyOfString(version int, value string) bool {
	return version >= 2024 && binPropertyOfStringsSets.has(2024, value)
}

// ToUTF16 converts a string to UTF-16 code units. A WTF-8 encoded
// surrogate becomes that code unit; other bytes that are not valid UTF-8
// become U+FFFD.
func ToUTF16(s string) []uint16 {
	units := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		if s[i] == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2] >= 0x80 && s[i+2] <= 0xBF {
			units = append(units, uint16(0xD000|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F)))
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r >= 0x10000 {
			r -= 0x10000
			units = append(units, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		} else {
			units = append(units, uint16(r))
		}
	}
	return units
}

// FromUTF16 converts UTF-16 code units to a string, writing lone
// surrogates in WTF-8.
func FromUTF16(units []uint16) string {
	var b strings.Builder
	for i := 0; i < len(units); i++ {
		c := int(units[i])
		if isLeadSurrogate(c) && i+1 < len(units) && isTrailSurrogate(int(units[i+1])) {
			b.WriteRune(rune(combineSurrogatePair(c, int(units[i+1]))))
			i++
			continue
		}
		writeCodePoint(&b, c)
	}
	return b.String()
}

// FromCodePoint returns the string of a code point, as
// String.fromCodePoint does, writing a surrogate in WTF-8.
func FromCodePoint(cp int) string {
	var b strings.Builder
	writeCodePoint(&b, cp)
	return b.String()
}

func writeCodePoint(b *strings.Builder, cp int) {
	if cp >= 0xD800 && cp <= 0xDFFF {
		b.WriteByte(byte(0xE0 | cp>>12))
		b.WriteByte(byte(0x80 | (cp>>6)&0x3F))
		b.WriteByte(byte(0x80 | cp&0x3F))
		return
	}
	b.WriteRune(rune(cp))
}
