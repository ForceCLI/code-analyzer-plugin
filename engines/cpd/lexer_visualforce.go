package cpd

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/vf"

// visualforceLexer is VfCpdLexer: the tokens of the token manager of PMD's
// Visualforce grammar (Vf.jjt), after Java's unicode escapes are
// translated, from the pmd engine's port of that token manager
// (engines/pmd/vf). The content of a script gets the tokens of the parse
// (upstream bug 9); with quirks, VfCpdLexer's.
type visualforceLexer struct{}

func (visualforceLexer) tokenize(doc *document, f *tokenFactory) error {
	return vf.CPDTokens(doc.text, f.recordToken, quirks)
}
