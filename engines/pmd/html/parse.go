package html

import (
	"strings"
	"unicode/utf16"
)

// Options changes how the tree is built.
type Options struct {
	// Quirks reproduces the results of PMD that the port does not
	// reproduce (PORT_NOTES.md, "Upstream bugs not reproduced"): the
	// content of script and style elements is read as markup, void
	// elements hold the nodes that follow them, and the regions are those
	// LineNumbers computes. It exists to compare trees with PMD's; the
	// engine does not use it.
	Quirks bool
}

// Parse builds PMD's HTML tree of the text and returns its document node.
// Reading HTML does not fail.
func Parse(text string) *Node {
	return ParseWithOptions(text, Options{})
}

// ParseWithOptions is Parse with options.
func ParseWithOptions(text string, opts Options) *Node {
	src := utf16.Encode([]rune(NormalizeText(text)))
	doc := build(tokenize(src, !opts.Quirks), opts)
	l := &lineNumbers{text: src, quirks: opts.Quirks}
	l.determine(doc, 0)
	pos := newPositioner(src)
	var set func(n *Node)
	set = func(n *Node) {
		var ok bool
		n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn, ok = pos.location(n.startOffset, n.endOffset)
		n.locErr = !ok
		if !opts.Quirks && n.Type == ElementNode && n.endOffset > n.startOffset {
			// PMD's region of an element ends before its last ">", and
			// the end of a region that ends at the start of a line is the
			// end of the line before. The port gives the position of the
			// ">", which is the same except for a ">" that starts a line
			// (</p and > on the next line).
			n.EndLine, n.EndColumn = pos.lineColumnAtOffset(n.endOffset, true)
		}
		for _, c := range n.Children {
			set(c)
		}
	}
	set(doc)
	return doc
}

// NormalizeText mirrors TextFileContent.normalizeCharSeq: a leading byte
// order mark is removed and \r\n and \r become \n.
func NormalizeText(s string) string {
	s = strings.TrimPrefix(s, "\uFEFF")
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}
