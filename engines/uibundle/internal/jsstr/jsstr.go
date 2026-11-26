// Package jsstr provides the string operations of JavaScript that the
// uibundle engine depends on: decoding of UTF-8 file contents as Node.js
// does, lengths and indexes in UTF-16 code units, and the white space set
// of String.prototype.trim and the \s regular expression class.
package jsstr

import (
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// DecodeUTF8 converts bytes to a string as Buffer.toString("utf8") does:
// each maximal invalid subsequence becomes one U+FFFD, following the
// WHATWG Encoding Standard.
func DecodeUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var out strings.Builder
	out.Grow(len(b) + 8)
	needed, seen := 0, 0
	var codePoint rune
	lower, upper := byte(0x80), byte(0xBF)
	for i := 0; i < len(b); i++ {
		c := b[i]
		if needed == 0 {
			switch {
			case c <= 0x7F:
				out.WriteByte(c)
			case c >= 0xC2 && c <= 0xDF:
				needed = 1
				codePoint = rune(c & 0x1F)
			case c >= 0xE0 && c <= 0xEF:
				if c == 0xE0 {
					lower = 0xA0
				}
				if c == 0xED {
					upper = 0x9F
				}
				needed = 2
				codePoint = rune(c & 0x0F)
			case c >= 0xF0 && c <= 0xF4:
				if c == 0xF0 {
					lower = 0x90
				}
				if c == 0xF4 {
					upper = 0x8F
				}
				needed = 3
				codePoint = rune(c & 0x07)
			default:
				out.WriteRune(utf8.RuneError)
			}
			continue
		}
		if c < lower || c > upper {
			codePoint, needed, seen = 0, 0, 0
			lower, upper = 0x80, 0xBF
			out.WriteRune(utf8.RuneError)
			i--
			continue
		}
		lower, upper = 0x80, 0xBF
		codePoint = codePoint<<6 | rune(c&0x3F)
		seen++
		if seen == needed {
			out.WriteRune(codePoint)
			codePoint, needed, seen = 0, 0, 0
		}
	}
	if needed != 0 {
		out.WriteRune(utf8.RuneError)
	}
	return out.String()
}

// ReadFile reads a file as fs.readFile(path, "utf8") does.
func ReadFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return DecodeUTF8(b), nil
}

// Len returns the length of s in UTF-16 code units, the value of
// String.prototype.length.
func Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// IsASCII reports whether s contains only ASCII characters, in which case
// UTF-16 indexes equal byte indexes.
func IsASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// ToUTF16 encodes s as UTF-16 code units.
func ToUTF16(s string) []uint16 {
	return utf16.Encode([]rune(s))
}

// FromUTF16 decodes UTF-16 code units.  A lone surrogate becomes U+FFFD,
// where a JavaScript string would keep it.
func FromUTF16(u []uint16) string {
	ascii := true
	for _, c := range u {
		if c >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		b := make([]byte, len(u))
		for i, c := range u {
			b[i] = byte(c)
		}
		return string(b)
	}
	return string(utf16.Decode(u))
}

// Slice returns s.slice(start, end) with indexes in UTF-16 code units.
// A negative index counts from the end of the string, and indexes are
// clamped to the string, as in JavaScript.
func Slice(s string, start, end int64) string {
	if IsASCII(s) {
		a, b := clamp(start, end, int64(len(s)))
		return s[a:b]
	}
	u := ToUTF16(s)
	a, b := clamp(start, end, int64(len(u)))
	return FromUTF16(u[a:b])
}

// SliceFrom returns s.slice(start).
func SliceFrom(s string, start int64) string {
	return Slice(s, start, int64(len(s))*2+2)
}

func clamp(start, end, length int64) (int64, int64) {
	if start < 0 {
		start = max(length+start, 0)
	}
	if end < 0 {
		end = max(length+end, 0)
	}
	start = min(start, length)
	end = min(end, length)
	if start > end {
		start = end
	}
	return start, end
}

// CharAt returns s.charAt(index): the UTF-16 code unit at index as a
// string, or "" when index is out of range.
func CharAt(s string, index int64) string {
	if index < 0 {
		return ""
	}
	if IsASCII(s) {
		if index >= int64(len(s)) {
			return ""
		}
		return s[index : index+1]
	}
	u := ToUTF16(s)
	if index >= int64(len(u)) {
		return ""
	}
	return FromUTF16(u[index : index+1])
}

// IsWhiteSpace reports whether r matches the \s class of JavaScript
// regular expressions, which is also the set String.prototype.trim
// removes.
func IsWhiteSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// Trim returns s without leading and trailing white space, as
// String.prototype.trim does.
func Trim(s string) string {
	return strings.TrimFunc(s, IsWhiteSpace)
}

// TrimLeft returns s without leading white space, as
// s.replace(/^[\s]+/, "") does.
func TrimLeft(s string) string {
	return strings.TrimLeftFunc(s, IsWhiteSpace)
}
