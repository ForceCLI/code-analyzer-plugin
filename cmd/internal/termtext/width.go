package termtext

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type cpRange struct {
	lo, hi rune
}

func inTable(table []cpRange, r rune) bool {
	i := sort.Search(len(table), func(i int) bool { return table[i].hi >= r })
	return i < len(table) && table[i].lo <= r
}

// eastAsianWidth is get-east-asian-width's eastAsianWidth with ambiguous
// characters treated as narrow.
func eastAsianWidth(r rune) int {
	if inTable(eastAsianWideTable, r) {
		return 2
	}
	return 1
}

// graphemes splits s into extended grapheme clusters the way Intl.Segmenter
// does. uniseg implements Unicode 15.0, which lacks rule GB9c (Indic conjunct
// clusters, added in Unicode 15.1), so clusters joined by that rule are merged
// here.
func graphemes(s string) []string {
	var clusters []string
	state := -1
	rest := s
	start := 0
	end := 0
	for len(rest) > 0 {
		var cluster string
		cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if end > start && continuesConjunct(s[start:end], cluster) {
			end += len(cluster)
			continue
		}
		if end > start {
			clusters = append(clusters, s[start:end])
		}
		start = end
		end += len(cluster)
	}
	if end > start {
		clusters = append(clusters, s[start:end])
	}
	return clusters
}

// continuesConjunct applies GB9c: no break in
// Consonant [Extend Linker]* Linker [Extend Linker]* × Consonant.
func continuesConjunct(prev, next string) bool {
	first, _ := utf8.DecodeRuneInString(next)
	if !inTable(incbConsonantTable, first) {
		return false
	}
	sawLinker := false
	for len(prev) > 0 {
		r, size := utf8.DecodeLastRuneInString(prev)
		prev = prev[:len(prev)-size]
		if inTable(incbExtendTable, r) {
			if inTable(incbLinkerTable, r) {
				sawLinker = true
			}
			continue
		}
		return sawLinker && inTable(incbConsonantTable, r)
	}
	return false
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7E {
			return false
		}
	}
	return true
}

// StringWidth returns the number of terminal columns s occupies, as
// string-width 8.2.1 computes it with default options: ANSI escape codes are
// stripped, ambiguous-width characters are narrow, emoji are 2 columns, and
// control, format, combining and default-ignorable characters are 0.
func StringWidth(s string) int {
	if s == "" {
		return 0
	}
	if strings.ContainsRune(s, '\x1b') || strings.ContainsRune(s, '\u009b') {
		s = StripANSI(s)
	}
	if s == "" {
		return 0
	}
	if isPrintableASCII(s) {
		return len(s)
	}
	width := 0
	for _, segment := range graphemes(s) {
		if isZeroWidthCluster(segment) {
			continue
		}
		if _, ok := rgiEmoji[segment]; ok || isDoubleWidthNonRGIEmojiSequence(segment) {
			width += 2
			continue
		}
		visible := strings.TrimLeftFunc(segment, isNonPrinting)
		if w, ok := hangulClusterWidth(visible); ok {
			width += w
			continue
		}
		first, _ := utf8.DecodeRuneInString(visible)
		width += eastAsianWidth(first)
		width += trailingHalfwidthWidth(visible)
	}
	return width
}

func isNonPrinting(r rune) bool {
	return inTable(nonPrintingTable, r)
}

func isZeroWidthCluster(segment string) bool {
	if segment == "" {
		return false
	}
	for _, r := range segment {
		if !isNonPrinting(r) {
			return false
		}
	}
	return true
}

// isDoubleWidthNonRGIEmojiSequence matches keycaps without U+FE0F and ZWJ
// sequences that contain at least two Extended_Pictographic characters.
func isDoubleWidthNonRGIEmojiSequence(segment string) bool {
	if utf16Len(segment) > 50 {
		return false
	}
	runes := []rune(segment)
	if len(runes) == 2 && runes[1] == 0x20E3 && (runes[0] == '#' || runes[0] == '*' || (runes[0] >= '0' && runes[0] <= '9')) {
		return true
	}
	if !strings.ContainsRune(segment, 0x200D) {
		return false
	}
	pictographics := 0
	for _, r := range runes {
		if inTable(extendedPictographicTable, r) {
			pictographics++
		}
	}
	return pictographics >= 2
}

func isHangulLeadingJamo(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) || (r >= 0xA960 && r <= 0xA97C)
}

func isHangulVowelJamo(r rune) bool {
	return (r >= 0x1160 && r <= 0x11A7) || (r >= 0xD7B0 && r <= 0xD7C6)
}

func isHangulTrailingJamo(r rune) bool {
	return (r >= 0x11A8 && r <= 0x11FF) || (r >= 0xD7CB && r <= 0xD7FB)
}

func isHangulJamo(r rune) bool {
	return isHangulLeadingJamo(r) || isHangulVowelJamo(r) || isHangulTrailingJamo(r)
}

// hangulClusterWidth counts each leading+vowel(+trailing) jamo group as 2
// columns. It returns false when the cluster does not start with a jamo.
func hangulClusterWidth(visible string) (int, bool) {
	var codePoints []rune
	for _, r := range visible {
		if isNonPrinting(r) {
			continue
		}
		codePoints = append(codePoints, r)
	}
	if len(codePoints) == 0 {
		return 0, false
	}
	at := func(i int) rune {
		if i < len(codePoints) {
			return codePoints[i]
		}
		return -1
	}
	width := 0
	for index := 0; index < len(codePoints); index++ {
		r := codePoints[index]
		if !isHangulJamo(r) {
			if width == 0 {
				return 0, false
			}
			for _, remaining := range codePoints[index:] {
				width += eastAsianWidth(remaining)
			}
			return width, true
		}
		if isHangulLeadingJamo(r) && isHangulVowelJamo(at(index+1)) {
			width += 2
			if isHangulTrailingJamo(at(index + 2)) {
				index += 2
			} else {
				index++
			}
			continue
		}
		width += eastAsianWidth(r)
	}
	return width, true
}

// trailingHalfwidthWidth adds the width of Halfwidth and Fullwidth Forms
// (U+FF00-U+FFEF) after the first character of a cluster, such as the
// halfwidth dakuten.
func trailingHalfwidthWidth(visible string) int {
	extra := 0
	first := true
	for _, r := range visible {
		if first {
			first = false
			continue
		}
		if r >= 0xFF00 && r <= 0xFFEF {
			extra += eastAsianWidth(r)
		}
	}
	return extra
}

var emojiRegex = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(emojiRegexPattern)
})

// containsEmoji reports whether emoji-regex 10.6.0 finds a match anywhere in s.
// The JavaScript pattern works on UTF-16 code units, so s is converted to one
// rune per code unit (unit+0x100000) before matching.
func containsEmoji(s string) bool {
	if len(s) == 1 {
		return false
	}
	units := make([]rune, 0, len(s))
	for _, r := range s {
		if r1, r2 := utf16.EncodeRune(r); r1 != utf8.RuneError {
			units = append(units, 0x100000+r1, 0x100000+r2)
		} else {
			units = append(units, 0x100000+r)
		}
	}
	return emojiRegex().MatchString(string(units))
}

// stringWidth7 is string-width 7.2.0, the version wrap-ansi 9.0.2 depends on.
// It measures each grapheme cluster by its first code point only.
func stringWidth7(s string) int {
	if s == "" {
		return 0
	}
	s = StripANSI(s)
	if s == "" {
		return 0
	}
	width := 0
	for _, segment := range graphemes(s) {
		width += clusterWidth7(segment)
	}
	return width
}

// runeWidth7 is stringWidth7 for a string holding the single code point r.
func runeWidth7(r rune) int {
	if r < 0x7F {
		if r <= 0x1F {
			return 0
		}
		return 1
	}
	return clusterWidth7(string(r))
}

func clusterWidth7(segment string) int {
	codePoint, size := utf8.DecodeRuneInString(segment)
	switch {
	case codePoint <= 0x1F || (codePoint >= 0x7F && codePoint <= 0x9F):
		return 0
	case (codePoint >= 0x200B && codePoint <= 0x200F) || codePoint == 0xFEFF:
		return 0
	case (codePoint >= 0x300 && codePoint <= 0x36F) ||
		(codePoint >= 0x1AB0 && codePoint <= 0x1AFF) ||
		(codePoint >= 0x1DC0 && codePoint <= 0x1DFF) ||
		(codePoint >= 0x20D0 && codePoint <= 0x20FF) ||
		(codePoint >= 0xFE20 && codePoint <= 0xFE2F):
		return 0
	case codePoint >= 0xFE00 && codePoint <= 0xFE0F:
		return 0
	case size == len(segment) && inTable(defaultIgnorableTable, codePoint):
		return 0
	case containsEmoji(segment):
		return 2
	}
	return eastAsianWidth(codePoint)
}
