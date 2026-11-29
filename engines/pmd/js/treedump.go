package js

import (
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"
)

// TreeDump converts the tree for package treedump, as PMD's XML tree
// renderer writes it: each node with its XPath attributes sorted by name,
// without the coordinates, and null values written as empty strings.
func TreeDump(n *Node) *treedump.Node {
	d := &treedump.Node{Name: n.Kind}
	for _, a := range n.XPathAttributes() {
		switch a.Name {
		case "BeginLine", "BeginColumn", "EndLine", "EndColumn":
			continue
		}
		// An untyped attribute is null, which the renderer writes as an
		// empty string.
		d.Attributes = append(d.Attributes, [2]string{a.Name, a.Value})
	}
	slices.SortFunc(d.Attributes, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	for _, c := range n.Children {
		d.Children = append(d.Children, TreeDump(c))
	}
	return d
}
