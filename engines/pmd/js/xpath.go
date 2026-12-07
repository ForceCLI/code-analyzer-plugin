package js

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// xpathTree exposes the tree to xpath.Build. Every node is an element, as
// in PMD, whose ECMAScript nodes implement neither TextNode nor
// CommentNode.
type xpathTree struct{}

func (xpathTree) Children(n *Node) []*Node { return n.Children }

func (xpathTree) Info(n *Node, attrs []xpath.Attribute) xpath.Info {
	return xpath.Info{
		Kind:        xpath.Element,
		Name:        n.Kind,
		Attributes:  n.AppendXPathAttributes(attrs),
		BeginLine:   n.BeginLine,
		BeginColumn: n.BeginColumn,
		EndLine:     n.EndLine,
		EndColumn:   n.EndColumn,
	}
}

// NewXPathDocument builds the XPath view of the tree under root.
// fileName is what pmd:fileName() returns.
func NewXPathDocument(root *Node, fileName string) *xpath.Document[*Node] {
	return xpath.Build[*Node](xpathTree{}, root, fileName)
}

// Dump writes one line per node: the depth, the XPath name, the
// coordinates (LOCERR when PMD cannot compute them) and the XPath
// attributes sorted by name, with null written as <null> and \, line
// feeds, tabs and carriage returns escaped. It is the format of
// internal/refdump/JsRefDump.java, which writes PMD's trees.
func Dump(w io.Writer, root *Node) error {
	var sb strings.Builder
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		fmt.Fprintf(&sb, "%d %s ", depth, n.Kind)
		if n.BadLocation {
			sb.WriteString("LOCERR")
		} else {
			fmt.Fprintf(&sb, "%d:%d-%d:%d", n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn)
		}
		attrs := n.XPathAttributes()
		parts := make([]string, 0, len(attrs))
		for _, a := range attrs {
			v := a.Value
			if a.Type == xpath.Untyped {
				v = "<null>"
			} else {
				v = escapeDump(v)
			}
			parts = append(parts, a.Name+"="+v)
		}
		sort.Strings(parts)
		for _, p := range parts {
			sb.WriteString(" [" + p + "]")
		}
		sb.WriteByte('\n')
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	_, err := io.WriteString(w, sb.String())
	return err
}

func escapeDump(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(s)
}
