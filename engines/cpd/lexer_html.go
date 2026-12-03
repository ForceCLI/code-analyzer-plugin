package cpd

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/html"

// htmlLexer is HtmlCpdLexer of PMD 7.29.0: one token for each node of
// PMD's HTML tree in document order, the node name as image (the whole
// text for a text node), at the region of an element's start tag and at
// the node's report location for the other nodes; after an element's
// children, a token "/<name>" at the region of the end tag that closed it,
// when jsoup recorded one. The tree is the one the pmd engine builds
// (engines/pmd/html), without the upstream bugs that package does not
// reproduce. HtmlCpdLexer applies no CPD-OFF suppression.
type htmlLexer struct{}

func (htmlLexer) tokenize(doc *document, f *tokenFactory) error {
	var failed bool
	var traverse func(n *html.Node)
	traverse = func(n *html.Node) {
		image := n.XPathName()
		if n.Type == html.TextNode {
			image = n.Text
		}
		if r := n.OpeningTag; r != nil {
			f.recordToken(image, r.BeginLine, r.BeginColumn, r.EndLine, r.EndColumn)
		} else {
			if n.BeginLine == 0 {
				// Only with quirks: PMD's region of the node is one that
				// FileLocation rejects, and HtmlCpdLexer's exception ends
				// the run of every language.
				failed = true
			}
			f.recordToken(image, n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn)
		}
		for _, c := range n.Children {
			traverse(c)
		}
		if r := n.ClosingTag; r != nil {
			f.recordToken("/"+n.XPathName(), r.BeginLine, r.BeginColumn, r.EndLine, r.EndColumn)
		}
	}
	traverse(html.ParseWithOptions(doc.text, html.Options{Quirks: quirks}))
	if failed {
		return &lexError{line: 1, column: 1, message: "IndexOutOfBoundsException in HtmlCpdLexer (sf's CPD run fails)"}
	}
	return nil
}
