package html

import (
	"slices"
	"sort"
)

// lineNumbers ports PMD's LineNumbers (pmd-html, net.sourceforge.pmd.lang
// .html.ast.LineNumbers.determineLocation), which gives each node a region
// by searching the source for the markup of each node in document order
// and adding the lengths of texts and comments. Offsets count UTF-16 code
// units, as in Java.
//
// Without Options.Quirks the port gives each node the region of its
// source, which LineNumbers does not always do (PORT_NOTES.md, "Upstream
// bugs not reproduced"): an element starts at its "<" and its start tag
// ends at the start tag's ">"; an element closed by its own end tag ends
// with that end tag, in any form (</p >); an element closed by the end tag
// of an enclosing element ends where its last child ends, as in PMD; text
// nodes, comments, CDATA sections, document types and declarations cover
// their source.
type lineNumbers struct {
	text   []uint16
	quirks bool
}

// indexOf is PMD's Chars.indexOf, which, unlike String.indexOf, finds
// nothing when from is negative.
func (l *lineNumbers) indexOf(s string, from int) int {
	needle := utf16Of(s)
	limit := len(l.text) - len(needle)
	if from < 0 || limit < from {
		return -1
	}
	for i := from; i <= limit; i++ {
		if l.text[i] == needle[0] && slices.Equal(l.text[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func (l *lineNumbers) startsWith(s string, from int) bool {
	needle := utf16Of(s)
	if from < 0 || from+len(needle) > len(l.text) {
		return false
	}
	return slices.Equal(l.text[from:from+len(needle)], needle)
}

func u16len(s string) int { return len(utf16Of(s)) }

// determine sets the region of n, whose markup the search starts at index,
// and returns the offset after it.
func (l *lineNumbers) determine(n *Node, index int) int {
	if l.quirks {
		return l.determineQuirks(n, index)
	}
	next := index
	switch n.Type {
	case DocumentNode:
		next = 0
	default:
		next = n.srcStart
	}
	n.startOffset = next
	if n.Type == ElementNode || n.Type == DocumentNode {
		if n.Type == ElementNode {
			next = n.srcEnd
		}
		for _, c := range n.Children {
			next = l.determine(c, next)
		}
	} else {
		next = n.srcEnd
	}
	switch {
	case n.Type == DocumentNode:
		next = len(l.text)
	case n.Type == ElementNode && n.closeEnd >= 0:
		next = n.closeEnd
	}
	n.endOffset = next
	return next
}

// determineQuirks is determineLocation as PMD 7.29.0 computes it.
func (l *lineNumbers) determineQuirks(n *Node, index int) int {
	next := index
	nodeLength, textLength := 0, 0
	switch n.Type {
	case CommentNode:
		// indexOfComment: jsoup makes comments of markup such as <!x>
		// and </ x>, which have no "<!--".
		if i := l.indexOf("<!--", next); i >= 0 {
			next = i
		}
	case ElementNode:
		next = l.indexOf("<"+n.Name, next)
		nodeLength = l.indexOf(">", next) - next + 1
	case CDataNode:
		next = l.indexOf("<![CDATA[", next)
	case XMLDeclarationNode:
		next = l.indexOf("<?", next)
	case TextNode:
		textLength = u16len(n.Text)
	}
	n.startOffset = next
	next += nodeLength
	for _, c := range n.Children {
		next = l.determineQuirks(c, next)
	}
	hasClose := n.Type == ElementNode && l.startsWith("</"+n.Name+">", next)
	switch {
	case n.Type == DocumentNode:
		next = len(l.text)
	case n.Type == ElementNode && hasClose:
		next += 2 + u16len(n.Name) + 1
	case n.Type == CommentNode:
		// endOfComment
		marker := ">"
		if l.startsWith("<!--", next) {
			marker = "-->"
		}
		if i := l.indexOf(marker, next); i >= 0 {
			next = i + u16len(marker)
		} else {
			next = len(l.text)
		}
	case n.Type == TextNode:
		next += textLength
	case n.Type == CDataNode:
		next += len("<![CDATA[") + u16len(n.Text) + len("]]>")
	case n.Type == XMLDeclarationNode:
		next = l.indexOf("?>", next) + 2
	case n.Type == DocumentTypeNode:
		next = l.indexOf(">", next) + 1
	}
	n.endOffset = next
	return next
}

// positioner mirrors PMD's SourceCodePositioner and
// RootTextDocument.toLocation.
type positioner struct {
	length int
	// lineOffsets holds the offset of each line start, followed by the
	// length of the text.
	lineOffsets []int
}

func newPositioner(text []uint16) *positioner {
	p := &positioner{length: len(text), lineOffsets: []int{0}}
	for i, u := range text {
		if u == '\n' {
			p.lineOffsets = append(p.lineOffsets, i+1)
		}
	}
	p.lineOffsets = append(p.lineOffsets, len(text))
	return p
}

func (p *positioner) searchLineOffset(offset int) int {
	hay := p.lineOffsets[:len(p.lineOffsets)-1]
	i := sort.SearchInts(hay, offset)
	if i < len(hay) && hay[i] == offset {
		return i + 1
	}
	return i
}

func (p *positioner) lastColumnOfLine(line int) int {
	if line == 0 {
		return 1 + p.lineOffsets[line]
	}
	return 1 + p.lineOffsets[line] - p.lineOffsets[line-1]
}

// lineColumnAtOffset mirrors SourceCodePositioner.lineColFromOffset.  An
// exclusive offset at the start of a line maps to the end of the previous
// line.
func (p *positioner) lineColumnAtOffset(offset int, inclusive bool) (int, int) {
	offset = min(max(offset, 0), p.length)
	line := p.searchLineOffset(offset)
	lineIdx := line - 1
	if lineIdx != 0 && offset == p.lineOffsets[lineIdx] && !inclusive {
		return lineIdx, p.lastColumnOfLine(lineIdx)
	}
	return line, 1 + offset - p.lineOffsets[lineIdx]
}

// region is the Region of the offsets start and end, as
// TextDocument.toLocation gives it for a TextRegion of both offsets.
func (p *positioner) region(start, end int) *Region {
	bl, bc, el, ec, ok := p.location(start, end)
	if !ok {
		return nil
	}
	return &Region{BeginLine: bl, BeginColumn: bc, EndLine: el, EndColumn: ec}
}

// location gives the coordinates of the region from start to end, as
// TextRegion.fromBothOffsets and RootTextDocument.toLocation do; ok is
// false for a region they reject.
func (p *positioner) location(start, end int) (beginLine, beginColumn, endLine, endColumn int, ok bool) {
	if start < 0 || end < start || end > p.length {
		return 0, 0, 0, 0, false
	}
	beginLine, beginColumn = p.lineColumnAtOffset(start, true)
	if start == end {
		return beginLine, beginColumn, beginLine, beginColumn, true
	}
	endLine, endColumn = p.lineColumnAtOffset(end, false)
	return beginLine, beginColumn, endLine, endColumn, true
}
