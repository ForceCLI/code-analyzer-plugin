package html

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// xpathTree exposes the tree to xpath.Build. Text nodes and comments are
// XPath text and comment nodes, as ASTHtmlTextNode and ASTHtmlComment
// implement PMD's TextNode and CommentNode; the other nodes are elements
// named by their node name, with their getters and, for an element, its
// attributes as XPath attributes.
type xpathTree struct{}

func (xpathTree) Children(n *Node) []*Node { return n.Children }

func (xpathTree) Info(n *Node, _ []xpath.Attribute) xpath.Info {
	info := xpath.Info{
		Kind:        xpath.Element,
		Name:        n.XPathName(),
		BeginLine:   n.BeginLine,
		BeginColumn: n.BeginColumn,
		EndLine:     n.EndLine,
		EndColumn:   n.EndColumn,
	}
	switch n.Type {
	case TextNode:
		info.Kind = xpath.Text
		info.Text = n.NormalizedText()
		return info
	case CommentNode:
		info.Kind = xpath.Comment
		info.Text = n.Text
		return info
	}
	info.Attributes = n.XPathAttributes()
	return info
}

// XPathAttributes returns the XPath attributes PMD gives the node
// (getXPathAttributesIterator): the getters, then, for an element, its
// attributes as strings.
func (n *Node) XPathAttributes() []xpath.Attribute {
	var attrs []xpath.Attribute
	for _, g := range n.Getters() {
		a := xpath.Attribute{Name: g.Name, Type: xpath.String, Value: g.Value}
		switch {
		case g.Null:
			a.Type, a.Value = xpath.Untyped, ""
		case g.Integer:
			a.Type = xpath.Integer
		}
		attrs = append(attrs, a)
	}
	if n.Type == ElementNode {
		for _, at := range n.Attrs {
			attrs = append(attrs, xpath.Attribute{Name: at.Name, Type: xpath.String, Value: at.Value})
		}
	}
	return attrs
}

// NewXPathDocument builds the XPath view of the tree under the document
// node root. fileName is what pmd:fileName() returns.
func NewXPathDocument(root *Node, fileName string) *xpath.Document[*Node] {
	return xpath.Build[*Node](xpathTree{}, root, fileName)
}
