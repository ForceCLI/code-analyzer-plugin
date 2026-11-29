package vf

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// document is the part of PMD's TextDocument that the tree and the
// tokens need: the normalized text as UTF-16 code units (Java chars) and
// the conversion of offsets to lines and columns (SourceCodePositioner).
// A document whose Java unicode escapes were translated (CPD's) holds the
// translated text, and its fragments map offsets in it to offsets in the
// original text (FragmentedTextDocument), whose lines give the positions.
type document struct {
	units []uint16
	// lineOffsets holds the offset of each line start of the original
	// text, followed by the length of the original text.
	lineOffsets []int
	// fragments are the pieces of the translated text, nil when nothing
	// was translated.
	fragments []fragment
}

// fragment maps a piece of the translated text, from outStart to
// outStart+outLen, to the piece of the original text from inStart to
// inStart+inLen: either the same text, or a unicode escape and its char.
type fragment struct {
	inStart, inLen, outStart, outLen int
}

// NormalizeText is TextFileContent's normalization: a leading byte order
// mark is removed and \r\n and \r become \n.
func NormalizeText(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func newDocument(text string) *document {
	d := &document{units: encodeUnits(text)}
	d.lineOffsets = lineOffsetsOf(d.units)
	return d
}

func lineOffsetsOf(units []uint16) []int {
	offsets := []int{0}
	for i, u := range units {
		if u == '\n' {
			offsets = append(offsets, i+1)
		}
	}
	return append(offsets, len(units))
}

// MalformedSourceError is PMD's MalformedSourceException for a unicode
// escape that does not have four hexadecimal digits.
type MalformedSourceError struct {
	Line, Column int
	Message      string
}

func (e *MalformedSourceError) Error() string {
	return fmt.Sprintf("Source format error at line %d, column %d: %s", e.Line, e.Column, e.Message)
}

// FileMessage is the exception's message, which names the file.
func (e *MalformedSourceError) FileMessage(file string) string {
	return fmt.Sprintf("Source format error in file '%s' at line %d, column %d: %s", file, e.Line, e.Column, e.Message)
}

// ProcessingError is the message of PMD's processing error for the file.
func (e *MalformedSourceError) ProcessingError(file string) string {
	return "MalformedSourceException: " + e.FileMessage(file)
}

// translateEscapes is JavaEscapeTranslator: each backslash that follows
// an even number of backslashes and is followed by one or more u and four
// hexadecimal digits is replaced, with the u and the digits, by the char
// the digits give. JavaEscapeTranslator replaces the whole run of
// backslashes before the escape too (it records the escape from the
// first backslash of the run); with pmdQuirks the port does so.
func translateEscapes(text string, pmdQuirks bool) (*document, error) {
	in := encodeUnits(text)
	d := &document{lineOffsets: lineOffsetsOf(in)}
	var out []uint16
	copied := 0
	for i := 0; i < len(in); {
		if in[i] != '\\' {
			i++
			continue
		}
		start := i
		for i < len(in) && in[i] == '\\' {
			i++
		}
		if (i-start)%2 == 0 || i >= len(in) || in[i] != 'u' {
			continue
		}
		escape := i - 1
		if pmdQuirks {
			escape = start
		}
		for i < len(in) && in[i] == 'u' {
			i++
		}
		lastU := i - 1
		var value uint16
		for k := 0; k < 4; k++ {
			h := -1
			if i+k < len(in) {
				h = hexValue(in[i+k])
			}
			if h < 0 {
				line, col := d.lineColumn(escape, true)
				return nil, &MalformedSourceError{Line: line, Column: col,
					Message: "Invalid unicode escape \\" + decodeUnits(in[lastU:min(len(in), lastU+5)])}
			}
			value = value<<4 | uint16(h)
		}
		end := i + 4
		if escape > copied {
			d.fragments = append(d.fragments, fragment{inStart: copied, inLen: escape - copied, outStart: len(out), outLen: escape - copied})
			out = append(out, in[copied:escape]...)
		}
		d.fragments = append(d.fragments, fragment{inStart: escape, inLen: end - escape, outStart: len(out), outLen: 1})
		out = append(out, value)
		copied, i = end, end
	}
	if d.fragments == nil {
		d.units = in
		return d, nil
	}
	if copied < len(in) {
		d.fragments = append(d.fragments, fragment{inStart: copied, inLen: len(in) - copied, outStart: len(out), outLen: len(in) - copied})
		out = append(out, in[copied:]...)
	}
	d.units = out
	return d, nil
}

func hexValue(c uint16) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return -1
}

// inputOffset is FragmentedTextDocument.localOffsetTransform: the offset
// in the original text of an offset in the translated text. An inclusive
// offset (of a char) maps through the fragment that holds the char; an
// exclusive offset (after a char) maps through the fragment that holds the
// char before it, which for an escape gives the offset one past the
// backslash, as PMD computes it.
func (d *document) inputOffset(offset int, inclusive bool) int {
	if d.fragments == nil {
		return offset
	}
	var f fragment
	if inclusive {
		i := sort.Search(len(d.fragments), func(i int) bool {
			return d.fragments[i].outStart+d.fragments[i].outLen > offset
		})
		if i == len(d.fragments) {
			i--
		}
		f = d.fragments[i]
	} else {
		i := sort.Search(len(d.fragments), func(i int) bool {
			return d.fragments[i].outStart+d.fragments[i].outLen >= offset && d.fragments[i].outLen > 0
		})
		if i == len(d.fragments) {
			i--
		}
		f = d.fragments[i]
	}
	return f.inStart + offset - f.outStart
}

func encodeUnits(s string) []uint16 { return utf16.Encode([]rune(s)) }

// decodeUnits converts UTF-16 code units to a string. A lone surrogate,
// which a Java string can hold, is written as the three bytes UTF-8 would
// give its code point, so that strings of different chars stay
// different.
func decodeUnits(u []uint16) string {
	var b []byte
	for i := 0; i < len(u); i++ {
		c := rune(u[i])
		switch {
		case utf16.IsSurrogate(c) && c < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF:
			b = utf8.AppendRune(b, utf16.DecodeRune(c, rune(u[i+1])))
			i++
		case utf16.IsSurrogate(c):
			b = append(b, byte(0xE0|c>>12), byte(0x80|(c>>6)&0x3F), byte(0x80|c&0x3F))
		default:
			b = utf8.AppendRune(b, c)
		}
	}
	return string(b)
}

func (d *document) searchLineOffset(offset int) int {
	hay := d.lineOffsets[:len(d.lineOffsets)-1]
	i := sort.SearchInts(hay, offset)
	if i < len(hay) && hay[i] == offset {
		return i + 1
	}
	return i
}

func (d *document) lastColumnOfLine(line int) int {
	if line == 0 {
		return 1 + d.lineOffsets[line]
	}
	return 1 + d.lineOffsets[line] - d.lineOffsets[line-1]
}

// caretPosition is the line and column of an offset of the text, as PMD
// gives the location of an empty region there.
func (d *document) caretPosition(offset int) (int, int) {
	return d.lineColumn(d.inputOffset(offset, true), true)
}

// lineColumn is SourceCodePositioner.lineColFromOffset for an offset of
// the original text. An exclusive offset at the start of a line is the
// end of the line before.
func (d *document) lineColumn(offset int, inclusive bool) (int, int) {
	line := d.searchLineOffset(offset)
	lineIdx := line - 1
	if lineIdx != 0 && offset == d.lineOffsets[lineIdx] && !inclusive {
		return lineIdx, d.lastColumnOfLine(lineIdx)
	}
	return line, 1 + offset - d.lineOffsets[lineIdx]
}

// location is TextDocument.toLocation of the region from start to end of
// the text.
func (d *document) location(start, end int) (beginLine, beginColumn, endLine, endColumn int) {
	beginLine, beginColumn = d.lineColumn(d.inputOffset(start, true), true)
	if start == end {
		return beginLine, beginColumn, beginLine, beginColumn
	}
	endLine, endColumn = d.lineColumn(d.inputOffset(end, false), false)
	return
}

func (d *document) tokenLocation(t *Token) (beginLine, beginColumn, endLine, endColumn int) {
	return d.location(t.Start, t.End)
}

// slice is the text of the region from start to end.
func (d *document) slice(start, end int) string { return decodeUnits(d.units[start:end]) }
