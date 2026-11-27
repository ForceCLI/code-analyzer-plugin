package apex

import (
	"sort"
	"strings"
	"unicode/utf16"
)

// document mirrors PMD's TextDocument for the parts the Apex tree needs:
// the normalized text and the conversions between offsets and line/column
// positions (SourceCodePositioner). Offsets count UTF-16 code units, as Java
// strings do.
type document struct {
	text string
	// length is the length of the text in UTF-16 code units.
	length int
	// lineOffsets holds the offset of each line start, followed by the
	// length of the text, as in SourceCodePositioner.
	lineOffsets []int
	// units is the text as UTF-16 code units.
	units []uint16
}

// normalizeText mirrors TextFileContent.normalizeCharSeq: a leading byte
// order mark is removed and \r\n and \r become \n.
func normalizeText(s string) string {
	s = strings.TrimPrefix(s, "\uFEFF")
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func newDocument(text string) *document {
	d := &document{text: text, units: utf16.Encode([]rune(text))}
	d.length = len(d.units)
	d.lineOffsets = []int{0}
	for i, u := range d.units {
		if u == '\n' {
			d.lineOffsets = append(d.lineOffsets, i+1)
		}
	}
	d.lineOffsets = append(d.lineOffsets, d.length)
	return d
}

func (d *document) lastLine() int { return len(d.lineOffsets) - 1 }

func (d *document) isValidLine(line int) bool { return line >= 1 && line <= d.lastLine() }

// offsetAtLineColumn mirrors SourceCodePositioner.offsetFromLineColumn. It
// returns -1 for a position outside the text.
func (d *document) offsetAtLineColumn(line, column int) int {
	if !d.isValidLine(line) {
		if line == len(d.lineOffsets) && column == 1 {
			return d.length
		}
		return -1
	}
	bound := d.lineOffsets[line]
	off := d.lineOffsets[line-1] + column - 1
	if off > bound {
		return -1
	}
	return off
}

func (d *document) searchLineOffset(offset int) int {
	// Arrays.binarySearch over lineOffsets[0 : len-1].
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

// lineColumnAtOffset mirrors SourceCodePositioner.lineColFromOffset. An
// exclusive offset at the start of a line maps to the end of the previous
// line.
func (d *document) lineColumnAtOffset(offset int, inclusive bool) (int, int) {
	line := d.searchLineOffset(offset)
	lineIdx := line - 1
	if lineIdx != 0 && offset == d.lineOffsets[lineIdx] && !inclusive {
		return lineIdx, d.lastColumnOfLine(lineIdx)
	}
	return line, 1 + offset - d.lineOffsets[lineIdx]
}

// textRegion is a half-open range of offsets.
type textRegion struct {
	start, end int
}

func (r textRegion) isEmpty() bool { return r.start == r.end }

// compare mirrors TextRegion.compareTo: by start offset, then by length.
func (r textRegion) compare(o textRegion) int {
	switch {
	case r.start != o.start:
		return r.start - o.start
	default:
		return (r.end - r.start) - (o.end - o.start)
	}
}

// location mirrors RootTextDocument.toLocation.
func (d *document) location(r textRegion) (beginLine, beginColumn, endLine, endColumn int) {
	beginLine, beginColumn = d.lineColumnAtOffset(r.start, true)
	if r.isEmpty() {
		return beginLine, beginColumn, beginLine, beginColumn
	}
	endLine, endColumn = d.lineColumnAtOffset(r.end, false)
	return
}

// slice returns the text of a region.
func (d *document) slice(r textRegion) string {
	if r.start < 0 || r.end > d.length || r.start > r.end {
		return ""
	}
	return string(utf16.Decode(d.units[r.start:r.end]))
}

// charAt returns the UTF-16 code unit at an offset.
func (d *document) charAt(offset int) uint16 {
	if offset < 0 || offset >= d.length {
		return 0
	}
	return d.units[offset]
}
