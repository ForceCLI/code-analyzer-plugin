// Package html builds the tree PMD 7.29.0 builds for HTML files
// (pmd-html: HtmlParser, HtmlTreeBuilder, LineNumbers). PMD reads the file
// with jsoup 1.23.2's XML parser (Parser.xmlParser()), and each jsoup node
// becomes a PMD node with the text region LineNumbers computes.
//
// The package ports the part of jsoup's tokenizer that its XML parser uses
// (tokenizer.go, scan.go) and the rules of jsoup's XmlTreeBuilder
// (tree.go): no element is implied or closed implicitly, an end tag closes
// the nearest open element of the same name (case-sensitive) and the
// elements opened after it, and an end tag without such an element is
// ignored. Where jsoup's XML parser and LineNumbers give results that do
// not describe the source, the port does not reproduce them (see "HTML
// tree" in PORT_NOTES.md): script and style hold text, void elements have
// no content, and each node's region is the region of its source.
// Options.Quirks reproduces PMD's results, for comparing trees with PMD's.
package html

import (
	"strconv"
	"strings"
)

// NodeType is the class of a node: the jsoup node PMD wraps.
type NodeType int

const (
	DocumentNode NodeType = iota
	ElementNode
	TextNode
	CommentNode
	CDataNode
	DocumentTypeNode
	XMLDeclarationNode
)

// Attr is an attribute of an element or an XML declaration.
type Attr struct {
	Name, Value string
}

// Node is a node of PMD's HTML tree.
type Node struct {
	Type NodeType
	// Name is jsoup's node name: the tag name as written for an element,
	// "#document", "#text", "#comment", "#cdata", "#doctype" or
	// "#declaration".
	Name string
	// Attrs are the attributes of an element in source order, without
	// duplicates (the first of each name is kept).
	Attrs []Attr
	// Text is the decoded text of a text node (TextNode.getWholeText),
	// the data of a comment and the text of a CDATA section.
	Text string
	// DeclName is the name of an XML declaration (xml in <?xml ...?>).
	DeclName string
	// DoctypeName, PublicID and SystemID are the fields of a document
	// type.
	DoctypeName, PublicID, SystemID string
	// SelfClosing reports whether an element's start tag ends with "/>".
	SelfClosing bool

	Children []*Node
	Parent   *Node

	BeginLine, BeginColumn, EndLine, EndColumn int

	// OpeningTag is the source region of an element's start tag
	// (ASTHtmlElement.getOpeningTagRegion); nil for the other nodes.
	OpeningTag *Region
	// ClosingTag is the source region of the end tag that closed an
	// element (ASTHtmlElement.getClosingTagRegion), or nil when jsoup
	// closed the element without an end tag of its name.
	ClosingTag *Region

	// srcStart and srcEnd are the source extent of the node's own markup:
	// the start tag of an element, the whole text of the other nodes.
	srcStart, srcEnd int
	// closeEnd is the offset after the end tag that closed an element,
	// or -1 when no end tag of its own closed it.
	closeEnd int
	// tagCloseStart and tagCloseEnd are jsoup's end source range of an
	// element (Element.endSourceRange), or -1 when it is implicit: the
	// region of the end tag that closed it when the tag's lower case name
	// equals the element's. An end tag closes the elements opened after
	// the element of its name, and those whose name differs only in case
	// get its range too.
	tagCloseStart, tagCloseEnd int
	// locErr is set when the region is one that PMD's FileLocation
	// rejects (Options.Quirks only).
	locErr bool
	// startOffset and endOffset are the region LineNumbers gives the node
	// (endOffset is exclusive).
	startOffset, endOffset int
}

// Region is a source region: the line and column of its first character
// and the line and column after its last character.
type Region struct {
	BeginLine, BeginColumn, EndLine, EndColumn int
}

// Attribute returns the value of the element's first attribute whose name
// equals name ignoring case (ASTHtmlElement.getAttribute).
func (n *Node) Attribute(name string) (string, bool) {
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name, name) {
			return a.Value, true
		}
	}
	return "", false
}

// HasAttribute is ASTHtmlElement.hasAttribute: an attribute whose name
// equals name ignoring case.
func (n *Node) HasAttribute(name string) bool {
	_, ok := n.Attribute(name)
	return ok
}

// XPathName is the node's name in XPath (getXPathNodeName): the node name;
// text and comment nodes are XPath text and comment nodes.
func (n *Node) XPathName() string { return n.Name }

// NormalizedText is TextNode.text: the whole text with each run of white
// space (space, tab, line feed, form feed, carriage return and no-break
// space) replaced by one space and zero-width spaces and soft hyphens
// removed (StringUtil.normaliseWhitespace).
func (n *Node) NormalizedText() string {
	var b strings.Builder
	lastWasWhite := false
	for _, r := range n.Text {
		switch r {
		case ' ', '\t', '\n', '\f', '\r', 0xA0:
			if !lastWasWhite {
				b.WriteByte(' ')
			}
			lastWasWhite = true
		case 0x200B, 0xAD:
		default:
			b.WriteRune(r)
			lastWasWhite = false
		}
	}
	return b.String()
}

// Getters returns the attributes AttributeAxisIterator finds on the PMD
// node's getters: the coordinates, Image (null) and
// NodeName of every node, Text and WholeText of a text node, Data of a
// comment, Text of a CDATA section, Name, PublicId and SystemId of a
// document type and Name of an XML declaration.
func (n *Node) Getters() []NamedValue {
	g := []NamedValue{
		{Name: "BeginColumn", Value: strconv.Itoa(n.BeginColumn), Integer: true},
		{Name: "BeginLine", Value: strconv.Itoa(n.BeginLine), Integer: true},
		{Name: "EndColumn", Value: strconv.Itoa(n.EndColumn), Integer: true},
		{Name: "EndLine", Value: strconv.Itoa(n.EndLine), Integer: true},
		{Name: "Image", Null: true},
		{Name: "NodeName", Value: n.Name},
	}
	switch n.Type {
	case TextNode:
		g = append(g, NamedValue{Name: "Text", Value: n.NormalizedText()}, NamedValue{Name: "WholeText", Value: n.Text})
	case CommentNode:
		g = append(g, NamedValue{Name: "Data", Value: n.Text})
	case CDataNode:
		g = append(g, NamedValue{Name: "Text", Value: n.Text})
	case DocumentTypeNode:
		g = append(g, NamedValue{Name: "Name", Value: n.DoctypeName}, NamedValue{Name: "PublicId", Value: n.PublicID},
			NamedValue{Name: "SystemId", Value: n.SystemID})
	case XMLDeclarationNode:
		g = append(g, NamedValue{Name: "Name", Value: n.DeclName})
	}
	return g
}

// NamedValue is an XPath attribute of a getter.
type NamedValue struct {
	Name, Value string
	// Integer marks an int getter, Null a getter that returns null.
	Integer, Null bool
}
