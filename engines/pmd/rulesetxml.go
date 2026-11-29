package pmd

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
)

// This file reads ruleset documents as PMD's RuleSetFactory reads them,
// and formats the messages PMD reports about them as nice-xml-messages
// 3.1 (com.github.oowekyala.ooxml) formats them: a header with the
// position, the lines around it and a line of carets under the element or
// attribute.

// rulesetDocument is a parsed ruleset file: the DOM that a
// DocumentBuilder without namespace awareness builds, and the positions of
// its nodes in the text.
type rulesetDocument struct {
	root *pmdxml.Node
	pos  *xmlPositioner
}

var doctypePattern = regexp.MustCompile(`^(?:\s|<\?[^?]*(?:\?[^>][^?]*)*\?>|<!--(?:[^-]|-[^-])*-->)*<!DOCTYPE`)

// doctypeDisallowed is the message of the SAXParseException Xerces throws
// for a document type declaration, which RuleSetFactory disallows.
const doctypeDisallowed = `DOCTYPE is disallowed when the feature "http://apache.org/xml/features/disallow-doctype-decl" set to true.`

// parseRulesetDocument parses a ruleset file. A document that is not
// well-formed, or that has a document type declaration, gives the message
// of the SAXParseException Xerces throws.
func parseRulesetDocument(text, systemID string) (*rulesetDocument, string, bool) {
	body := strings.TrimPrefix(text, "\uFEFF")
	if loc := strings.Index(body, "?>"); strings.HasPrefix(body, "<?xml") && loc >= 0 {
		body = body[loc+2:]
	}
	if doctypePattern.MatchString(body) {
		return nil, doctypeDisallowed, false
	}
	doc, err := pmdxml.ParseWithOptions(text, pmdxml.ParseOptions{NamespaceUnaware: true})
	if err != nil {
		if perr, ok := err.(*pmdxml.ParseError); ok {
			return nil, perr.Message, false
		}
		return nil, err.Error(), false
	}
	return &rulesetDocument{root: doc, pos: newXMLPositioner(text, systemID)}, "", true
}

// elementChildren returns the element children of a node (DomUtils.children).
func elementChildren(n *pmdxml.Node) []*pmdxml.Node {
	var out []*pmdxml.Node
	for _, c := range n.Children {
		if c.Type == pmdxml.ElementNode {
			out = append(out, c)
		}
	}
	return out
}

// attr returns the value of an attribute and whether the element has it.
func attr(n *pmdxml.Node, name string) (string, bool) {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// attrValue returns Element.getAttribute: the value, or "" without the
// attribute.
func attrValue(n *pmdxml.Node, name string) string {
	v, _ := attr(n, name)
	return v
}

// parseTextNode is XmlUtil.parseTextNode: the text and CDATA children of
// a node, joined.
func parseTextNode(n *pmdxml.Node) string {
	var b strings.Builder
	for _, c := range n.Children {
		if c.Type == pmdxml.TextNode || c.Type == pmdxml.CDATASectionNode {
			b.WriteString(c.Value)
		}
	}
	return b.String()
}

// textContent is Node.getTextContent: the text and CDATA nodes of the
// subtree, joined.
func textContent(n *pmdxml.Node) string {
	var b strings.Builder
	var walk func(*pmdxml.Node)
	walk = func(n *pmdxml.Node) {
		for _, c := range n.Children {
			switch c.Type {
			case pmdxml.TextNode, pmdxml.CDATASectionNode:
				b.WriteString(c.Value)
			case pmdxml.ElementNode:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

// xmlPosition is XmlPosition: a one-based line and column and the length
// of the marked text, or an undefined position (line -1).
type xmlPosition struct {
	line, column, length int
}

func (p xmlPosition) undefined() bool { return p.line < 0 || p.column < 0 }

// xmlPositioner is FullFilePositioner with its NewOffsetScanner: it finds
// the offset of a node from the end of the node before it, as
// nice-xml-messages does, in UTF-16 code units of the text.
type xmlPositioner struct {
	systemID    string
	text        []uint16
	lines       []string
	lineOffsets []int
	start       map[*pmdxml.Node]int
	end         map[*pmdxml.Node]int
	content     map[*pmdxml.Node]int
}

func newXMLPositioner(text, systemID string) *xmlPositioner {
	p := &xmlPositioner{
		systemID: systemID,
		text:     utf16.Encode([]rune(text)),
		start:    map[*pmdxml.Node]int{},
		end:      map[*pmdxml.Node]int{},
		content:  map[*pmdxml.Node]int{},
	}
	p.splitLines()
	return p
}

// splitLines is TextDoc: the lines as Scanner.nextLine returns them and
// the offset of each.
func (p *xmlPositioner) splitLines() {
	units := p.text
	offset := 0
	for offset < len(units) {
		p.lineOffsets = append(p.lineOffsets, offset)
		i := offset
		for i < len(units) && !isLineSeparator(units[i]) {
			i++
		}
		p.lines = append(p.lines, string(utf16.Decode(units[offset:i])))
		if i < len(units) {
			if units[i] == '\r' && i+1 < len(units) && units[i+1] == '\n' {
				i++
			}
			i++
		}
		offset = i
	}
	if len(p.lines) == 0 {
		p.lines = []string{""}
	}
}

func isLineSeparator(c uint16) bool {
	return c == '\n' || c == '\r' || c == 0x2028 || c == 0x2029 || c == 0x85
}

func (p *xmlPositioner) indexOf(s string, from int) int {
	if from < 0 || from >= len(p.text) {
		return -1
	}
	target := utf16.Encode([]rune(s))
	for i := from; i+len(target) <= len(p.text); i++ {
		if slices.Equal(p.text[i:i+len(target)], target) {
			return i
		}
	}
	return -1
}

func (p *xmlPositioner) startsWith(s string, at int) bool {
	target := utf16.Encode([]rune(s))
	return at >= 0 && at+len(target) <= len(p.text) && slices.Equal(p.text[at:at+len(target)], target)
}

func (p *xmlPositioner) endIdxOf(s string, from int) int {
	i := p.indexOf(s, from)
	if i < 0 {
		return -1
	}
	return i + len(utf16.Encode([]rune(s)))
}

func previousSibling(n *pmdxml.Node) *pmdxml.Node {
	if n.Parent == nil {
		return nil
	}
	for i, c := range n.Parent.Children {
		if c == n && i > 0 {
			return n.Parent.Children[i-1]
		}
	}
	return nil
}

func (p *xmlPositioner) startOffset(n *pmdxml.Node) int {
	if v, ok := p.start[n]; ok {
		return v
	}
	v := p.startOffsetImpl(n)
	p.start[n] = v
	return v
}

func (p *xmlPositioner) startOffsetImpl(n *pmdxml.Node) int {
	if n.Type == pmdxml.DocumentNode {
		if len(p.text) == 0 {
			return -1
		}
		return 0
	}
	var start int
	if prev := previousSibling(n); prev != nil {
		start = p.endOffset(prev)
	} else if n.Parent != nil {
		start = p.contentStartOffset(n.Parent)
	} else {
		start = -1
	}
	if start < 0 {
		return -1
	}
	switch n.Type {
	case pmdxml.TextNode:
		return start
	default:
		return p.indexOf("<", start)
	}
}

func (p *xmlPositioner) endOffset(n *pmdxml.Node) int {
	if v, ok := p.end[n]; ok {
		return v
	}
	v := p.endOffsetImpl(n)
	p.end[n] = v
	return v
}

func (p *xmlPositioner) endOffsetImpl(n *pmdxml.Node) int {
	switch n.Type {
	case pmdxml.CommentNode:
		return p.endIdxOf("-->", p.startOffset(n))
	case pmdxml.CDATASectionNode:
		return p.endIdxOf("]]>", p.startOffset(n))
	case pmdxml.ProcessingInstructionNode:
		// NewOffsetScanner has no case for processing instructions and
		// throws IllegalStateException; a processing instruction ends at
		// its "?>".
		return p.endIdxOf("?>", p.startOffset(n))
	case pmdxml.TextNode:
		return p.textEnd(n)
	case pmdxml.DocumentNode:
		return len(p.text)
	case pmdxml.DocumentTypeNode:
		return p.endIdxOf("]>", p.startOffset(n))
	}
	if len(n.Children) > 0 {
		return p.endIdxOf(">", p.endOffset(n.Children[len(n.Children)-1]))
	}
	content := p.contentStartOffset(n)
	if content < 0 {
		return content
	}
	if content >= 2 && p.text[content-2] == '/' {
		return content
	}
	return p.endIdxOf(">", content)
}

// textEnd is NewOffsetScanner.textEnd, with the loop bound it has: the
// loop compares the offset in the file with the length of the text, so
// references and CDATA markup are counted only in a text that starts
// before an offset equal to its length.
func (p *xmlPositioner) textEnd(n *pmdxml.Node) int {
	start := p.startOffset(n)
	realLength := len(utf16.Encode([]rune(n.Value)))
	inCdata := false
	for i := start; i < len(p.text) && i < realLength; {
		switch {
		case !inCdata && p.text[i] == '&':
			refEnd := p.indexOf(";", i)
			realLength += refEnd - i - 1
			i = refEnd + 1
		case !inCdata && p.startsWith("<![CDATA[", i):
			inCdata = true
			i += 9
			realLength += 9
		case inCdata && p.startsWith("]]>", i):
			inCdata = false
			i += 3
			realLength += 3
		default:
			i++
		}
	}
	return start + realLength
}

func (p *xmlPositioner) contentStartOffset(n *pmdxml.Node) int {
	if v, ok := p.content[n]; ok {
		return v
	}
	var v int
	switch n.Type {
	case pmdxml.DocumentNode:
		firstLt := p.indexOf("<", 0)
		switch {
		case firstLt < 0:
			v = firstLt
		case p.startsWith("<?xml", firstLt):
			v = p.endIdxOf(">", firstLt)
		case len(p.text) == 0:
			v = -1
		default:
			v = 0
		}
	case pmdxml.ElementNode:
		lt := p.indexOf(">", p.startOffset(n))
		if lt < 0 {
			v = -1
		} else {
			v = lt + 1
		}
	case pmdxml.DocumentTypeNode:
		v = addOffset(p.startOffset(n), len("<!DOCTYPE"))
	case pmdxml.CommentNode:
		v = addOffset(p.startOffset(n), len("<!--"))
	case pmdxml.ProcessingInstructionNode:
		start := p.startOffset(n)
		if start < 0 {
			v = start
		} else {
			v = start + 2 + len(utf16.Encode([]rune(n.Name))) + 1
		}
	default:
		v = -1
	}
	p.content[n] = v
	return v
}

func addOffset(base, diff int) int {
	if base < 0 {
		return -1
	}
	return base + diff
}

// javaWhitespaceClass is \s of java.util.regex.
const javaWhitespaceClass = `[ \t\n\x0B\f\r]`

// attributeOffset is NewOffsetScanner.attributeOffset: the first match of
// "<name>\s*=" between the start of the element and the first '>' after
// it.
func (p *xmlPositioner) attributeOffset(name string, start int) int {
	end := p.indexOf(">", start)
	if end < 0 {
		end = len(p.text)
	}
	re, err := regexp.Compile(name + javaWhitespaceClass + `*=`)
	if err != nil {
		return start
	}
	region := string(utf16.Decode(p.text[start:end]))
	loc := re.FindStringIndex(region)
	if loc == nil {
		return start
	}
	return start + len(utf16.Encode([]rune(region[:loc[0]])))
}

// position returns the position of an element, or of its attribute when
// attrName is not empty.
func (p *xmlPositioner) position(n *pmdxml.Node, attrName string) xmlPosition {
	offset := p.startOffset(n)
	length := len(utf16.Encode([]rune(n.Name))) + 1
	if attrName != "" && offset >= 0 {
		offset = p.attributeOffset(attrName, offset)
		length = len(utf16.Encode([]rune(attrName)))
	}
	if offset < 0 {
		return xmlPosition{line: -1, column: -1}
	}
	line := p.lineNumberFromOffset(offset)
	column := 0
	if line-1 >= 0 && line-1 < len(p.lineOffsets) {
		column = offset - p.lineOffsets[line-1] + 1
	}
	return xmlPosition{line: line, column: column, length: length}
}

func (p *xmlPositioner) lineNumberFromOffset(offset int) int {
	i, found := slices.BinarySearch(p.lineOffsets, offset)
	if found {
		return i + 1
	}
	return i
}

// xmlSeverity is XmlSeverity.
type xmlSeverity string

const (
	xmlWarning xmlSeverity = "Warning"
	xmlError   xmlSeverity = "Error"
)

// format is NiceXmlMessageFormatter.FULL_MESSAGE with three context
// lines: the header and the lines around the position with a line of
// carets and the message under it, or the header and the message when the
// position is undefined.
func (p *xmlPositioner) format(severity xmlSeverity, pos xmlPosition, message string) string {
	header := string(severity)
	if pos.undefined() {
		return header + " in " + p.systemID + " - " + message
	}
	header += " at " + p.systemID + ":" + strconv.Itoa(pos.line) + ":" + strconv.Itoa(pos.column)
	zero := pos.line - 1
	first := max(0, zero-2)
	last := min(len(p.lines), zero+3)
	if zero < 0 || zero >= len(p.lines) {
		return header + " - " + message
	}
	lines := p.lines[first:last]
	errorIdx := zero - first
	pad := len(strconv.Itoa(len(lines) + first))
	numbered := make([]string, 0, len(lines)+2)
	for i, l := range lines {
		numbered = append(numbered, fmt.Sprintf(" %*d| %s", pad, i+first+1, l))
	}
	offset := pad + 3
	caret := strings.Repeat(" ", pos.column+offset-1) + strings.Repeat("^", max(pos.length, 1)) + " " + javaTrim(message)
	numbered = slices.Insert(numbered, errorIdx+1, caret, "")
	return header + "\n" + strings.Join(numbered, "\n")
}
