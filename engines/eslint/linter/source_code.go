package linter

import (
	"fmt"
	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/eshtml"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// SourceCode is a port of ESLint's SourceCode for JavaScript
// (languages/js/source-code/source-code.js): the text, lines, tokens,
// comments and syntax tree of a file, with the queries rules use.
type SourceCode struct {
	*TokenStore

	// Text is the text of the file without a byte order mark.
	Text string
	// HasBOM reports whether the file starts with a byte order mark.
	HasBOM bool
	// AST is the syntax tree.
	AST *ast.Program
	// Lines are the lines of the text, split at \r\n, \r, \n, U+2028 and
	// U+2029, without the line breaks.
	Lines []string
	// LineStartIndices are the UTF-16 offsets at which the lines start.
	LineStartIndices []int
	// TokensAndComments are the tokens and comments in source order.
	TokensAndComments []*Token
	// VisitorKeys gives, for each node type, the properties that hold
	// child nodes.
	VisitorKeys map[string][]string
	// ParserServices are the services of the parser: empty for skyfire,
	// with the typeinfo package's services (key "typeinfo") for a
	// TypeScript file that a rule requiring type information lints.
	ParserServices map[string]any
	// Flavor is the ESTree flavor of the tree, which decides which
	// properties selectors see.
	Flavor ast.Flavor
	// Language is the language of the file. For CSS, AST is nil and CSS
	// holds the tree; for HTML, AST is nil and HTML holds the tree.
	Language Language
	CSS      *csstree.StyleSheet
	HTML     *eshtml.Program

	cssComments []*csstree.Comment
	cssParents  map[csstree.Node]csstree.Node

	tokens       []*Token
	comments     []*Token
	index        *textIndex
	scopeManager *scope.ScopeManager
	stepsFunc    func(*ast.Program) []Step
	steps        []Step

	configNodes     []*Token
	configNodesDone bool
	disable         *disableDirectivesResult
	configGlobals   []scope.Global
	inlineGlobals   map[string]*inlineGlobal
	inlineGlobalIDs []string
	exported        []string

	memoMu sync.Mutex
	memo   map[any]any
}

// Memo returns the value compute returns for key, for values derived from
// the whole file that several rules or nodes need. compute runs without a
// lock held, so it may call Memo; when two calls compute the same key at
// once, both return the value stored first.
func (s *SourceCode) Memo(key any, compute func() any) any {
	s.memoMu.Lock()
	v, ok := s.memo[key]
	s.memoMu.Unlock()
	if ok {
		return v
	}
	v = compute()
	s.memoMu.Lock()
	defer s.memoMu.Unlock()
	if stored, ok := s.memo[key]; ok {
		return stored
	}
	if s.memo == nil {
		s.memo = map[any]any{}
	}
	s.memo[key] = v
	return v
}

// SourceCodeOptions are the optional parts of a SourceCode.
type SourceCodeOptions struct {
	// HasBOM reports that the text had a byte order mark that was removed.
	HasBOM bool
	// ScopeManager is the scope analysis of the tree, or nil.
	ScopeManager *scope.ScopeManager
	// VisitorKeys defaults to ast.TSESTreeVisitorKeys.
	VisitorKeys map[string][]string
	// Steps returns the traversal steps of the tree, with code path
	// events. When nil, Traverse uses CodePathSteps.
	Steps func(*ast.Program) []Step
	// Flavor is the ESTree flavor of the tree.
	Flavor ast.Flavor
}

var shebangPattern = regexp.MustCompile(`^#!([^\r\n]+)`)

// NewSourceCode creates the SourceCode of a text and its syntax tree. A
// byte order mark at the start of text is removed, as ESLint does.
func NewSourceCode(text string, program *ast.Program, opts SourceCodeOptions) *SourceCode {
	hasBOM := opts.HasBOM
	if strings.HasPrefix(text, "\uFEFF") {
		text = text[len("\uFEFF"):]
		hasBOM = true
	}
	// The tokens are those of the tree, as in ESLint, where the token store
	// holds the objects of ast.tokens; a copy would take about 100 bytes
	// per token, 170 MB for a minified bundle of 4.5 MB.
	tokens := make([]*Token, len(program.Tokens))
	for i := range program.Tokens {
		tokens[i] = (*Token)(&program.Tokens[i])
	}
	comments := make([]*Token, len(program.Comments))
	for i, c := range program.Comments {
		comments[i] = &Token{Type: c.Type, Value: c.Value, Range: c.Range, Loc: c.Loc}
	}
	// The parser sees a shebang as a line comment; SourceCode gives it the
	// type "Shebang".
	if m := shebangPattern.FindStringSubmatch(text); m != nil && len(comments) > 0 && comments[0].Value == m[1] {
		comments[0].Type = "Shebang"
	}
	visitorKeys := opts.VisitorKeys
	if visitorKeys == nil {
		visitorKeys = VisitorKeysFor(opts.Flavor)
	}
	sc := &SourceCode{
		TokenStore:     NewTokenStore(tokens, comments),
		Text:           text,
		HasBOM:         hasBOM,
		AST:            program,
		VisitorKeys:    visitorKeys,
		ParserServices: map[string]any{},
		Flavor:         opts.Flavor,
		tokens:         tokens,
		comments:       comments,
		index:          newTextIndex(text),
		scopeManager:   opts.ScopeManager,
		stepsFunc:      opts.Steps,
	}
	sc.TokensAndComments = sortedMerge(tokens, comments)
	sc.Lines, sc.LineStartIndices = splitLines(text)
	return sc
}

func sortedMerge(tokens, comments []*Token) []*Token {
	result := make([]*Token, 0, len(tokens)+len(comments))
	ti, ci := 0, 0
	for ti < len(tokens) || ci < len(comments) {
		if ci >= len(comments) || (ti < len(tokens) && tokens[ti].Range[0] < comments[ci].Range[0]) {
			result = append(result, tokens[ti])
			ti++
		} else {
			result = append(result, comments[ci])
			ci++
		}
	}
	return result
}

// IsLineBreak reports whether r is a line terminator: \n, \r, U+2028 or
// U+2029.
func IsLineBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

// splitLines splits text at the matches of /\r\n|[\r\n  ]/ and
// returns the lines and the UTF-16 offsets at which they start.
func splitLines(text string) ([]string, []int) {
	var lines []string
	starts := []int{0}
	lineStart, unit := 0, 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if IsLineBreak(r) {
			breakLen, breakUnits := size, 1
			if r == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				breakLen, breakUnits = 2, 2
			}
			lines = append(lines, text[lineStart:i])
			i += breakLen
			unit += breakUnits
			lineStart = i
			starts = append(starts, unit)
			continue
		}
		if r >= 0x10000 {
			unit += 2
		} else {
			unit++
		}
		i += size
	}
	lines = append(lines, text[lineStart:])
	return lines, starts
}

// SplitLines splits text into lines as SourceCode.splitLines does.
func SplitLines(text string) []string {
	lines, _ := splitLines(text)
	return lines
}

// Tokens returns the tokens of the file (ast.tokens), without comments.
func (sc *SourceCode) Tokens() []*Token { return sc.tokens }

// Slice returns text.slice(start, end) for UTF-16 offsets.
func (sc *SourceCode) Slice(start, end int) string {
	return sc.index.slice(start, end)
}

// Length returns the length of the text in UTF-16 code units.
func (sc *SourceCode) Length() int { return sc.index.length }

// GetText returns the text of node, or the whole text when node is nil.
// padding gives the number of characters to include before and after it,
// as getText(node, beforeCount, afterCount).
func (sc *SourceCode) GetText(node Ranged, padding ...int) string {
	if node == nil || isNilValue(node) {
		return sc.Text
	}
	before, after := 0, 0
	if len(padding) > 0 {
		before = padding[0]
	}
	if len(padding) > 1 {
		after = padding[1]
	}
	r := node.GetRange()
	return sc.index.slice(max(r[0]-before, 0), r[1]+after)
}

// GetLines returns the lines of the text.
func (sc *SourceCode) GetLines() []string { return sc.Lines }

// GetAllComments returns every comment of the file.
func (sc *SourceCode) GetAllComments() []*Token { return sc.comments }

// GetLoc returns the location of a node or token.
func (sc *SourceCode) GetLoc(nodeOrToken Locatable) ast.SourceLocation { return nodeOrToken.GetLoc() }

// GetRange returns the range of a node or token.
func (sc *SourceCode) GetRange(nodeOrToken Ranged) ast.Range { return nodeOrToken.GetRange() }

// GetAncestors returns the ancestors of node, from the root to the parent.
func (sc *SourceCode) GetAncestors(node ast.Node) []ast.Node {
	if node == nil {
		panic(TypeError("Missing required argument: node."))
	}
	var ancestors []ast.Node
	for a := node.GetParent(); a != nil; a = a.GetParent() {
		ancestors = append(ancestors, a)
	}
	for i, j := 0, len(ancestors)-1; i < j; i, j = i+1, j-1 {
		ancestors[i], ancestors[j] = ancestors[j], ancestors[i]
	}
	return ancestors
}

// GetNodeByRangeIndex returns the deepest node that contains the UTF-16
// offset index, or nil.
func (sc *SourceCode) GetNodeByRangeIndex(index int) ast.Node {
	var result ast.Node
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		r := n.GetRange()
		if r[0] <= index && index < r[1] {
			result = n
		} else {
			return false
		}
		stop := false
		n.EachChild(func(c ast.Node) {
			if !stop && visit(c) {
				stop = true
			}
		})
		return stop || n == result
	}
	visit(sc.AST)
	return result
}

func nodesOrTokensOverlap(first, second Ranged) bool {
	a, b := first.GetRange(), second.GetRange()
	return (a[0] <= b[0] && a[1] >= b[0]) || (b[0] <= a[0] && b[1] >= a[0])
}

func (sc *SourceCode) isSpaceBetween(first, second Ranged, checkInsideOfJSXText bool) bool {
	if nodesOrTokensOverlap(first, second) {
		return false
	}
	starting, ending := first, second
	if first.GetRange()[1] > second.GetRange()[0] {
		starting, ending = second, first
	}
	var firstToken, finalToken Ranged = starting, ending
	if t := sc.GetLastToken(starting); t != nil {
		firstToken = t
	}
	if t := sc.GetFirstToken(ending); t != nil {
		finalToken = t
	}
	current := firstToken
	for current != finalToken {
		next := sc.GetTokenAfter(current, IncludeComments())
		if current.GetRange()[1] != next.Range[0] ||
			// A JSXText token that contains whitespace is whitespace
			// between tokens.
			(checkInsideOfJSXText && Ranged(next) != finalToken && next.Type == "JSXText" && strings.IndexFunc(next.Value, isJSWhitespace) >= 0) {
			return true
		}
		current = next
	}
	return false
}

func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// IsSpaceBetween reports whether there is white space between two nodes
// or tokens that do not overlap. Comments between them count as non-space.
func (sc *SourceCode) IsSpaceBetween(first, second Ranged) bool {
	return sc.isSpaceBetween(first, second, false)
}

// IsSpaceBetweenTokens is IsSpaceBetween that also treats white space
// inside JSXText as space.
func (sc *SourceCode) IsSpaceBetweenTokens(first, second Ranged) bool {
	return sc.isSpaceBetween(first, second, true)
}

// GetLocFromIndex converts a UTF-16 offset to a line (1-based) and column
// (0-based) location. It panics with ESLint's errors for offsets outside
// the text.
func (sc *SourceCode) GetLocFromIndex(index int) ast.Position {
	if index < 0 || index > sc.index.length {
		panic(RangeError(fmt.Sprintf("Index out of range (requested index %d, but source text has length %d).", index, sc.index.length)))
	}
	if index == sc.index.length {
		last := sc.Lines[len(sc.Lines)-1]
		return ast.Position{Line: len(sc.Lines), Column: utf16Len(last)}
	}
	lineNumber := len(sc.LineStartIndices)
	if index < sc.LineStartIndices[len(sc.LineStartIndices)-1] {
		lineNumber = findLineNumber(sc.LineStartIndices, index)
	}
	return ast.Position{Line: lineNumber, Column: index - sc.LineStartIndices[lineNumber-1]}
}

func findLineNumber(lineStartIndices []int, target int) int {
	low, high := 0, len(lineStartIndices)
	for low < high {
		mid := (low + high) / 2
		if target < lineStartIndices[mid] {
			high = mid
		} else {
			low = mid + 1
		}
	}
	return low
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// GetIndexFromLoc converts a line (1-based) and column (0-based) location
// to a UTF-16 offset. It panics with ESLint's errors for locations outside
// the text.
func (sc *SourceCode) GetIndexFromLoc(loc ast.Position) int {
	if loc.Line <= 0 {
		panic(RangeError(fmt.Sprintf("Line number out of range (line %d requested). Line numbers should be 1-based.", loc.Line)))
	}
	if loc.Line > len(sc.LineStartIndices) {
		panic(RangeError(fmt.Sprintf("Line number out of range (line %d requested, but only %d lines present).", loc.Line, len(sc.LineStartIndices))))
	}
	if loc.Column < 0 {
		panic(RangeError(fmt.Sprintf("Invalid column number (column %d requested).", loc.Column)))
	}
	lineStart := sc.LineStartIndices[loc.Line-1]
	lineEnd := sc.index.length
	if loc.Line < len(sc.LineStartIndices) {
		lineEnd = sc.LineStartIndices[loc.Line]
	}
	position := lineStart + loc.Column
	if (loc.Line == len(sc.LineStartIndices) && position > lineEnd) || (loc.Line < len(sc.LineStartIndices) && position >= lineEnd) {
		panic(RangeError(fmt.Sprintf("Column number out of range (column %d requested, but the length of line %d is %d).", loc.Column, loc.Line, lineEnd-lineStart)))
	}
	return position
}

func looksLikeExport(n ast.Node) bool {
	switch n.Type() {
	case "ExportDefaultDeclaration", "ExportNamedDeclaration", "ExportAllDeclaration", "ExportSpecifier":
		return true
	}
	return false
}

// GetJSDocComment returns the JSDoc comment of a function or class node,
// or nil. ESLint deprecates it but rules still call it.
func (sc *SourceCode) GetJSDocComment(node ast.Node) *Token {
	find := func(n ast.Node) *Token {
		before := sc.GetTokenBefore(n, IncludeComments())
		if before != nil && before.IsComment() && before.Type == "Block" && strings.HasPrefix(before.Value, "*") &&
			n.GetLoc().Start.Line-before.Loc.End.Line <= 1 {
			return before
		}
		return nil
	}
	parent := node.GetParent()
	switch node.Type() {
	case "ClassDeclaration", "FunctionDeclaration":
		if parent != nil && looksLikeExport(parent) {
			return find(parent)
		}
		return find(node)
	case "ClassExpression":
		return find(parent.GetParent())
	case "ArrowFunctionExpression", "FunctionExpression":
		if parent.Type() != "CallExpression" && parent.Type() != "NewExpression" {
			for parent != nil && len(sc.GetCommentsBefore(parent)) == 0 &&
				!strings.Contains(parent.Type(), "Function") &&
				parent.Type() != "MethodDefinition" && parent.Type() != "Property" {
				parent = parent.GetParent()
			}
			if parent != nil && parent.Type() != "FunctionDeclaration" && parent.Type() != "Program" {
				return find(parent)
			}
		}
		return find(node)
	}
	return nil
}

// Traverse returns the steps of the traversal of the tree: an enter and an
// exit step for every node in visitor key order with the code path events
// of ESLint's code path analysis between them. It panics with the error of
// the analysis, which happens only for trees a parser does not produce.
func (sc *SourceCode) Traverse() []Step {
	if sc.steps != nil {
		return sc.steps
	}
	if sc.stepsFunc != nil {
		sc.steps = sc.stepsFunc(sc.AST)
		return sc.steps
	}
	steps, err := CodePathSteps(sc.AST, sc.VisitorKeys)
	if err != nil {
		panic(err)
	}
	sc.steps = steps
	return steps
}

// TypeError is a JavaScript TypeError that a rule throws; panicking with one
// fails the run as ESLint does.
type TypeError string

func (e TypeError) Error() string { return string(e) }

// RangeError is a JavaScript RangeError that a rule throws, such as the one
// JavaScript raises when a recursion exceeds the call stack.
type RangeError string

func (e RangeError) Error() string { return string(e) }

// SyntaxError is a JavaScript SyntaxError that a rule throws, such as the one
// new RegExp throws for an invalid pattern in a rule's options.
type SyntaxError string

func (e SyntaxError) Error() string { return string(e) }
