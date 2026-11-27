package apex

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// xpathTree exposes the tree to xpath.Build. Elements are named by node
// kind; their attributes are the node's XPath attributes, including
// BeginLine, BeginColumn, EndLine and EndColumn, with PMD's types. Apex nodes
// have no text children, so elements have an empty string value.
type xpathTree struct{}

func (xpathTree) Children(n *Node) []*Node { return n.Children }

func (xpathTree) Info(n *Node) xpath.Info {
	attrs := make([]xpath.Attribute, len(n.attributes))
	for i, a := range n.attributes {
		x := xpath.Attribute{Name: a.Name, Value: a.Value}
		switch a.Type {
		case AttrBoolean:
			x.Type = xpath.Boolean
		case AttrInt:
			x.Type = xpath.Integer
		case AttrList:
			x.Type = xpath.List
			x.Items = a.List
		default:
			x.Type = xpath.String
		}
		attrs[i] = x
	}
	return xpath.Info{
		Kind:        xpath.Element,
		Name:        n.Kind,
		Attributes:  attrs,
		BeginLine:   n.BeginLine,
		BeginColumn: n.BeginColumn,
		EndLine:     n.EndLine,
		EndColumn:   n.EndColumn,
	}
}

// NewXPathDocument builds the XPath view of the tree under root, the
// ApexFile node. fileName is what pmd:fileName() returns.
func NewXPathDocument(root *Node, fileName string) *xpath.Document[*Node] {
	return xpath.Build[*Node](xpathTree{}, root, fileName)
}

// Select evaluates a compiled rule expression against the tree and returns
// the selected nodes in document order, as PMD reports them.
func Select(root *Node, q *xpath.Query, fileName string) ([]*Node, error) {
	return xpath.Select(q, NewXPathDocument(root, fileName))
}
