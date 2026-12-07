package vf

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// xpathTree exposes the tree to xpath.Build. Every node is an element:
// no Visualforce node class implements PMD's TextNode or CommentNode.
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

// XPathAttributes returns the getters of the node as XPath attributes:
// int getters are xs:integer, boolean getters xs:boolean, strings and the
// DataType enum xs:string, and null values xs:untypedAtomic "".
func (n *Node) XPathAttributes() []xpath.Attribute {
	getters := n.Getters()
	attrs := make([]xpath.Attribute, len(getters))
	for i, g := range getters {
		a := xpath.Attribute{Name: g.Name, Type: xpath.String, Value: g.Value}
		switch {
		case g.Null:
			a.Type, a.Value = xpath.Untyped, ""
		case g.Integer:
			a.Type = xpath.Integer
		case g.Boolean:
			a.Type = xpath.Boolean
		}
		attrs[i] = a
	}
	return attrs
}

// NewXPathDocument builds the XPath view of the tree under the root.
// fileName is what pmd:fileName() returns.
func NewXPathDocument(root *Node, fileName string) *xpath.Document[*Node] {
	return xpath.Build[*Node](xpathTree{}, root, fileName)
}
