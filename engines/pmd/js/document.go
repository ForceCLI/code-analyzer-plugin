package js

import (
	"sort"
	"strings"
	"unicode/utf16"
)

// document mirrors PMD's TextDocument: the normalized text and the
// conversion of text regions to line and column coordinates
// (SourceCodePositioner). Offsets count UTF-16 code units.
type document struct {
	units       []uint16
	lineOffsets []int
}

// NormalizeText mirrors TextFileContent.normalizeCharSeq: a leading byte
// order mark is removed and \r\n and \r become \n.
func NormalizeText(s string) string {
	s = strings.TrimPrefix(s, "\uFEFF")
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func newDocument(text string) *document {
	d := &document{units: utf16.Encode([]rune(text))}
	d.lineOffsets = []int{0}
	for i, u := range d.units {
		if u == '\n' {
			d.lineOffsets = append(d.lineOffsets, i+1)
		}
	}
	d.lineOffsets = append(d.lineOffsets, len(d.units))
	return d
}

func (d *document) length() int { return len(d.units) }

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

// lineAt returns the 1-based line of an offset.
func (d *document) lineAt(offset int) int {
	line, _ := d.lineColumnAtOffset(offset, true)
	return line
}

// locate sets the coordinates of a node from its region, as
// RootTextDocument.toLocation does. A region outside the text has no
// location: PMD throws IndexOutOfBoundsException for it.
func (d *document) locate(n *Node) {
	if n.Pos < 0 || n.End < n.Pos || n.End > d.length() {
		n.BadLocation = true
		return
	}
	n.BeginLine, n.BeginColumn = d.lineColumnAtOffset(n.Pos, true)
	if n.Pos == n.End {
		n.EndLine, n.EndColumn = n.BeginLine, n.BeginColumn
		return
	}
	n.EndLine, n.EndColumn = d.lineColumnAtOffset(n.End, false)
}

// slice returns the text of a region.
func (d *document) slice(start, end int) string {
	if start < 0 || end > len(d.units) || start > end {
		return ""
	}
	return string(utf16.Decode(d.units[start:end]))
}
