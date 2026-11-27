package linter

import (
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Token is a token or a comment, as ESLint's SourceCode gives them to
// rules. Comments have the type "Line", "Block" or "Shebang". Tokens and
// comments are compared by pointer, as rules compare them with ===.
type Token struct {
	Type  string
	Value string
	Range ast.Range
	Loc   ast.SourceLocation
	// Regex is set for RegularExpression tokens.
	Regex *ast.RegExpInfo
}

// GetRange returns the range of the token.
func (t *Token) GetRange() ast.Range { return t.Range }

// GetLoc returns the location of the token.
func (t *Token) GetLoc() ast.SourceLocation { return t.Loc }

// IsComment reports whether the token is a comment, as eslint-utils'
// isCommentToken does.
func (t *Token) IsComment() bool {
	return t != nil && (t.Type == "Line" || t.Type == "Block" || t.Type == "Shebang")
}

// Ranged is a node or a token.
type Ranged interface {
	GetRange() ast.Range
}

// Locatable is a node or a token: something with a range and a location.
type Locatable interface {
	GetRange() ast.Range
	GetLoc() ast.SourceLocation
}

// CursorOption is an option of the TokenStore methods. ESLint takes these
// as an options object ({includeComments, filter, skip, count}), a number
// (skip or count) or a filter function.
type CursorOption func(*cursorOptions)

type cursorOptions struct {
	includeComments bool
	filter          func(*Token) bool
	skip            int
	count           int
	countSet        bool
}

// IncludeComments makes a TokenStore method return comments as well as
// tokens.
func IncludeComments() CursorOption {
	return func(o *cursorOptions) { o.includeComments = true }
}

// Filter makes a TokenStore method return only the tokens f accepts.
func Filter(f func(*Token) bool) CursorOption {
	return func(o *cursorOptions) { o.filter = f }
}

// Skip makes a TokenStore method that returns one token skip n tokens.
func Skip(n int) CursorOption {
	return func(o *cursorOptions) { o.skip = n }
}

// Count makes a TokenStore method that returns tokens return at most n.
func Count(n int) CursorOption {
	return func(o *cursorOptions) { o.count, o.countSet = n, true }
}

func applyOptions(opts []CursorOption) cursorOptions {
	var o cursorOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// TokenStore is a port of ESLint's token store
// (languages/js/source-code/token-store): queries over the tokens and
// comments of a file by range.
type TokenStore struct {
	tokens   []*Token
	comments []*Token
	indexMap map[int]int
}

// NewTokenStore creates a token store. Tokens and comments are sorted by
// range.
func NewTokenStore(tokens, comments []*Token) *TokenStore {
	return &TokenStore{tokens: tokens, comments: comments, indexMap: createIndexMap(tokens, comments)}
}

// createIndexMap maps the first and the last offset of every token to its
// index, and those of every comment to the index of the token after it.
func createIndexMap(tokens, comments []*Token) map[int]int {
	m := make(map[int]int, 2*(len(tokens)+len(comments)))
	tokenIndex, commentIndex := 0, 0
	const maxInt = int(^uint(0) >> 1)
	for tokenIndex < len(tokens) || commentIndex < len(comments) {
		nextStart := maxInt
		if commentIndex < len(comments) {
			nextStart = comments[commentIndex].Range[0]
		}
		for tokenIndex < len(tokens) && tokens[tokenIndex].Range[0] < nextStart {
			r := tokens[tokenIndex].Range
			m[r[0]] = tokenIndex
			m[r[1]-1] = tokenIndex
			tokenIndex++
		}
		nextStart = maxInt
		if tokenIndex < len(tokens) {
			nextStart = tokens[tokenIndex].Range[0]
		}
		for commentIndex < len(comments) && comments[commentIndex].Range[0] < nextStart {
			r := comments[commentIndex].Range
			m[r[0]] = tokenIndex
			m[r[1]-1] = tokenIndex
			commentIndex++
		}
	}
	return m
}

// search returns the index of the first token that starts at or after
// location.
func search(tokens []*Token, location int) int {
	for minIndex, maxIndex := 0, len(tokens)-1; minIndex <= maxIndex; {
		index := (minIndex + maxIndex) / 2
		if location <= tokens[index].Range[0] {
			if index == minIndex {
				return index
			}
			maxIndex = index
		} else {
			minIndex = index + 1
		}
	}
	return len(tokens)
}

// getFirstIndex returns the index of the first token at or after startLoc.
func getFirstIndex(tokens []*Token, indexMap map[int]int, startLoc int) int {
	if index, ok := indexMap[startLoc]; ok {
		return index
	}
	if index, ok := indexMap[startLoc-1]; ok {
		if index >= len(tokens) {
			return len(tokens)
		}
		// startLoc is in the middle of the token or comment at index.
		if tokens[index].Range[0] >= startLoc {
			return index
		}
		return index + 1
	}
	return 0
}

// getLastIndex returns the index of the last token before endLoc.
func getLastIndex(tokens []*Token, indexMap map[int]int, endLoc int) int {
	if index, ok := indexMap[endLoc]; ok {
		return index - 1
	}
	if index, ok := indexMap[endLoc-1]; ok {
		if index >= len(tokens) {
			return len(tokens) - 1
		}
		if tokens[index].Range[1] > endLoc {
			return index - 1
		}
		return index
	}
	return len(tokens) - 1
}

type cursor interface {
	moveNext() bool
	cur() *Token
}

func getOneToken(c cursor) *Token {
	if c.moveNext() {
		return c.cur()
	}
	return nil
}

func getAllTokens(c cursor) []*Token {
	tokens := []*Token{}
	for c.moveNext() {
		tokens = append(tokens, c.cur())
	}
	return tokens
}

type forwardTokenCursor struct {
	tokens   []*Token
	index    int
	indexEnd int
	current  *Token
}

func newForwardTokenCursor(tokens []*Token, indexMap map[int]int, startLoc, endLoc int) *forwardTokenCursor {
	return &forwardTokenCursor{tokens: tokens, index: getFirstIndex(tokens, indexMap, startLoc), indexEnd: getLastIndex(tokens, indexMap, endLoc)}
}

func (c *forwardTokenCursor) moveNext() bool {
	if c.index <= c.indexEnd {
		c.current = c.tokens[c.index]
		c.index++
		return true
	}
	return false
}

func (c *forwardTokenCursor) cur() *Token { return c.current }

type forwardTokenCommentCursor struct {
	tokens, comments         []*Token
	tokenIndex, commentIndex int
	border                   int
	current                  *Token
}

func (c *forwardTokenCommentCursor) moveNext() bool {
	var token, comment *Token
	if c.tokenIndex < len(c.tokens) {
		token = c.tokens[c.tokenIndex]
	}
	if c.commentIndex < len(c.comments) {
		comment = c.comments[c.commentIndex]
	}
	switch {
	case token != nil && (comment == nil || token.Range[0] < comment.Range[0]):
		c.current = token
		c.tokenIndex++
	case comment != nil:
		c.current = comment
		c.commentIndex++
	default:
		c.current = nil
	}
	return c.current != nil && (c.border == -1 || c.current.Range[1] <= c.border)
}

func (c *forwardTokenCommentCursor) cur() *Token { return c.current }

type backwardTokenCursor struct {
	tokens   []*Token
	index    int
	indexEnd int
	current  *Token
}

func (c *backwardTokenCursor) moveNext() bool {
	if c.index >= c.indexEnd {
		c.current = c.tokens[c.index]
		c.index--
		return true
	}
	return false
}

func (c *backwardTokenCursor) cur() *Token { return c.current }

type backwardTokenCommentCursor struct {
	tokens, comments         []*Token
	tokenIndex, commentIndex int
	border                   int
	current                  *Token
}

func (c *backwardTokenCommentCursor) moveNext() bool {
	var token, comment *Token
	if c.tokenIndex >= 0 {
		token = c.tokens[c.tokenIndex]
	}
	if c.commentIndex >= 0 {
		comment = c.comments[c.commentIndex]
	}
	switch {
	case token != nil && (comment == nil || token.Range[1] > comment.Range[1]):
		c.current = token
		c.tokenIndex--
	case comment != nil:
		c.current = comment
		c.commentIndex--
	default:
		c.current = nil
	}
	return c.current != nil && (c.border == -1 || c.current.Range[0] >= c.border)
}

func (c *backwardTokenCommentCursor) cur() *Token { return c.current }

type filterCursor struct {
	cursor
	predicate func(*Token) bool
}

func (c *filterCursor) moveNext() bool {
	for c.cursor.moveNext() {
		if c.predicate(c.cursor.cur()) {
			return true
		}
	}
	return false
}

type skipCursor struct {
	cursor
	count int
}

func (c *skipCursor) moveNext() bool {
	for c.count > 0 {
		c.count--
		if !c.cursor.moveNext() {
			return false
		}
	}
	return c.cursor.moveNext()
}

type limitCursor struct {
	cursor
	count int
}

func (c *limitCursor) moveNext() bool {
	if c.count > 0 {
		c.count--
		return c.cursor.moveNext()
	}
	return false
}

func (s *TokenStore) createBaseCursor(backward bool, startLoc, endLoc int, includeComments bool) cursor {
	switch {
	case !backward && !includeComments:
		return newForwardTokenCursor(s.tokens, s.indexMap, startLoc, endLoc)
	case !backward:
		return &forwardTokenCommentCursor{
			tokens: s.tokens, comments: s.comments,
			tokenIndex:   getFirstIndex(s.tokens, s.indexMap, startLoc),
			commentIndex: search(s.comments, startLoc),
			border:       endLoc,
		}
	case !includeComments:
		return &backwardTokenCursor{
			tokens:   s.tokens,
			index:    getLastIndex(s.tokens, s.indexMap, endLoc),
			indexEnd: getFirstIndex(s.tokens, s.indexMap, startLoc),
		}
	}
	return &backwardTokenCommentCursor{
		tokens: s.tokens, comments: s.comments,
		tokenIndex:   getLastIndex(s.tokens, s.indexMap, endLoc),
		commentIndex: search(s.comments, endLoc) - 1,
		border:       startLoc,
	}
}

func (s *TokenStore) createCursor(backward bool, startLoc, endLoc int, includeComments bool, filter func(*Token) bool, skip, count int) cursor {
	c := s.createBaseCursor(backward, startLoc, endLoc, includeComments)
	if filter != nil {
		c = &filterCursor{cursor: c, predicate: filter}
	}
	if skip >= 1 {
		c = &skipCursor{cursor: c, count: skip}
	}
	if count >= 0 {
		c = &limitCursor{cursor: c, count: count}
	}
	return c
}

func (s *TokenStore) cursorWithSkip(backward bool, startLoc, endLoc int, opts []CursorOption) cursor {
	o := applyOptions(opts)
	if o.skip < 0 {
		panic(assertionError("options.skip should be zero or a positive integer."))
	}
	return s.createCursor(backward, startLoc, endLoc, o.includeComments, o.filter, o.skip, -1)
}

func (s *TokenStore) cursorWithCount(backward bool, startLoc, endLoc int, opts []CursorOption) cursor {
	o := applyOptions(opts)
	if o.count < 0 {
		panic(assertionError("options.count should be zero or a positive integer."))
	}
	count := -1
	if o.countSet {
		count = o.count
	}
	return s.createCursor(backward, startLoc, endLoc, o.includeComments, o.filter, 0, count)
}

func (s *TokenStore) cursorWithPadding(startLoc, endLoc int, before, after int) cursor {
	c := newForwardTokenCursor(s.tokens, s.indexMap, startLoc, endLoc)
	c.index = max(0, c.index-before)
	c.indexEnd = min(len(s.tokens)-1, c.indexEnd+after)
	return c
}

func reverse(tokens []*Token) []*Token {
	for i, j := 0, len(tokens)-1; i < j; i, j = i+1, j-1 {
		tokens[i], tokens[j] = tokens[j], tokens[i]
	}
	return tokens
}

// GetTokenByRangeStart returns the token (or, with IncludeComments, the
// comment) that starts at offset, or nil.
func (s *TokenStore) GetTokenByRangeStart(offset int, opts ...CursorOption) *Token {
	o := applyOptions(opts)
	token := getOneToken(s.createBaseCursor(false, offset, -1, o.includeComments))
	if token != nil && token.Range[0] == offset {
		return token
	}
	return nil
}

// GetFirstToken returns the first token of node.
func (s *TokenStore) GetFirstToken(node Ranged, opts ...CursorOption) *Token {
	r := node.GetRange()
	return getOneToken(s.cursorWithSkip(false, r[0], r[1], opts))
}

// GetLastToken returns the last token of node.
func (s *TokenStore) GetLastToken(node Ranged, opts ...CursorOption) *Token {
	r := node.GetRange()
	return getOneToken(s.cursorWithSkip(true, r[0], r[1], opts))
}

// GetTokenBefore returns the token before node.
func (s *TokenStore) GetTokenBefore(node Ranged, opts ...CursorOption) *Token {
	return getOneToken(s.cursorWithSkip(true, -1, node.GetRange()[0], opts))
}

// GetTokenAfter returns the token after node.
func (s *TokenStore) GetTokenAfter(node Ranged, opts ...CursorOption) *Token {
	return getOneToken(s.cursorWithSkip(false, node.GetRange()[1], -1, opts))
}

// GetFirstTokenBetween returns the first token between left and right.
func (s *TokenStore) GetFirstTokenBetween(left, right Ranged, opts ...CursorOption) *Token {
	return getOneToken(s.cursorWithSkip(false, left.GetRange()[1], right.GetRange()[0], opts))
}

// GetLastTokenBetween returns the last token between left and right.
func (s *TokenStore) GetLastTokenBetween(left, right Ranged, opts ...CursorOption) *Token {
	return getOneToken(s.cursorWithSkip(true, left.GetRange()[1], right.GetRange()[0], opts))
}

// GetTokenOrCommentBefore returns the token or comment before node,
// skipping skip of them.
func (s *TokenStore) GetTokenOrCommentBefore(node Ranged, skip int) *Token {
	return s.GetTokenBefore(node, IncludeComments(), Skip(skip))
}

// GetTokenOrCommentAfter returns the token or comment after node, skipping
// skip of them.
func (s *TokenStore) GetTokenOrCommentAfter(node Ranged, skip int) *Token {
	return s.GetTokenAfter(node, IncludeComments(), Skip(skip))
}

// GetFirstTokens returns the first tokens of node.
func (s *TokenStore) GetFirstTokens(node Ranged, opts ...CursorOption) []*Token {
	r := node.GetRange()
	return getAllTokens(s.cursorWithCount(false, r[0], r[1], opts))
}

// GetLastTokens returns the last tokens of node, in source order.
func (s *TokenStore) GetLastTokens(node Ranged, opts ...CursorOption) []*Token {
	r := node.GetRange()
	return reverse(getAllTokens(s.cursorWithCount(true, r[0], r[1], opts)))
}

// GetTokensBefore returns the tokens before node, in source order.
func (s *TokenStore) GetTokensBefore(node Ranged, opts ...CursorOption) []*Token {
	return reverse(getAllTokens(s.cursorWithCount(true, -1, node.GetRange()[0], opts)))
}

// GetTokensAfter returns the tokens after node.
func (s *TokenStore) GetTokensAfter(node Ranged, opts ...CursorOption) []*Token {
	return getAllTokens(s.cursorWithCount(false, node.GetRange()[1], -1, opts))
}

// GetFirstTokensBetween returns the first tokens between left and right.
func (s *TokenStore) GetFirstTokensBetween(left, right Ranged, opts ...CursorOption) []*Token {
	return getAllTokens(s.cursorWithCount(false, left.GetRange()[1], right.GetRange()[0], opts))
}

// GetLastTokensBetween returns the last tokens between left and right, in
// source order.
func (s *TokenStore) GetLastTokensBetween(left, right Ranged, opts ...CursorOption) []*Token {
	return reverse(getAllTokens(s.cursorWithCount(true, left.GetRange()[1], right.GetRange()[0], opts)))
}

// GetTokens returns the tokens of node. Options make it ESLint's
// getTokens(node, options).
func (s *TokenStore) GetTokens(node Ranged, opts ...CursorOption) []*Token {
	r := node.GetRange()
	if len(opts) == 0 {
		return getAllTokens(newForwardTokenCursor(s.tokens, s.indexMap, r[0], r[1]))
	}
	return getAllTokens(s.cursorWithCount(false, r[0], r[1], opts))
}

// GetTokensPadded returns the tokens of node with before tokens before it
// and after tokens after it, as ESLint's getTokens(node, before, after).
func (s *TokenStore) GetTokensPadded(node Ranged, before, after int) []*Token {
	r := node.GetRange()
	return getAllTokens(s.cursorWithPadding(r[0], r[1], before, after))
}

// GetTokensBetween returns the tokens between left and right.
func (s *TokenStore) GetTokensBetween(left, right Ranged, opts ...CursorOption) []*Token {
	start, end := left.GetRange()[1], right.GetRange()[0]
	if len(opts) == 0 {
		return getAllTokens(newForwardTokenCursor(s.tokens, s.indexMap, start, end))
	}
	return getAllTokens(s.cursorWithCount(false, start, end, opts))
}

// GetTokensBetweenPadded returns the tokens between left and right with
// padding tokens on each side, as ESLint's getTokensBetween(left, right,
// padding).
func (s *TokenStore) GetTokensBetweenPadded(left, right Ranged, padding int) []*Token {
	return getAllTokens(s.cursorWithPadding(left.GetRange()[1], right.GetRange()[0], padding, padding))
}

// CommentsExistBetween reports whether there is a comment between left
// and right.
func (s *TokenStore) CommentsExistBetween(left, right Ranged) bool {
	index := search(s.comments, left.GetRange()[1])
	return index < len(s.comments) && s.comments[index].Range[1] <= right.GetRange()[0]
}

func adjacentComments(c cursor) []*Token {
	tokens := []*Token{}
	current := getOneToken(c)
	for current != nil && current.IsComment() {
		tokens = append(tokens, current)
		current = getOneToken(c)
	}
	return tokens
}

// GetCommentsBefore returns the comments directly before nodeOrToken.
func (s *TokenStore) GetCommentsBefore(nodeOrToken Ranged) []*Token {
	c := s.cursorWithCount(true, -1, nodeOrToken.GetRange()[0], []CursorOption{IncludeComments()})
	return reverse(adjacentComments(c))
}

// GetCommentsAfter returns the comments directly after nodeOrToken.
func (s *TokenStore) GetCommentsAfter(nodeOrToken Ranged) []*Token {
	c := s.cursorWithCount(false, nodeOrToken.GetRange()[1], -1, []CursorOption{IncludeComments()})
	return adjacentComments(c)
}

// GetCommentsInside returns the comments inside node.
func (s *TokenStore) GetCommentsInside(node Ranged) []*Token {
	return s.GetTokens(node, IncludeComments(), Filter((*Token).IsComment))
}

// assertionError is the error of ESLint's shared assert function.
type assertionError string

func (e assertionError) Error() string { return string(e) }
