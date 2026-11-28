// Package xml builds the tree PMD 7.26.0 builds for XML files
// (pmd-xml, net.sourceforge.pmd.lang.xml.ast.internal): one node for each
// node of the DOM that Xerces builds, the XPath attributes PMD gives them,
// and the coordinates PMD's DOMLineNumbers computes.  The document is
// tokenized with encoding/xml; the checks Xerces makes and encoding/xml
// does not, and Xerces's error messages, are added in this package (see
// parse.go).
package xml

import (
	"strings"
)

// NodeType is the type of a DOM node, with the values of
// org.w3c.dom.Node's constants.
type NodeType int

const (
	ElementNode               NodeType = 1
	TextNode                  NodeType = 3
	CDATASectionNode          NodeType = 4
	ProcessingInstructionNode NodeType = 7
	CommentNode               NodeType = 8
	DocumentNode              NodeType = 9
	DocumentTypeNode          NodeType = 10
)

// Attr is an attribute of an element: its qualified name as written and
// its normalized value.
type Attr struct {
	Name  string
	Value string
}

// Node is a node of the DOM, wrapped as PMD wraps it (XmlNodeWrapper).
type Node struct {
	Type NodeType
	// Name is the DOM node name: the qualified name of an element,
	// "#text", "#cdata-section", "#comment", "#document", the target of a
	// processing instruction, or the name of a document type.
	Name string
	// Value is the data of a text, CDATA section, comment or processing
	// instruction node.
	Value string
	// Attrs are the attributes of an element, including namespace
	// declarations, sorted by name as Xerces's AttributeMap keeps them.
	Attrs    []Attr
	Parent   *Node
	Children []*Node

	// The coordinates of the node, from the offsets DOMLineNumbers
	// computes (see linenumbers.go).
	BeginLine, BeginColumn, EndLine, EndColumn int

	// startOffset and endOffset are the offsets DOMLineNumbers gives the
	// node, in UTF-16 code units of the text.
	startOffset, endOffset int
	// srcStart and srcEnd are the offsets of a text node's source text,
	// in UTF-16 code units.
	srcStart, srcEnd int

	// The document node holds the XML declaration's values and the
	// document type's entities.
	decl    *declaration
	doctype *doctype
}

// declaration holds the values of the XML declaration that the DOM's
// Document reports.
type declaration struct {
	version    string
	encoding   string
	hasEncod   bool
	standalone bool
}

// XPathName is the name of the node in XPath expressions:
// getXPathNodeName, the DOM node name without "#".
func (n *Node) XPathName() string {
	return strings.ReplaceAll(n.Name, "#", "")
}

// IsText reports whether the node is a DOM Text node, which includes
// CDATA sections.
func (n *Node) IsText() bool {
	return n.Type == TextNode || n.Type == CDATASectionNode
}

// XMLEncoding returns Document.getXmlEncoding: the encoding named in the
// XML declaration, and false when there is none (Java's null).
func (n *Node) XMLEncoding() (string, bool) {
	if n.decl == nil {
		return "", false
	}
	return n.decl.encoding, n.decl.hasEncod
}

// XMLStandalone returns Document.getXmlStandalone.
func (n *Node) XMLStandalone() bool {
	return n.decl != nil && n.decl.standalone
}

// XMLVersion returns Document.getXmlVersion: the version of the XML
// declaration, "1.0" without one.
func (n *Node) XMLVersion() string {
	if n.decl == nil || n.decl.version == "" {
		return "1.0"
	}
	return n.decl.version
}

func (n *Node) appendChild(c *Node) {
	c.Parent = n
	n.Children = append(n.Children, c)
}

// nextSibling returns the following sibling, or nil.
func (n *Node) nextSibling() *Node {
	if n.Parent == nil {
		return nil
	}
	for i, c := range n.Parent.Children {
		if c == n && i+1 < len(n.Parent.Children) {
			return n.Parent.Children[i+1]
		}
	}
	return nil
}

// DocumentElement returns the root element of a document node.
func (n *Node) DocumentElement() *Node {
	for _, c := range n.Children {
		if c.Type == ElementNode {
			return c
		}
	}
	return nil
}
