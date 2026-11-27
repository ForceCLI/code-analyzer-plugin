package linter

import (
	"unicode/utf8"
)

// textIndex converts the UTF-16 offsets of ranges, which JavaScript uses,
// to byte offsets in the UTF-8 text of a file. A byte that is not valid
// UTF-8 counts as one UTF-16 unit.
type textIndex struct {
	text string
	// byteAt has the byte offset of every UTF-16 offset, and one more for
	// the end of the text. It is nil when the text is ASCII, where the
	// offsets are equal. The second unit of a surrogate pair maps to the
	// start of its character.
	byteAt []int32
	length int
}

func newTextIndex(text string) *textIndex {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return &textIndex{text: text, length: len(text)}
	}
	byteAt := make([]int32, 0, len(text)+1)
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		byteAt = append(byteAt, int32(i))
		if r >= 0x10000 {
			byteAt = append(byteAt, int32(i))
		}
		i += size
	}
	length := len(byteAt)
	byteAt = append(byteAt, int32(len(text)))
	return &textIndex{text: text, byteAt: byteAt, length: length}
}

// byteOffset returns the byte offset of a UTF-16 offset, clamped to the
// text.
func (t *textIndex) byteOffset(unit int) int {
	if unit <= 0 {
		return 0
	}
	if unit >= t.length {
		return len(t.text)
	}
	if t.byteAt == nil {
		return unit
	}
	return int(t.byteAt[unit])
}

// unitOffset returns the UTF-16 offset of a byte offset.
func (t *textIndex) unitOffset(b int) int {
	if t.byteAt == nil {
		return min(max(b, 0), len(t.text))
	}
	lo, hi := 0, t.length
	for lo < hi {
		mid := (lo + hi) / 2
		if int(t.byteAt[mid]) < b {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// slice returns text.slice(start, end) with JavaScript's clamping: negative
// and out of range offsets are clamped, and an end before the start gives
// the empty string.
func (t *textIndex) slice(start, end int) string {
	start = min(max(start, 0), t.length)
	end = min(max(end, 0), t.length)
	if end <= start {
		return ""
	}
	return t.text[t.byteOffset(start):t.byteOffset(end)]
}
