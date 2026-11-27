package apex

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"
)

// SuppressionComment is a line comment that starts with the suppression
// marker (NOPMD by default). PMD suppresses violations reported on its line.
type SuppressionComment struct {
	Line    int
	Column  int
	Message string
}

// DefaultSuppressMarker is PMD's default suppression marker.
const DefaultSuppressMarker = "NOPMD"

// commentToken is a comment token with the surrounding whitespace that
// apexfmt's lexer includes removed. start and stop are code point indices,
// as ANTLR token indices are.
type commentToken struct {
	tokenType int
	text      string
	start     int
	stop      int
	line      int
	column    int
}

type docToken struct {
	token       commentToken
	nearestNode *Node
}

// commentBuilder mirrors PMD's ApexCommentBuilder.
type commentBuilder struct {
	suppressionComments []SuppressionComment
	allCommentStarts    []int
	docTokens           []*docToken
	err                 error
}

func isCommentWhitespace(r rune) bool {
	switch r {
	case ' ', '\t', '\r', '\n', '\f':
		return true
	}
	return false
}

// trimCommentToken removes the whitespace apexfmt's lexer adds around
// comments. apex-parser's comment tokens start at "//" or "/*" and end at the
// end of the comment.
func trimCommentToken(tok antlr.Token) commentToken {
	text := tok.GetText()
	trimmedLeft := strings.TrimLeftFunc(text, isCommentWhitespace)
	lead := text[:len(text)-len(trimmedLeft)]
	trimmed := strings.TrimRightFunc(trimmedLeft, isCommentWhitespace)
	leadRunes := utf8.RuneCountInString(lead)
	line, column := tok.GetLine(), tok.GetColumn()
	for _, r := range lead {
		if r == '\n' {
			line++
			column = 0
		} else {
			column++
		}
	}
	start := tok.GetStart() + leadRunes
	return commentToken{
		tokenType: tok.GetTokenType(),
		text:      trimmed,
		start:     start,
		stop:      start + utf8.RuneCountInString(trimmed) - 1,
		line:      line,
		column:    column,
	}
}

func newCommentBuilder(tokens *antlr.CommonTokenStream, suppressMarker string) *commentBuilder {
	b := &commentBuilder{}
	all := tokens.GetAllTokens()
	for i := 0; i < len(all); i++ {
		tok := all[i]
		if tok.GetChannel() != parser.ApexLexerCOMMENT_CHANNEL {
			continue
		}
		ct := trimCommentToken(tok)
		if ct.text == "/**/" {
			if merged, last, ok := mergeEmptyDocComment(all, i, ct); ok {
				ct, i = merged, last
			}
		}
		b.allCommentStarts = append(b.allCommentStarts, ct.start)
		if isDocComment(ct) {
			b.docTokens = append(b.docTokens, &docToken{token: ct})
		}
		if suppressMarker != "" && ct.tokenType == parser.ApexLexerLINE_COMMENT {
			trimmed := javaTrim(ct.text[2:])
			if strings.HasPrefix(trimmed, suppressMarker) {
				b.suppressionComments = append(b.suppressionComments, SuppressionComment{
					Line:    ct.line,
					Column:  ct.column + 1,
					Message: javaTrim(trimmed[len(suppressMarker):]),
				})
			}
		}
	}
	return b
}

// mergeEmptyDocComment handles "/**/". apex-parser's DOC_COMMENT rule
// ('/**' .*? '*/') does not end at the "*/" of "/**/" and so matches up to
// the next "*/", which is longer than the COMMENT match and wins. When that
// next "*/" ends a later comment and only whitespace and comments come in
// between, the tokens are merged into one doc comment. Otherwise apex-parser
// would lex code as part of the comment, which is not reproduced.
func mergeEmptyDocComment(all []antlr.Token, i int, first commentToken) (commentToken, int, bool) {
	// The first token's trailing whitespace is part of the merged comment.
	text := strings.TrimLeftFunc(all[i].GetText(), isCommentWhitespace)
	for j := i + 1; j < len(all); j++ {
		tok := all[j]
		if tok.GetTokenType() == antlr.TokenEOF {
			return first, i, false
		}
		switch tok.GetChannel() {
		case parser.ApexLexerWHITESPACE_CHANNEL:
			text += tok.GetText()
			continue
		case parser.ApexLexerCOMMENT_CHANNEL:
		default:
			return first, i, false
		}
		raw := tok.GetText()
		if k := strings.Index(raw, "*/"); k >= 0 {
			end := k + 2
			if strings.TrimRightFunc(raw[end:], isCommentWhitespace) != "" {
				return first, i, false
			}
			text += raw[:end]
			merged := first
			merged.tokenType = parser.ApexLexerDOC_COMMENT
			merged.text = text
			merged.stop = merged.start + utf8.RuneCountInString(text) - 1
			return merged, j, true
		}
		text += raw
	}
	return first, i, false
}

// isDocComment reports whether apex-parser's lexer would produce a
// DOC_COMMENT token ('/**' .*? '*/'). apexfmt's lexer produces DOC_COMMENT
// only when a line break follows "/**", and COMMENT otherwise.
func isDocComment(ct commentToken) bool {
	switch ct.tokenType {
	case parser.ApexLexerDOC_COMMENT:
		return true
	case parser.ApexLexerCOMMENT:
		return strings.HasPrefix(ct.text, "/**") && len(ct.text) >= 5
	}
	return false
}

// javaTrim mirrors String.trim, which removes characters up to U+0020.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// containsComments mirrors ApexCommentBuilder.containsComments: whether a
// comment starts inside the node.
func (b *commentBuilder) containsComments(n *Node) bool {
	if !n.RealLoc() {
		return false
	}
	region, err := n.textRegionOf()
	if err != nil {
		b.err = err
		return false
	}
	i := sort.SearchInts(b.allCommentStarts, region.start)
	if i < len(b.allCommentStarts) && b.allCommentStarts[i] == region.start {
		return false
	}
	if i < len(b.allCommentStarts) {
		c := b.allCommentStarts[i]
		return region.start < c && region.end >= c
	}
	return false
}

// buildFormalComment mirrors ApexCommentBuilder.buildFormalComment: it
// remembers, for each doc comment before the node, the node that starts
// nearest after the comment.
func (b *commentBuilder) buildFormalComment(n *Node) {
	if !n.RealLoc() {
		return
	}
	region, err := n.textRegionOf()
	if err != nil {
		b.err = err
		return
	}
	for _, d := range b.docTokens {
		if d.token.start > region.start {
			break
		}
		if d.nearestNode == nil {
			d.nearestNode = n
			continue
		}
		nearest, _ := d.nearestNode.textRegionOf()
		if region.compare(nearest) < 0 {
			d.nearestNode = n
		}
	}
}

// addFormalComments mirrors ApexCommentBuilder.addFormalComments.
func (b *commentBuilder) addFormalComments(doc *document) {
	for _, d := range b.docTokens {
		if d.nearestNode == nil {
			continue
		}
		c := &Node{Kind: "FormalComment", wrap: wrapFormalComment, commentText: d.token.text}
		c.region = textRegion{d.token.start, d.token.stop + 1}
		c.hasRegion = true
		d.nearestNode.insertChild(c, 0)
	}
}
