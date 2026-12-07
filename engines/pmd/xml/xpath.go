package xml

import (
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// xpathTree exposes the tree to xpath.Build.  Every node is an element,
// as in PMD, whose XmlNodeWrapper implements neither TextNode nor
// CommentNode: text nodes are "text" elements with a Text attribute.
type xpathTree struct{}

func (xpathTree) Children(n *Node) []*Node { return n.Children }

func (xpathTree) Info(n *Node, _ []xpath.Attribute) xpath.Info {
	return xpath.Info{
		Kind:        xpath.Element,
		Name:        n.XPathName(),
		Attributes:  n.XPathAttributes(),
		BeginLine:   n.BeginLine,
		BeginColumn: n.BeginColumn,
		EndLine:     n.EndLine,
		EndColumn:   n.EndColumn,
	}
}

// XPathAttributes returns the XPath attributes PMD gives the node
// (getXPathAttributesIterator): the Text of a text or CDATA node, the DOM
// attributes of an element as strings, and for the document the getters
// of RootXmlNode and of Node that AttributeAxisIterator finds.
func (n *Node) XPathAttributes() []xpath.Attribute {
	switch {
	case n.Type == DocumentNode:
		encoding := xpath.Attribute{Name: "XmlEncoding", Type: xpath.Untyped}
		if v, ok := n.XMLEncoding(); ok {
			encoding = xpath.Attribute{Name: "XmlEncoding", Type: xpath.String, Value: v}
		}
		return []xpath.Attribute{
			{Name: "BeginColumn", Type: xpath.Integer, Value: strconv.Itoa(n.BeginColumn)},
			{Name: "BeginLine", Type: xpath.Integer, Value: strconv.Itoa(n.BeginLine)},
			{Name: "EndColumn", Type: xpath.Integer, Value: strconv.Itoa(n.EndColumn)},
			{Name: "EndLine", Type: xpath.Integer, Value: strconv.Itoa(n.EndLine)},
			{Name: "Image", Type: xpath.Untyped},
			encoding,
			{Name: "XmlStandalone", Type: xpath.Boolean, Value: strconv.FormatBool(n.XMLStandalone())},
			{Name: "XmlVersion", Type: xpath.String, Value: n.XMLVersion()},
		}
	case n.IsText():
		return []xpath.Attribute{{Name: "Text", Type: xpath.String, Value: n.Value}}
	case n.Type == ElementNode:
		attrs := make([]xpath.Attribute, len(n.Attrs))
		for i, a := range n.Attrs {
			attrs[i] = xpath.Attribute{Name: a.Name, Type: xpath.String, Value: a.Value}
		}
		return attrs
	}
	return nil
}

// NewXPathDocument builds the XPath view of the tree under the document
// node root.  fileName is what pmd:fileName() returns.
func NewXPathDocument(root *Node, fileName string) *xpath.Document[*Node] {
	return xpath.Build[*Node](xpathTree{}, root, fileName)
}

// Select evaluates a compiled rule expression against the tree and returns
// the selected nodes in document order, as PMD reports them.
func Select(root *Node, q *xpath.Query, fileName string) ([]*Node, error) {
	return xpath.Select(q, NewXPathDocument(root, fileName))
}
