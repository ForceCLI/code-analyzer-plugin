package xml

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"

// TreeDump converts the tree for package treedump, as PMD's XML tree
// renderer sees it: each node with its XPath name and attributes, null
// written as an empty string.
func TreeDump(n *Node) *treedump.Node {
	var attrs [][2]string
	for _, a := range n.XPathAttributes() {
		attrs = append(attrs, [2]string{a.Name, a.Value})
	}
	d := &treedump.Node{Name: n.XPathName(), Attributes: treedump.SortAttributes(attrs)}
	for _, c := range n.Children {
		d.Children = append(d.Children, TreeDump(c))
	}
	return d
}
