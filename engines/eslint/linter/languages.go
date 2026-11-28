package linter

// The CSS language of @eslint/css 0.9.0 (CSSLanguage, CSSSourceCode) and
// the HTML files that ESLint's JavaScript language parses with
// @html-eslint/parser 0.34.0, as Salesforce Code Analyzer's SLDS
// configuration elements set them up.

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/esquery"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/eshtml"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Language is the language of a file.
type Language int

const (
	// LanguageJavaScript is ESLint's JavaScript language with skyfire's
	// ESTree parser.
	LanguageJavaScript Language = iota
	// LanguageCSS is @eslint/css's CSS language (language "css/css") with
	// tolerant parsing.
	LanguageCSS
	// LanguageHTML is ESLint's JavaScript language with
	// @html-eslint/parser.
	LanguageHTML
)

// CSSComments returns the comments of a CSS file, as
// context.sourceCode.comments of @eslint/css.
func (sc *SourceCode) CSSComments() []*csstree.Comment { return sc.cssComments }

// CSSParent returns the parent of a node of a CSS file, as
// sourceCode.getParent of @eslint/css, or nil for the StyleSheet.
func (sc *SourceCode) CSSParent(n csstree.Node) csstree.Node { return sc.cssParents[n] }

// CSSAncestors returns the ancestors of a node of a CSS file from the root
// to its parent, as sourceCode.getAncestors.
func (sc *SourceCode) CSSAncestors(n csstree.Node) []csstree.Node {
	var result []csstree.Node
	for p := sc.cssParents[n]; p != nil; p = sc.cssParents[p] {
		result = append([]csstree.Node{p}, result...)
	}
	return result
}

// CSSText returns the text of a node of a CSS file, as sourceCode.getText:
// the text between the offsets of its location.
func (sc *SourceCode) CSSText(n csstree.Node) string {
	loc := n.GetLoc()
	if loc == nil {
		return ""
	}
	return sc.Slice(loc.Start.Offset, loc.End.Offset)
}

// CSSRange returns the range of a node of a CSS file, as
// sourceCode.getRange of @eslint/css: the offsets of its location.
func CSSRange(n csstree.Node) ast.Range {
	loc := n.GetLoc()
	if loc == nil {
		return ast.Range{}
	}
	return ast.Range{loc.Start.Offset, loc.End.Offset}
}

// CSSReportLoc returns the ReportLoc of a CSSTree location. CSSTree's
// columns start at 1, as @eslint/css's columnStart says; ReportLoc columns
// start at 0, as those of the JavaScript language, and reports add 1.
func CSSReportLoc(loc csstree.Loc) *ReportLoc {
	end := ast.Position{Line: loc.End.Line, Column: loc.End.Column - 1}
	return &ReportLoc{Start: ast.Position{Line: loc.Start.Line, Column: loc.Start.Column - 1}, End: &end}
}

// HTMLRange returns the range of a node of an HTML file.
func HTMLRange(n eshtml.Node) ast.Range {
	r := n.GetRange()
	return ast.Range{r[0], r[1]}
}

// HTMLReportLoc returns the ReportLoc of a location of an HTML file.
func HTMLReportLoc(loc eshtml.SourceLocation) *ReportLoc {
	end := ast.Position{Line: loc.End.Line, Column: loc.End.Column}
	return &ReportLoc{Start: ast.Position{Line: loc.Start.Line, Column: loc.Start.Column}, End: &end}
}

// newCSSSourceCode is the CSSSourceCode of @eslint/css for a parsed style
// sheet. Its comments are the directive comments; their columns are made
// 0-based, as the linter counts columns for the JavaScript language.
func newCSSSourceCode(text string, hasBOM bool, sheet *csstree.StyleSheet, comments []*csstree.Comment) *SourceCode {
	tokens := []*Token{}
	commentTokens := make([]*Token, len(comments))
	for i, c := range comments {
		loc := c.GetLoc()
		commentTokens[i] = &Token{
			Type:  "Block",
			Value: c.Value,
			Range: ast.Range{loc.Start.Offset, loc.End.Offset},
			Loc: ast.SourceLocation{
				Start: ast.Position{Line: loc.Start.Line, Column: loc.Start.Column - 1},
				End:   ast.Position{Line: loc.End.Line, Column: loc.End.Column - 1},
			},
		}
	}
	sc := &SourceCode{
		TokenStore:     NewTokenStore(tokens, commentTokens),
		Text:           text,
		HasBOM:         hasBOM,
		VisitorKeys:    csstree.VisitorKeys,
		ParserServices: map[string]any{},
		Language:       LanguageCSS,
		CSS:            sheet,
		tokens:         tokens,
		comments:       commentTokens,
		index:          newTextIndex(text),
		cssComments:    comments,
		cssParents:     map[csstree.Node]csstree.Node{},
	}
	sc.TokensAndComments = commentTokens
	sc.Lines, sc.LineStartIndices = splitLines(text)
	var steps []Step
	var visit func(n, parent csstree.Node)
	visit = func(n, parent csstree.Node) {
		if parent != nil {
			sc.cssParents[n] = parent
		}
		steps = append(steps, Step{Kind: StepVisit, Target: n, Phase: PhaseEnter, Args: []any{n, parent}})
		n.EachChild(func(c csstree.Node) { visit(c, n) })
		steps = append(steps, Step{Kind: StepVisit, Target: n, Phase: PhaseExit, Args: []any{n, parent}})
	}
	visit(sheet, nil)
	sc.steps = steps
	return sc
}

// newHTMLSourceCode is the JavaScript language's SourceCode for the tree of
// @html-eslint/parser: its tokens and its CommentContent comments.
func newHTMLSourceCode(text string, hasBOM bool, program *eshtml.Program) *SourceCode {
	tokens := make([]*Token, len(program.Tokens))
	for i, t := range program.Tokens {
		tokens[i] = &Token{Type: t.Type, Value: t.Value, Range: ast.Range{t.Range[0], t.Range[1]}, Loc: htmlLoc(t.Loc)}
	}
	comments := make([]*Token, len(program.Comments))
	for i, c := range program.Comments {
		comments[i] = &Token{Type: c.Type, Value: c.Value, Range: ast.Range{c.Range[0], c.Range[1]}, Loc: htmlLoc(c.Loc)}
	}
	sc := &SourceCode{
		TokenStore:     NewTokenStore(tokens, comments),
		Text:           text,
		HasBOM:         hasBOM,
		VisitorKeys:    eshtml.VisitorKeys,
		ParserServices: map[string]any{},
		Language:       LanguageHTML,
		HTML:           program,
		tokens:         tokens,
		comments:       comments,
		index:          newTextIndex(text),
	}
	sc.TokensAndComments = sortedMerge(tokens, comments)
	sc.Lines, sc.LineStartIndices = splitLines(text)
	var steps []Step
	var visit func(n eshtml.Node)
	visit = func(n eshtml.Node) {
		steps = append(steps, Step{Kind: StepVisit, Target: n, Phase: PhaseEnter})
		n.EachChild(visit)
		steps = append(steps, Step{Kind: StepVisit, Target: n, Phase: PhaseExit})
	}
	visit(program)
	sc.steps = steps
	return sc
}

func htmlLoc(loc eshtml.SourceLocation) ast.SourceLocation {
	return ast.SourceLocation{
		Start: ast.Position{Line: loc.Start.Line, Column: loc.Start.Column},
		End:   ast.Position{Line: loc.End.Line, Column: loc.End.Column},
	}
}

// esqueryOptions are the options of selector matching for the file's
// language.
func (sc *SourceCode) esqueryOptions() *esquery.Options {
	switch sc.Language {
	case LanguageCSS:
		return &esquery.Options{VisitorKeys: csstree.VisitorKeys, Property: cssProperty, NodeList: cssNodeList}
	case LanguageHTML:
		return &esquery.Options{VisitorKeys: eshtml.VisitorKeys, Property: htmlProperty, NodeList: htmlNodeList, MatchClass: MatchesSelectorClass}
	}
	return &esquery.Options{VisitorKeys: sc.VisitorKeys, MatchClass: MatchesSelectorClass, Property: sc.Property}
}

func cssProperty(value any, key string) any {
	n, ok := value.(csstree.Node)
	if !ok {
		return esquery.Property(value, key)
	}
	if key == "type" {
		return n.Type()
	}
	v, ok := n.Prop(key)
	if !ok {
		return jsvalue.Undefined
	}
	if v == nil {
		return nil
	}
	return v
}

func cssNodeList(value any) ([]esquery.Node, bool) {
	list, ok := value.([]csstree.Node)
	if !ok {
		return nil, false
	}
	nodes := make([]esquery.Node, len(list))
	for i, n := range list {
		nodes[i] = n
	}
	return nodes, true
}

func htmlProperty(value any, key string) any {
	n, ok := value.(eshtml.Node)
	if !ok {
		return esquery.Property(value, key)
	}
	switch key {
	case "type":
		return n.Type()
	case "parent":
		if p := n.GetParent(); p != nil {
			return p
		}
		return jsvalue.Undefined
	}
	v, ok := n.Prop(key)
	if !ok {
		return jsvalue.Undefined
	}
	if v == nil {
		return nil
	}
	return v
}

func htmlNodeList(value any) ([]esquery.Node, bool) {
	list, ok := value.([]eshtml.Node)
	if !ok {
		return nil, false
	}
	nodes := make([]esquery.Node, len(list))
	for i, n := range list {
		nodes[i] = n
	}
	return nodes, true
}

// startLine returns the line at which a node starts, for the "Occurred
// while linting" line of rule errors.
func startLine(n esquery.Node) int {
	switch x := n.(type) {
	case ast.Node:
		return x.GetLoc().Start.Line
	case csstree.Node:
		if loc := x.GetLoc(); loc != nil {
			return loc.Start.Line
		}
	case eshtml.Node:
		return x.GetLoc().Start.Line
	}
	return 0
}

// cssDirectiveLabel reports whether a directive label is one that
// @eslint/css's CSSSourceCode reads (INLINE_CONFIG): the eslint labels,
// without eslint-env, exported and global.
func cssDirectiveLabel(label string) bool {
	return strings.HasPrefix(label, "eslint") && label != "eslint-env"
}
