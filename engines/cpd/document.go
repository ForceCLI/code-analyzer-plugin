package cpd

import (
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// document is a file as PMD's TextDocument holds it: the decoded text
// without a leading byte order mark, with \r\n and \r replaced by \n
// (TextFileContent.normalizeCharSeq).  Offsets into the text are given in
// UTF-16 code units, as Java counts them, unless a method says otherwise.
type document struct {
	path string
	text string
	// ascii is true when every character of the text is ASCII, so that
	// byte, rune and UTF-16 offsets are equal.
	ascii bool
	// length is the length of the text in UTF-16 code units.
	length int
	// lineOffsets holds the UTF-16 offset of the start of each line,
	// followed by the length of the text (SourceCodePositioner).
	lineOffsets []int
	// runeToUTF16 maps a rune index to its UTF-16 offset; it has one more
	// entry than the text has runes.  It is nil for ASCII text.
	runeToUTF16 []int
	// byteToUTF16 maps a byte offset to the UTF-16 offset of the rune it
	// belongs to.  It is nil for ASCII text.
	byteToUTF16 []int32
	// byteToRune maps a byte offset at a rune boundary to its rune index.
	// It is made when quirks first needs it.
	byteToRune []int32
	// utf16ToByte maps a UTF-16 offset to the byte offset of the rune it
	// belongs to.  It is nil for ASCII text.
	utf16ToByte []int32
}

func newDocument(path, text string) *document {
	d := &document{path: path, text: normalizeText(text), ascii: true}
	for i := 0; i < len(d.text); i++ {
		if d.text[i] >= utf8.RuneSelf {
			d.ascii = false
			break
		}
	}
	d.lineOffsets = []int{0}
	if d.ascii {
		for i := 0; i < len(d.text); i++ {
			if d.text[i] == '\n' {
				d.lineOffsets = append(d.lineOffsets, i+1)
			}
		}
		d.length = len(d.text)
	} else {
		d.byteToUTF16 = make([]int32, len(d.text)+1)
		d.utf16ToByte = make([]int32, 0, len(d.text)+1)
		d.runeToUTF16 = make([]int, 0, len(d.text)+1)
		off := 0
		for i, r := range d.text {
			for j := i; j < i+utf8.RuneLen(r) && j < len(d.text); j++ {
				d.byteToUTF16[j] = int32(off)
			}
			for k := 0; k < utf16.RuneLen(r); k++ {
				d.utf16ToByte = append(d.utf16ToByte, int32(i))
			}
			d.runeToUTF16 = append(d.runeToUTF16, off)
			if r == '\n' {
				d.lineOffsets = append(d.lineOffsets, off+1)
			}
			off += utf16.RuneLen(r)
		}
		d.byteToUTF16[len(d.text)] = int32(off)
		d.utf16ToByte = append(d.utf16ToByte, int32(len(d.text)))
		d.runeToUTF16 = append(d.runeToUTF16, off)
		d.length = off
	}
	d.lineOffsets = append(d.lineOffsets, d.length)
	return d
}

// normalizeText removes a leading byte order mark and normalizes line
// endings to \n, as TextFileContent does.
func normalizeText(s string) string {
	s = strings.TrimPrefix(s, "\uFEFF")
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// utf16FromByte converts a byte offset at a rune boundary to a UTF-16
// offset.
func (d *document) utf16FromByte(off int) int {
	if d.ascii {
		return off
	}
	return int(d.byteToUTF16[off])
}

// byteFromUTF16 converts a UTF-16 offset at a rune boundary to a byte
// offset.
func (d *document) byteFromUTF16(off int) int {
	if d.ascii {
		return off
	}
	return int(d.utf16ToByte[off])
}

// utf16FromRune converts a rune index to a UTF-16 offset.
func (d *document) utf16FromRune(idx int) int {
	if d.ascii {
		return idx
	}
	return d.runeToUTF16[idx]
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

// lineColumn is SourceCodePositioner.lineColFromOffset.  An exclusive
// offset at the start of a line maps to the end of the previous line.
func (d *document) lineColumn(offset int, inclusive bool) (int, int) {
	offset = min(max(offset, 0), d.length)
	line := d.searchLineOffset(offset)
	lineIdx := line - 1
	if lineIdx != 0 && offset == d.lineOffsets[lineIdx] && !inclusive {
		return lineIdx, d.lastColumnOfLine(lineIdx)
	}
	return line, 1 + offset - d.lineOffsets[lineIdx]
}

// runeIndexFromByte converts a byte offset at a rune boundary to a rune
// index.
func (d *document) runeIndexFromByte(off int) int {
	if d.ascii {
		return off
	}
	if d.byteToRune == nil {
		d.byteToRune = make([]int32, len(d.text)+1)
		n := int32(0)
		for i := range d.text {
			d.byteToRune[i] = n
			n++
		}
		d.byteToRune[len(d.text)] = n
	}
	return int(d.byteToRune[off])
}

// antlrLocation is the location of a token of an ANTLR lexer, from its
// UTF-16 range.  ANTLR's Java runtime counts code points, and PMD uses
// these counts as UTF-16 offsets; with quirks the location is computed
// from the code point offsets as PMD computes it.
func (d *document) antlrLocation(start, end int) (beginLine, beginColumn, endLine, endColumn int) {
	if quirks && !d.ascii {
		start = d.runeIndexFromByte(d.byteFromUTF16(start))
		end = d.runeIndexFromByte(d.byteFromUTF16(end))
	}
	return d.location(start, end)
}

// location is RootTextDocument.toLocation for the region from start to
// end (UTF-16 offsets, end exclusive).
func (d *document) location(start, end int) (beginLine, beginColumn, endLine, endColumn int) {
	beginLine, beginColumn = d.lineColumn(start, true)
	if start == end {
		return beginLine, beginColumn, beginLine, beginColumn
	}
	endLine, endColumn = d.lineColumn(end, false)
	return beginLine, beginColumn, endLine, endColumn
}
