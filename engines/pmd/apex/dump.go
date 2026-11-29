package apex

import (
	"io"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"
)

// DumpOptions configures DumpXML.
type DumpOptions struct {
	// CommonAttributes includes BeginLine, BeginColumn, EndLine and
	// EndColumn, as PMD's renderCommonAttributes property does.
	CommonAttributes bool
	// TrailingNewline adds the newline that "sf code-analyzer ast-dump"
	// prints after PMD's output.
	TrailingNewline bool
}

// DumpXML writes the tree in the format of PMD's XML tree renderer with its
// default settings, which is what "sf code-analyzer ast-dump --format xml"
// prints: four-space indentation, single-quoted attributes sorted by name,
// and PMD's attribute escaping, which escapes "<" before "&" so that "<"
// becomes "&amp;lt;".
func DumpXML(w io.Writer, root *Node, opts DumpOptions) error {
	return treedump.WriteXML(w, dumpTree(root, opts.CommonAttributes), treedump.XMLOptions{TrailingNewline: opts.TrailingNewline})
}

// DumpJSON writes the tree in the format of "sf code-analyzer ast-dump
// --format json" (see treedump.WriteJSON).
func DumpJSON(w io.Writer, root *Node, file string) error {
	return treedump.WriteJSON(w, dumpTree(root, false), file, "apex")
}

// dumpTree converts the tree for package treedump, with or without the
// coordinate attributes.
func dumpTree(n *Node, common bool) *treedump.Node {
	d := &treedump.Node{Name: n.Kind}
	for _, a := range n.attributes {
		if !common && coordinateAttributes[a.Name] {
			continue
		}
		d.Attributes = append(d.Attributes, [2]string{a.Name, a.Value})
	}
	for _, c := range n.Children {
		d.Children = append(d.Children, dumpTree(c, common))
	}
	return d
}
