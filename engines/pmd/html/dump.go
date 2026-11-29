package html

import (
	"sort"
	"strconv"
	"strings"
)

var dumpEscaper = strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\t", "\\t", "\r", "\\r")

// Dump writes the tree in the format of internal/refdump/HtmlRefDump.java:
// one line per node with its depth, XPath name, coordinates (LOCERR when
// PMD cannot compute them), its getters sorted by name and then its
// attributes, values escaped and null written as <null>.
func Dump(root *Node) string {
	var b strings.Builder
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		b.WriteString(strconv.Itoa(depth))
		b.WriteByte(' ')
		b.WriteString(n.XPathName())
		b.WriteByte(' ')
		var getters []string
		if n.locErr {
			b.WriteString("LOCERR")
		} else {
			b.WriteString(strconv.Itoa(n.BeginLine) + ":" + strconv.Itoa(n.BeginColumn) + "-" + strconv.Itoa(n.EndLine) + ":" + strconv.Itoa(n.EndColumn))
		}
		for _, g := range n.Getters() {
			v := dumpEscaper.Replace(g.Value)
			if g.Null || n.locErr && g.Integer {
				v = "<null>"
			}
			getters = append(getters, " ["+g.Name+"="+v+"]")
		}
		sort.Strings(getters)
		for _, g := range getters {
			b.WriteString(g)
		}
		if n.Type == ElementNode {
			for _, a := range n.Attrs {
				b.WriteString(" [" + a.Name + "=" + dumpEscaper.Replace(a.Value) + "]")
			}
		}
		b.WriteByte('\n')
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	return b.String()
}
