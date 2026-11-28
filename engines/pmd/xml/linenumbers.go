package xml

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"
)

// lineNumbers ports PMD's DOMLineNumbers, which gives each node the
// offsets of its text by searching the source for the markup of each node
// in document order.  Offsets count UTF-16 code units, as in Java.
type lineNumbers struct {
	text []uint16
	doc  *Node
}

// determineLocations sets the offsets and coordinates of every node of
// the document parsed from text.
func determineLocations(doc *Node, text string) {
	l := &lineNumbers{text: utf16.Encode([]rune(text)), doc: doc}
	l.determineLocation(doc, 0)
	pos := newPositioner(l.text)
	var set func(n *Node)
	set = func(n *Node) {
		n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn = pos.location(n.startOffset, n.endOffset)
		for _, c := range n.Children {
			set(c)
		}
	}
	set(doc)
}

func u16(s string) []uint16 {
	return utf16.Encode([]rune(s))
}

// indexOf mirrors Chars.indexOf(String, int): -1 for a negative start.
func (l *lineNumbers) indexOf(s string, from int) int {
	needle := u16(s)
	limit := len(l.text) - len(needle)
	if from < 0 || limit < from {
		return -1
	}
	if len(needle) == 0 {
		return 0
	}
	for i := from; i <= limit; i++ {
		if l.text[i] == needle[0] && slices.Equal(l.text[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

// startsWith mirrors Chars.startsWith(String, int).
func (l *lineNumbers) startsWith(s string, from int) bool {
	needle := u16(s)
	if from < 0 || from+len(needle) > len(l.text) {
		return false
	}
	return slices.Equal(l.text[from:from+len(needle)], needle)
}

func (l *lineNumbers) determineLocation(n *Node, index int) int {
	nextIndex := index
	nodeLength := 0
	textLength := 0
	switch n.Type {
	case DocumentTypeNode:
		nextIndex = l.indexOf("<!DOCTYPE", nextIndex)
	case CommentNode:
		nextIndex = l.indexOf("<!--", nextIndex)
	case ElementNode:
		nextIndex = l.indexOf("<"+n.Name, nextIndex)
		nodeLength = l.indexOf(">", nextIndex) - nextIndex + 1
	case CDATASectionNode:
		nextIndex = l.indexOf("<![CDATA[", nextIndex)
	case ProcessingInstructionNode:
		nextIndex = l.indexOf("<?"+n.Name, nextIndex)
	case TextNode:
		te := l.unexpandEntities(n.Value, true)
		newIndex := l.indexOf(te, nextIndex)
		if newIndex == -1 {
			// try again without escaping the quotes
			te = l.unexpandEntities(n.Value, false)
			newIndex = l.indexOf(te, nextIndex)
		}
		if newIndex > 0 {
			textLength = len(u16(te))
			nextIndex = newIndex
		} else if newIndex == -1 {
			// PMD does not find a text whose source is written
			// differently than unexpandEntities writes it, such as
			// "a > b" or "&#104;".  It then gives the node the region
			// from nextIndex to nextIndex - 1, which cannot be reported
			// (see PORT_NOTES.md, "Upstream bugs not reproduced").  The
			// port uses the text's place in the source.
			nextIndex = n.srcStart
			textLength = n.srcEnd - n.srcStart
		}
	}
	n.startOffset = nextIndex
	nextIndex += nodeLength
	for _, c := range n.Children {
		nextIndex = l.determineLocation(c, nextIndex)
	}
	// autoclosing element, eg <a />
	isAutoClose := len(n.Children) == 0 && n.Type == ElementNode && l.startsWith("/>", nextIndex-2)
	switch {
	case n.Type == ElementNode && !isAutoClose:
		nextIndex += 2 + len(u16(n.Name)) + 1 // </nodename>
	case n.Type == DocumentTypeNode:
		next := n.nextSibling()
		switch {
		case next != nil && next.Type == ElementNode:
			nextIndex = l.indexOf("<"+next.Name, nextIndex) - 1
		case next != nil && next.Type == CommentNode:
			nextIndex = l.indexOf("<!--", nextIndex)
		default:
			nextIndex = l.indexOf(">", nextIndex)
		}
	case n.Type == CommentNode:
		nextIndex += 4 + 3 // <!-- and -->
		nextIndex += len(u16(n.Value))
	case n.Type == TextNode:
		nextIndex += textLength
	case n.Type == CDATASectionNode:
		nextIndex += len("<![CDATA[") + len(u16(n.Value)) + len("]]>")
	case n.Type == ProcessingInstructionNode:
		nextIndex += len("<?") + len(u16(n.Name)) + len("?>") + len(u16(n.Value))
	}
	n.endOffset = nextIndex - 1
	return nextIndex
}

// unexpandEntities writes a text as DOMLineNumbers expects to find it in
// the source: with &, <, > and, if withQuotes, the quotes escaped, and
// the replacement texts of the document type's entities replaced by
// references to them.
func (l *lineNumbers) unexpandEntities(te string, withQuotes bool) string {
	result := strings.ReplaceAll(te, "&", "&amp;")
	result = strings.ReplaceAll(result, "<", "&lt;")
	result = strings.ReplaceAll(result, ">", "&gt;")
	if withQuotes {
		result = strings.ReplaceAll(result, `"`, "&quot;")
		result = strings.ReplaceAll(result, "'", "&apos;")
	}
	dt := l.doc.doctype
	if dt == nil {
		return result
	}
	entities := slices.Clone(dt.entities)
	// The DocumentType's NamedNodeMap keeps the entities sorted by name.
	sort.SliceStable(entities, func(i, j int) bool { return compareUTF16(entities[i].name, entities[j].name) < 0 })
	for _, e := range entities {
		// The Entity node has the replacement text as its child once the
		// entity was referenced.  Otherwise DOMLineNumbers looks for the
		// declaration in the internal subset Xerces reconstructs, where a
		// value is in single quotes only when it contains a double quote.
		if !e.referenced && (!strings.Contains(e.value, `"`) || strings.Contains(e.value, "'")) {
			continue
		}
		// String.replaceAll takes the replacement text as a regular
		// expression.
		re, err := regexp.Compile(e.value)
		if err != nil {
			continue
		}
		result = re.ReplaceAllLiteralString(result, "&"+e.name+";")
	}
	return result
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

// location gives the coordinates of the region from start to end, as
// TextRegion.fromBothOffsets and RootTextDocument.toLocation do.
func (p *positioner) location(start, end int) (beginLine, beginColumn, endLine, endColumn int) {
	beginLine, beginColumn = p.lineColumnAtOffset(start, true)
	if start == end {
		return beginLine, beginColumn, beginLine, beginColumn
	}
	endLine, endColumn = p.lineColumnAtOffset(end, false)
	return
}
