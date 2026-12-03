// Package apex builds the syntax tree that PMD 7.29.0 builds for Apex
// source: the same node kinds, XPath attributes and coordinates. It parses
// with apexfmt's ANTLR parser, translates the parse tree to a port of Google's
// Summit AST (package summit), and builds PMD's nodes from it as PMD's
// ApexTreeBuilder does.
package apex

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// ParseOptions configures Parse.
type ParseOptions struct {
	// SuppressMarker is the text that marks a line comment as a suppression
	// comment. The default is "NOPMD".
	SuppressMarker string
}

// Parse parses Apex source and returns the root of PMD's tree, an ApexFile
// node. The file name is used in error messages only.
func Parse(source, fileName string) (*Node, error) {
	return ParseWithOptions(source, fileName, ParseOptions{})
}

// ParseWithOptions is Parse with options.
func ParseWithOptions(source, fileName string, opts ParseOptions) (*Node, error) {
	marker := opts.SuppressMarker
	if marker == "" {
		marker = DefaultSuppressMarker
	}
	text := normalizeText(source)
	res, err := summit.ParseAndTranslate(fileName, text)
	if err != nil {
		return nil, err
	}
	doc := newDocument(text)
	b := &treeBuilder{doc: doc, comments: newCommentBuilder(res.Tokens, marker)}
	root, err := b.buildTree(res.CompilationUnit)
	if err != nil {
		return nil, err
	}
	if b.comments.err != nil {
		return nil, b.comments.err
	}
	var posErr error
	root.Walk(func(n *Node) bool {
		for i, c := range n.Children {
			c.index = i
		}
		r, err := n.textRegionOf()
		if err != nil {
			posErr = err
			return false
		}
		n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn = doc.location(r)
		return true
	})
	if posErr != nil {
		return nil, posErr
	}
	computeAttributes(root)
	root.suppressions = b.comments.suppressionComments
	root.doc = doc
	return root, nil
}

// SuppressionComments returns the suppression comments of the file. It is
// only set on the root.
func (n *Node) SuppressionComments() []SuppressionComment { return n.suppressions }
