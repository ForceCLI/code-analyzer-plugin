package js

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// indentKnownNodes are the node types whose children indent knows how to
// offset (KNOWN_NODES); nodes of other types are ignored.
var indentKnownNodes = map[string]bool{
	"AssignmentExpression": true, "AssignmentPattern": true, "ArrayExpression": true, "ArrayPattern": true,
	"ArrowFunctionExpression": true, "AwaitExpression": true, "BlockStatement": true, "BinaryExpression": true,
	"BreakStatement": true, "CallExpression": true, "CatchClause": true, "ChainExpression": true,
	"ClassBody": true, "ClassDeclaration": true, "ClassExpression": true, "ConditionalExpression": true,
	"ContinueStatement": true, "DoWhileStatement": true, "DebuggerStatement": true, "EmptyStatement": true,
	"ExperimentalRestProperty": true, "ExperimentalSpreadProperty": true, "ExpressionStatement": true,
	"ForStatement": true, "ForInStatement": true, "ForOfStatement": true, "FunctionDeclaration": true,
	"FunctionExpression": true, "Identifier": true, "IfStatement": true, "Literal": true,
	"LabeledStatement": true, "LogicalExpression": true, "MemberExpression": true, "MetaProperty": true,
	"MethodDefinition": true, "NewExpression": true, "ObjectExpression": true, "ObjectPattern": true,
	"PrivateIdentifier": true, "Program": true, "Property": true, "PropertyDefinition": true,
	"RestElement": true, "ReturnStatement": true, "SequenceExpression": true, "SpreadElement": true,
	"StaticBlock": true, "Super": true, "SwitchCase": true, "SwitchStatement": true,
	"TaggedTemplateExpression": true, "TemplateElement": true, "TemplateLiteral": true, "ThisExpression": true,
	"ThrowStatement": true, "TryStatement": true, "UnaryExpression": true, "UpdateExpression": true,
	"VariableDeclaration": true, "VariableDeclarator": true, "WhileStatement": true, "WithStatement": true,
	"YieldExpression": true, "JSXFragment": true, "JSXOpeningFragment": true, "JSXClosingFragment": true,
	"JSXIdentifier": true, "JSXNamespacedName": true, "JSXMemberExpression": true, "JSXEmptyExpression": true,
	"JSXExpressionContainer": true, "JSXElement": true, "JSXClosingElement": true, "JSXOpeningElement": true,
	"JSXAttribute": true, "JSXSpreadAttribute": true, "JSXText": true, "ExportDefaultDeclaration": true,
	"ExportNamedDeclaration": true, "ExportAllDeclaration": true, "ExportSpecifier": true,
	"ImportDeclaration": true, "ImportSpecifier": true, "ImportDefaultSpecifier": true,
	"ImportNamespaceSpecifier": true, "ImportExpression": true,
}

// indentIsJSWhitespace reports whether r matches /\s/u.
func indentIsJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// indentStartsWithBlankLine reports whether s matches /^\s*?\n/u: whether
// its leading whitespace contains a line feed.
func indentStartsWithBlankLine(s string) bool {
	for _, r := range s {
		if r == '\n' {
			return true
		}
		if !indentIsJSWhitespace(r) {
			return false
		}
	}
	return false
}

// indentListOption is an option of the ELEMENT_LIST_SCHEMA form: an
// integer, "first" or "off". The zero value is an option the user's
// object left out, which element lists treat as 1.
type indentListOption struct {
	mode   string // "number", "first", "off" or ""
	number int
}

func indentParseListOption(v any) indentListOption {
	switch value := v.(type) {
	case float64:
		return indentListOption{mode: "number", number: int(value)}
	case int:
		return indentListOption{mode: "number", number: value}
	case string:
		return indentListOption{mode: value}
	}
	return indentListOption{}
}

func indentNumberOption(n int) indentListOption {
	return indentListOption{mode: "number", number: n}
}

// indentOffsetDescriptor is the offset of the tokens of a range from a
// token, in indentation levels.
type indentOffsetDescriptor struct {
	offset int
	from   *linter.Token
	force  bool
}

// indentTokenInfo is TokenInfo: the first token of each line.
type indentTokenInfo struct {
	sc                      *linter.SourceCode
	firstTokensByLineNumber map[int]*linter.Token
}

func newIndentTokenInfo(sc *linter.SourceCode) *indentTokenInfo {
	info := &indentTokenInfo{sc: sc, firstTokensByLineNumber: map[int]*linter.Token{}}
	for _, token := range sc.TokensAndComments {
		if _, ok := info.firstTokensByLineNumber[token.Loc.Start.Line]; !ok {
			info.firstTokensByLineNumber[token.Loc.Start.Line] = token
		}
		if _, ok := info.firstTokensByLineNumber[token.Loc.End.Line]; !ok {
			text := sc.Slice(token.Range[1]-token.Loc.End.Column, token.Range[1])
			if strings.TrimFunc(text, indentIsJSWhitespace) != "" {
				info.firstTokensByLineNumber[token.Loc.End.Line] = token
			}
		}
	}
	return info
}

func (info *indentTokenInfo) getFirstTokenOfLine(token *linter.Token) *linter.Token {
	return info.firstTokensByLineNumber[token.Loc.Start.Line]
}

func (info *indentTokenInfo) isFirstTokenOfLine(token *linter.Token) bool {
	return info.getFirstTokenOfLine(token) == token
}

func (info *indentTokenInfo) getTokenIndent(token *linter.Token) string {
	return info.sc.Slice(token.Range[0]-token.Loc.Start.Column, token.Range[0])
}

// indentOffsetStorage is OffsetStorage: the desired offsets of tokens from
// each other, as contiguous ranges of offsets indexed by their start.
type indentOffsetStorage struct {
	tokenInfo          *indentTokenInfo
	indentSize         int
	indentType         string
	indexMap           []*indentOffsetDescriptor
	lockedFirstTokens  map[*linter.Token]*linter.Token
	desiredIndentCache map[*linter.Token]string
	ignoredTokens      map[*linter.Token]bool
}

func newIndentOffsetStorage(tokenInfo *indentTokenInfo, indentSize int, indentType string, maxIndex int) *indentOffsetStorage {
	s := &indentOffsetStorage{
		tokenInfo:          tokenInfo,
		indentSize:         indentSize,
		indentType:         indentType,
		indexMap:           make([]*indentOffsetDescriptor, maxIndex+1),
		lockedFirstTokens:  map[*linter.Token]*linter.Token{},
		desiredIndentCache: map[*linter.Token]string{},
		ignoredTokens:      map[*linter.Token]bool{},
	}
	s.insert(0, &indentOffsetDescriptor{})
	return s
}

func (s *indentOffsetStorage) insert(key int, value *indentOffsetDescriptor) {
	for key >= len(s.indexMap) {
		s.indexMap = append(s.indexMap, nil)
	}
	s.indexMap[key] = value
}

func (s *indentOffsetStorage) findLastNotAfter(key int) *indentOffsetDescriptor {
	if key >= len(s.indexMap) {
		key = len(s.indexMap) - 1
	}
	for index := key; index >= 0; index-- {
		if value := s.indexMap[index]; value != nil {
			return value
		}
	}
	return nil
}

func (s *indentOffsetStorage) deleteRange(start, end int) {
	end = min(end, len(s.indexMap))
	for i := max(start, 0); i < end; i++ {
		s.indexMap[i] = nil
	}
}

func (s *indentOffsetStorage) getOffsetDescriptor(token *linter.Token) *indentOffsetDescriptor {
	return s.findLastNotAfter(token.Range[0])
}

// matchOffsetOf makes the desired column of offsetToken that of
// baseToken, for the "first" options.
func (s *indentOffsetStorage) matchOffsetOf(baseToken, offsetToken *linter.Token) {
	s.lockedFirstTokens[offsetToken] = baseToken
}

func (s *indentOffsetStorage) setDesiredOffset(token, fromToken *linter.Token, offset int) {
	s.setDesiredOffsets(token.Range, fromToken, offset, false)
}

// setDesiredOffsets sets the offset of the tokens that start in the range
// [start, end) from fromToken. The token fromToken keeps its own offset,
// so that offsets do not depend on each other in a cycle.
func (s *indentOffsetStorage) setDesiredOffsets(r ast.Range, fromToken *linter.Token, offset int, force bool) {
	descriptorToInsert := &indentOffsetDescriptor{offset: offset, from: fromToken, force: force}
	descriptorAfterRange := s.findLastNotAfter(r[1])
	fromTokenIsInRange := fromToken != nil && fromToken.Range[0] >= r[0] && fromToken.Range[1] <= r[1]
	var fromTokenDescriptor *indentOffsetDescriptor
	if fromTokenIsInRange {
		fromTokenDescriptor = s.getOffsetDescriptor(fromToken)
	}
	s.deleteRange(r[0]+1, r[1])
	s.insert(r[0], descriptorToInsert)
	if fromTokenIsInRange {
		s.insert(fromToken.Range[0], fromTokenDescriptor)
		s.insert(fromToken.Range[1], descriptorToInsert)
	}
	s.insert(r[1], descriptorAfterRange)
}

func (s *indentOffsetStorage) getDesiredIndent(token *linter.Token) string {
	if cached, ok := s.desiredIndentCache[token]; ok {
		return cached
	}
	var desired string
	switch {
	case s.ignoredTokens[token]:
		// An ignored token's desired indent is its actual indent, so that it
		// is never reported.
		desired = s.tokenInfo.getTokenIndent(token)
	case s.lockedFirstTokens[token] != nil:
		firstToken := s.lockedFirstTokens[token]
		firstTokenOfLine := s.tokenInfo.getFirstTokenOfLine(firstToken)
		desired = s.getDesiredIndent(firstTokenOfLine) +
			strings.Repeat(s.indentType, max(firstToken.Loc.Start.Column-firstTokenOfLine.Loc.Start.Column, 0))
	default:
		offsetInfo := s.getOffsetDescriptor(token)
		offset := offsetInfo.offset * s.indentSize
		if offsetInfo.from != nil && offsetInfo.from.Loc.Start.Line == token.Loc.Start.Line && !indentStartsWithBlankLine(token.Value) && !offsetInfo.force {
			offset = 0
		}
		if offsetInfo.from != nil {
			desired = s.getDesiredIndent(offsetInfo.from)
		}
		desired += strings.Repeat(s.indentType, max(offset, 0))
	}
	s.desiredIndentCache[token] = desired
	return desired
}

func (s *indentOffsetStorage) ignoreToken(token *linter.Token) {
	if s.tokenInfo.isFirstTokenOfLine(token) {
		s.ignoredTokens[token] = true
	}
}

func (s *indentOffsetStorage) getFirstDependency(token *linter.Token) *linter.Token {
	return s.getOffsetDescriptor(token).from
}

// indentOptions are the options of indent after Object.assign of the
// user's object over the defaults. An object option the user gives
// replaces the default object, so its left-out properties are zero
// values of indentListOption.
type indentOptions struct {
	switchCase             int
	variableDeclarator     map[string]indentListOption
	outerIIFEBody          indentListOption
	memberExpression       indentListOption
	functionDeclaration    struct{ parameters, body indentListOption }
	functionExpression     struct{ parameters, body indentListOption }
	staticBlockBody        indentListOption
	callExpressionArgs     indentListOption
	arrayExpression        indentListOption
	objectExpression       indentListOption
	importDeclaration      indentListOption
	flatTernaryExpressions bool
	offsetTernary          bool
	ignoredNodes           []string
	ignoreComments         bool
}

func indentParseOptions(ctx *linter.RuleContext) (indentType string, indentSize int, options indentOptions) {
	indentType, indentSize = "space", 4
	options = indentOptions{
		variableDeclarator: map[string]indentListOption{"var": indentNumberOption(1), "let": indentNumberOption(1), "const": indentNumberOption(1)},
		outerIIFEBody:      indentNumberOption(1),
		memberExpression:   indentNumberOption(1),
		staticBlockBody:    indentNumberOption(1),
		callExpressionArgs: indentNumberOption(1),
		arrayExpression:    indentNumberOption(1),
		objectExpression:   indentNumberOption(1),
		importDeclaration:  indentNumberOption(1),
	}
	options.functionDeclaration.parameters = indentNumberOption(1)
	options.functionDeclaration.body = indentNumberOption(1)
	options.functionExpression.parameters = indentNumberOption(1)
	options.functionExpression.body = indentNumberOption(1)
	if len(ctx.Options) == 0 {
		return
	}
	if ctx.Options[0] == "tab" {
		indentType, indentSize = "tab", 1
	} else if n, ok := ctx.Options[0].(float64); ok {
		indentSize = int(n)
	} else if n, ok := ctx.Options[0].(int); ok {
		indentSize = n
	}
	user, ok := ctx.Option(1).(map[string]any)
	if !ok {
		return
	}
	objectOf := func(v any) map[string]any {
		m, _ := v.(map[string]any)
		return m
	}
	for key, value := range user {
		switch key {
		case "SwitchCase":
			if n, ok := value.(float64); ok {
				options.switchCase = int(n)
			}
		case "VariableDeclarator":
			switch v := indentParseListOption(value); v.mode {
			case "number", "first":
				options.variableDeclarator = map[string]indentListOption{"var": v, "let": v, "const": v}
			default:
				options.variableDeclarator = map[string]indentListOption{}
				for kind, kindValue := range objectOf(value) {
					options.variableDeclarator[kind] = indentParseListOption(kindValue)
				}
			}
		case "outerIIFEBody":
			options.outerIIFEBody = indentParseListOption(value)
		case "MemberExpression":
			options.memberExpression = indentParseListOption(value)
		case "FunctionDeclaration":
			m := objectOf(value)
			options.functionDeclaration.parameters = indentParseListOption(m["parameters"])
			options.functionDeclaration.body = indentParseListOption(m["body"])
		case "FunctionExpression":
			m := objectOf(value)
			options.functionExpression.parameters = indentParseListOption(m["parameters"])
			options.functionExpression.body = indentParseListOption(m["body"])
		case "StaticBlock":
			options.staticBlockBody = indentParseListOption(objectOf(value)["body"])
		case "CallExpression":
			options.callExpressionArgs = indentParseListOption(objectOf(value)["arguments"])
		case "ArrayExpression":
			options.arrayExpression = indentParseListOption(value)
		case "ObjectExpression":
			options.objectExpression = indentParseListOption(value)
		case "ImportDeclaration":
			options.importDeclaration = indentParseListOption(value)
		case "flatTernaryExpressions":
			options.flatTernaryExpressions, _ = value.(bool)
		case "offsetTernaryExpressions":
			options.offsetTernary, _ = value.(bool)
		case "ignoreComments":
			options.ignoreComments, _ = value.(bool)
		case "ignoredNodes":
			list, _ := value.([]any)
			for _, item := range list {
				if s, ok := item.(string); ok {
					options.ignoredNodes = append(options.ignoredNodes, s)
				}
			}
		}
	}
	return
}

// indentLevel is the number of indentation levels of an option used as a
// plain offset: "off" gives NaN in upstream, which String.prototype.repeat
// treats as 0.
func indentLevel(option indentListOption) int {
	if option.mode == "number" {
		return option.number
	}
	return 0
}

// indent ports indent.
func indent(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	indentType, indentSize, options := indentParseOptions(ctx)
	indentChar := " "
	if indentType == "tab" {
		indentChar = "\t"
	}
	tokenInfo := newIndentTokenInfo(sc)
	offsets := newIndentOffsetStorage(tokenInfo, indentSize, indentChar, sc.Length())
	parameterParens := map[*linter.Token]bool{}

	createErrorMessageData := func(expectedAmount, actualSpaces, actualTabs int) map[string]any {
		plural := func(n int, word string) string {
			if n == 1 {
				return word
			}
			return word + "s"
		}
		expected := fmt.Sprintf("%d %s", expectedAmount, plural(expectedAmount, indentType))
		var found string
		switch {
		case actualSpaces > 0:
			if indentType == "space" {
				found = fmt.Sprint(actualSpaces)
			} else {
				found = fmt.Sprintf("%d %s", actualSpaces, plural(actualSpaces, "space"))
			}
		case actualTabs > 0:
			if indentType == "tab" {
				found = fmt.Sprint(actualTabs)
			} else {
				found = fmt.Sprintf("%d %s", actualTabs, plural(actualTabs, "tab"))
			}
		default:
			found = "0"
		}
		return map[string]any{"expected": expected, "actual": found}
	}

	report := func(token *linter.Token, neededIndent string) {
		actualIndent := tokenInfo.getTokenIndent(token)
		end := ast.Position{Line: token.Loc.Start.Line, Column: token.Loc.Start.Column}
		ctx.Report(linter.ReportDescriptor{
			Node:      token,
			MessageID: "wrongIndentation",
			Data:      createErrorMessageData(utf8.RuneCountInString(neededIndent), strings.Count(actualIndent, " "), strings.Count(actualIndent, "\t")),
			Loc:       &linter.ReportLoc{Start: ast.Position{Line: token.Loc.Start.Line, Column: 0}, End: &end},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{token.Range[0] - token.Loc.Start.Column, token.Range[0]}, neededIndent))
			},
		})
	}

	validateTokenIndent := func(token *linter.Token, desiredIndent string) bool {
		indentation := tokenInfo.getTokenIndent(token)
		// Mixed spaces and tabs are left to no-mixed-spaces-and-tabs.
		return indentation == desiredIndent || (strings.Contains(indentation, " ") && strings.Contains(indentation, "\t"))
	}

	isOuterIIFE := func(node ast.Node) bool {
		parent, ok := node.GetParent().(*ast.CallExpression)
		if !ok || parent.Callee != node {
			return false
		}
		statement := parent.GetParent()
		for {
			switch s := statement.(type) {
			case *ast.UnaryExpression:
				if s.Operator == "!" || s.Operator == "~" || s.Operator == "+" || s.Operator == "-" {
					statement = statement.GetParent()
					continue
				}
			case *ast.AssignmentExpression, *ast.LogicalExpression, *ast.SequenceExpression, *ast.VariableDeclarator:
				statement = statement.GetParent()
				continue
			}
			break
		}
		t := statement.Type()
		return (t == "ExpressionStatement" || t == "VariableDeclaration") && statement.GetParent().Type() == "Program"
	}

	countTrailingLinebreaks := func(s string) int {
		trailing := s[len(strings.TrimRightFunc(s, indentIsJSWhitespace)):]
		return len(astutils.CreateGlobalLinebreakMatcher().FindAllStringIndex(trailing, -1))
	}

	addElementListIndent := func(elements []ast.Node, startToken, endToken *linter.Token, offset indentListOption) {
		getFirstToken := func(element ast.Node) *linter.Token {
			token := sc.GetTokenBefore(element)
			for astutils.IsOpeningParenToken(token) && token != startToken {
				token = sc.GetTokenBefore(token)
			}
			return sc.GetTokenAfter(token)
		}
		level := 1
		if offset.mode == "number" {
			level = offset.number
		}
		offsets.setDesiredOffsets(ast.Range{startToken.Range[1], endToken.Range[0]}, startToken, level, false)
		offsets.setDesiredOffset(endToken, startToken, 0)

		// With "first" and a hole as the first element, the elements keep
		// the offset of 1.
		if offset.mode == "first" && len(elements) > 0 && elements[0] == nil {
			return
		}
		for index, element := range elements {
			if element == nil {
				continue
			}
			if offset.mode == "off" {
				offsets.ignoreToken(getFirstToken(element))
			}
			if index == 0 {
				continue
			}
			if offset.mode == "first" && tokenInfo.isFirstTokenOfLine(getFirstToken(element)) {
				offsets.matchOffsetOf(getFirstToken(elements[0]), getFirstToken(element))
				continue
			}
			previousElement := elements[index-1]
			if previousElement == nil {
				continue
			}
			firstTokenOfPreviousElement := getFirstToken(previousElement)
			previousElementLastToken := sc.GetLastToken(previousElement)
			if previousElementLastToken.Loc.End.Line-countTrailingLinebreaks(previousElementLastToken.Value) > startToken.Loc.End.Line {
				offsets.setDesiredOffsets(ast.Range{previousElement.GetRange()[1], element.GetRange()[1]}, firstTokenOfPreviousElement, 0, false)
			}
		}
	}

	addBlocklessNodeIndent := func(node ast.Node) {
		if node.Type() == "BlockStatement" {
			return
		}
		lastParentToken := sc.GetTokenBefore(node, linter.Filter(astutils.Not(astutils.IsOpeningParenToken)))
		firstBodyToken := sc.GetFirstToken(node)
		lastBodyToken := sc.GetLastToken(node)
		for {
			before, after := sc.GetTokenBefore(firstBodyToken), sc.GetTokenAfter(lastBodyToken)
			if before == nil || after == nil || !astutils.IsOpeningParenToken(before) || !astutils.IsClosingParenToken(after) {
				break
			}
			firstBodyToken, lastBodyToken = before, after
		}
		offsets.setDesiredOffsets(ast.Range{firstBodyToken.Range[0], lastBodyToken.Range[1]}, lastParentToken, 1, false)
	}

	addFunctionCallIndent := func(node ast.Node, callee ast.Node, arguments []ast.Node, optional bool) {
		var openingParen *linter.Token
		if len(arguments) > 0 {
			openingParen = sc.GetFirstTokenBetween(callee, arguments[0], linter.Filter(astutils.IsOpeningParenToken))
		} else {
			openingParen = sc.GetLastToken(node, linter.Skip(1))
		}
		closingParen := sc.GetLastToken(node)
		parameterParens[openingParen] = true
		parameterParens[closingParen] = true

		if optional {
			dotToken := sc.GetTokenAfter(callee, linter.Filter(astutils.IsQuestionDotToken))
			calleeParenCount := len(sc.GetTokensBetween(callee, dotToken, linter.Filter(astutils.IsClosingParenToken)))
			var firstTokenOfCallee *linter.Token
			if calleeParenCount > 0 {
				firstTokenOfCallee = sc.GetTokenBefore(callee, linter.Skip(calleeParenCount-1))
			} else {
				firstTokenOfCallee = sc.GetFirstToken(callee)
			}
			lastTokenOfCallee := sc.GetTokenBefore(dotToken)
			offsetBase := firstTokenOfCallee
			if lastTokenOfCallee.Loc.End.Line == openingParen.Loc.Start.Line {
				offsetBase = lastTokenOfCallee
			}
			offsets.setDesiredOffset(dotToken, offsetBase, 1)
		}

		var offsetAfterToken linter.Ranged = openingParen
		if tagged, ok := callee.(*ast.TaggedTemplateExpression); ok {
			offsetAfterToken = sc.GetFirstToken(tagged.Quasi)
		}
		offsetToken := sc.GetTokenBefore(offsetAfterToken)
		offsets.setDesiredOffset(openingParen, offsetToken, 0)
		addElementListIndent(arguments, openingParen, closingParen, options.callExpressionArgs)
	}

	addParensIndent := func(tokens []*linter.Token) {
		type parenPair struct{ left, right *linter.Token }
		var parenStack []*linter.Token
		var parenPairs []parenPair
		for _, token := range tokens {
			if astutils.IsOpeningParenToken(token) {
				parenStack = append(parenStack, token)
			} else if astutils.IsClosingParenToken(token) {
				var left *linter.Token
				if len(parenStack) > 0 {
					left = parenStack[len(parenStack)-1]
					parenStack = parenStack[:len(parenStack)-1]
				}
				parenPairs = append(parenPairs, parenPair{left, token})
			}
		}
		for i := len(parenPairs) - 1; i >= 0; i-- {
			leftParen, rightParen := parenPairs[i].left, parenPairs[i].right
			// Only parentheses around expressions are handled, not those of
			// parameters and arguments.
			if !parameterParens[leftParen] && !parameterParens[rightParen] {
				parenthesizedTokens := sc.GetTokensBetween(leftParen, rightParen)
				inside := make(map[*linter.Token]bool, len(parenthesizedTokens))
				for _, token := range parenthesizedTokens {
					inside[token] = true
				}
				for _, token := range parenthesizedTokens {
					if dependency := offsets.getFirstDependency(token); dependency == nil || !inside[dependency] {
						offsets.setDesiredOffset(token, leftParen, 1)
					}
				}
			}
			offsets.setDesiredOffset(rightParen, leftParen, 0)
		}
	}

	ignoreNode := func(node ast.Node) {
		unknownNodeTokens := sc.GetTokens(node, linter.IncludeComments())
		inside := make(map[*linter.Token]bool, len(unknownNodeTokens))
		for _, token := range unknownNodeTokens {
			inside[token] = true
		}
		for _, token := range unknownNodeTokens {
			if dependency := offsets.getFirstDependency(token); dependency != nil && inside[dependency] {
				continue
			}
			firstTokenOfLine := tokenInfo.getFirstTokenOfLine(token)
			if token == firstTokenOfLine {
				offsets.ignoreToken(token)
			} else {
				offsets.setDesiredOffset(token, firstTokenOfLine, 0)
			}
		}
	}

	isOnFirstLineOfStatement := func(token *linter.Token, leafNode ast.Node) bool {
		node := leafNode
		for node.GetParent() != nil && !strings.HasSuffix(node.GetParent().Type(), "Statement") && !strings.HasSuffix(node.GetParent().Type(), "Declaration") {
			node = node.GetParent()
		}
		node = node.GetParent()
		return node == nil || node.GetLoc().Start.Line == token.Loc.Start.Line
	}

	hasBlankLinesBetween := func(firstToken, secondToken *linter.Token) bool {
		firstTokenLine := firstToken.Loc.End.Line
		secondTokenLine := secondToken.Loc.Start.Line
		if firstTokenLine == secondTokenLine || firstTokenLine == secondTokenLine-1 {
			return false
		}
		for line := firstTokenLine + 1; line < secondTokenLine; line++ {
			if _, ok := tokenInfo.firstTokensByLineNumber[line]; !ok {
				return true
			}
		}
		return false
	}

	ignoredNodeFirstTokens := map[*linter.Token]bool{}
	isClosingBracket := linter.Filter(astutils.IsClosingBracketToken)
	isNotOpeningParen := linter.Filter(astutils.Not(astutils.IsOpeningParenToken))
	isNotClosingParen := linter.Filter(astutils.Not(astutils.IsClosingParenToken))
	tokenWithValue := func(value string) linter.CursorOption {
		return linter.Filter(func(t *linter.Token) bool { return t.Value == value })
	}
	punctuator := func(value string) linter.CursorOption {
		return linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == value })
	}

	curlyContents := func(node ast.Node) {
		openingCurly := sc.GetFirstToken(node)
		closingCurly := sc.GetLastToken(node)
		offsets.setDesiredOffsets(ast.Range{openingCurly.Range[1], closingCurly.Range[0]}, openingCurly, 1, false)
	}

	baseOffsetListeners := map[string]func(ast.Node){
		"ArrayExpression, ArrayPattern": func(node ast.Node) {
			var elements []ast.Node
			switch n := node.(type) {
			case *ast.ArrayExpression:
				elements = n.Elements
			case *ast.ArrayPattern:
				elements = n.Elements
			}
			openingBracket := sc.GetFirstToken(node)
			var last linter.Ranged = openingBracket
			for i := len(elements) - 1; i >= 0; i-- {
				if elements[i] != nil {
					last = elements[i]
					break
				}
			}
			closingBracket := sc.GetTokenAfter(last, isClosingBracket)
			addElementListIndent(elements, openingBracket, closingBracket, options.arrayExpression)
		},

		"ObjectExpression, ObjectPattern": func(node ast.Node) {
			var properties []ast.Node
			switch n := node.(type) {
			case *ast.ObjectExpression:
				properties = n.Properties
			case *ast.ObjectPattern:
				properties = n.Properties
			}
			openingCurly := sc.GetFirstToken(node)
			var last linter.Ranged = openingCurly
			if len(properties) > 0 {
				last = properties[len(properties)-1]
			}
			closingCurly := sc.GetTokenAfter(last, linter.Filter(astutils.IsClosingBraceToken))
			addElementListIndent(properties, openingCurly, closingCurly, options.objectExpression)
		},

		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			skip := 0
			if node.Async {
				skip = 1
			}
			maybeOpeningParen := sc.GetFirstToken(node, linter.Skip(skip))
			if astutils.IsOpeningParenToken(maybeOpeningParen) {
				openingParen := maybeOpeningParen
				closingParen := sc.GetTokenBefore(node.Body, linter.Filter(astutils.IsClosingParenToken))
				parameterParens[openingParen] = true
				parameterParens[closingParen] = true
				addElementListIndent(node.Params, openingParen, closingParen, options.functionExpression.parameters)
			}
			addBlocklessNodeIndent(node.Body)
		},

		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			operator := sc.GetFirstTokenBetween(node.Left, node.Right, tokenWithValue(node.Operator))
			offsets.setDesiredOffsets(ast.Range{operator.Range[0], node.Range[1]}, sc.GetLastToken(node.Left), 1, false)
			offsets.ignoreToken(operator)
			offsets.ignoreToken(sc.GetTokenAfter(operator))
		},

		"BinaryExpression, LogicalExpression": func(node ast.Node) {
			var left, right ast.Node
			var op string
			switch n := node.(type) {
			case *ast.BinaryExpression:
				left, right, op = n.Left, n.Right, n.Operator
			case *ast.LogicalExpression:
				left, right, op = n.Left, n.Right, n.Operator
			}
			operator := sc.GetFirstTokenBetween(left, right, tokenWithValue(op))
			// For backwards compatibility, the indentation of the operands of
			// binary expressions is not checked.
			tokenAfterOperator := sc.GetTokenAfter(operator)
			offsets.ignoreToken(operator)
			offsets.ignoreToken(tokenAfterOperator)
			offsets.setDesiredOffset(tokenAfterOperator, operator, 0)
		},

		"BlockStatement, ClassBody": func(node ast.Node) {
			var body []ast.Node
			switch n := node.(type) {
			case *ast.BlockStatement:
				body = n.Body
			case *ast.ClassBody:
				body = n.Body
			}
			parent := node.GetParent()
			var blockIndentLevel indentListOption
			switch {
			case parent != nil && isOuterIIFE(parent):
				blockIndentLevel = options.outerIIFEBody
			case parent != nil && (parent.Type() == "FunctionExpression" || parent.Type() == "ArrowFunctionExpression"):
				blockIndentLevel = options.functionExpression.body
			case parent != nil && parent.Type() == "FunctionDeclaration":
				blockIndentLevel = options.functionDeclaration.body
			default:
				blockIndentLevel = indentNumberOption(1)
			}
			// A block that is not a statement of a list is aligned with its
			// parent.
			if !astutils.StatementListParents[parent.Type()] {
				offsets.setDesiredOffset(sc.GetFirstToken(node), sc.GetFirstToken(parent), 0)
			}
			addElementListIndent(body, sc.GetFirstToken(node), sc.GetLastToken(node), blockIndentLevel)
		},

		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			addFunctionCallIndent(node, node.Callee, node.Arguments, node.Optional)
		},

		"ClassDeclaration[superClass], ClassExpression[superClass]": func(node ast.Node) {
			var superClass, body ast.Node
			switch n := node.(type) {
			case *ast.ClassDeclaration:
				superClass, body = n.SuperClass, n.Body
			case *ast.ClassExpression:
				superClass, body = n.SuperClass, n.Body
			}
			classToken := sc.GetFirstToken(node)
			extendsToken := sc.GetTokenBefore(superClass, isNotOpeningParen)
			offsets.setDesiredOffsets(ast.Range{extendsToken.Range[0], body.GetRange()[0]}, classToken, 1, false)
		},

		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			firstToken := sc.GetFirstToken(node)
			// flatTernaryExpressions allows the style
			// var a =
			//     foo > 0 ? bar :
			//     foo < 0 ? baz :
			//     /*else*/ qiz ;
			if options.flatTernaryExpressions && astutils.IsTokenOnSameLine(node.Test, node.Consequent) && !isOnFirstLineOfStatement(firstToken, node) {
				return
			}
			questionMarkToken := sc.GetFirstTokenBetween(node.Test, node.Consequent, punctuator("?"))
			colonToken := sc.GetFirstTokenBetween(node.Consequent, node.Alternate, punctuator(":"))
			firstConsequentToken := sc.GetTokenAfter(questionMarkToken)
			lastConsequentToken := sc.GetTokenBefore(colonToken)
			firstAlternateToken := sc.GetTokenAfter(colonToken)
			offsets.setDesiredOffset(questionMarkToken, firstToken, 1)
			offsets.setDesiredOffset(colonToken, firstToken, 1)
			ternaryOffset := func(token *linter.Token) int {
				if token.Type == "Punctuator" && options.offsetTernary {
					return 2
				}
				return 1
			}
			offsets.setDesiredOffset(firstConsequentToken, firstToken, ternaryOffset(firstConsequentToken))
			// When the consequent and the alternate share a line, the
			// alternate is aligned with the first token of the consequent;
			// otherwise it is offset from the first token of the expression.
			if lastConsequentToken.Loc.End.Line == firstAlternateToken.Loc.Start.Line {
				offsets.setDesiredOffset(firstAlternateToken, firstConsequentToken, 0)
			} else {
				offsets.setDesiredOffset(firstAlternateToken, firstToken, ternaryOffset(firstAlternateToken))
			}
		},

		"DoWhileStatement, WhileStatement, ForInStatement, ForOfStatement, WithStatement": func(node ast.Node) {
			addBlocklessNodeIndent(indentLoopBody(node))
		},

		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			if node.Declaration != nil {
				return
			}
			closingCurly := sc.GetLastToken(node, linter.Filter(astutils.IsClosingBraceToken))
			addElementListIndent(node.Specifiers, sc.GetFirstToken(node, linter.Skip(1)), closingCurly, indentNumberOption(1))
			if node.Source != nil {
				offsets.setDesiredOffsets(ast.Range{closingCurly.Range[1], node.Range[1]}, sc.GetFirstToken(node), 1, false)
			}
		},

		"ForStatement": func(n ast.Node) {
			node := n.(*ast.ForStatement)
			forOpeningParen := sc.GetFirstToken(node, linter.Skip(1))
			for _, part := range []ast.Node{node.Init, node.Test, node.Update} {
				if part != nil {
					offsets.setDesiredOffsets(part.GetRange(), forOpeningParen, 1, false)
				}
			}
			addBlocklessNodeIndent(node.Body)
		},

		"FunctionDeclaration, FunctionExpression": func(node ast.Node) {
			var params []ast.Node
			var body ast.Node
			parameters := options.functionExpression.parameters
			switch n := node.(type) {
			case *ast.FunctionDeclaration:
				params, body = n.Params, n.Body
				parameters = options.functionDeclaration.parameters
			case *ast.FunctionExpression:
				params, body = n.Params, n.Body
			}
			closingParen := sc.GetTokenBefore(body)
			var first linter.Ranged = closingParen
			if len(params) > 0 {
				first = params[0]
			}
			openingParen := sc.GetTokenBefore(first)
			parameterParens[openingParen] = true
			parameterParens[closingParen] = true
			addElementListIndent(params, openingParen, closingParen, parameters)
		},

		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			addBlocklessNodeIndent(node.Consequent)
			if node.Alternate != nil {
				addBlocklessNodeIndent(node.Alternate)
			}
		},

		// In the semicolon-first style, a semicolon that ends the body of a
		// blockless statement is not indented:
		// if (foo)
		//     bar()
		// ; [1, 2, 3].map(foo)
		// Traversal into the body sets the offset of the semicolon, so it is
		// overridden on exit.
		":matches(DoWhileStatement, ForStatement, ForInStatement, ForOfStatement, IfStatement, WhileStatement, WithStatement):exit": func(node ast.Node) {
			var nodesToCheck []ast.Node
			if ifStatement, ok := node.(*ast.IfStatement); ok {
				nodesToCheck = []ast.Node{ifStatement.Consequent}
				if ifStatement.Alternate != nil {
					nodesToCheck = append(nodesToCheck, ifStatement.Alternate)
				}
			} else {
				nodesToCheck = []ast.Node{indentLoopBody(node)}
			}
			for _, nodeToCheck := range nodesToCheck {
				lastToken := sc.GetLastToken(nodeToCheck)
				if !astutils.IsSemicolonToken(lastToken) {
					continue
				}
				tokenBeforeLast := sc.GetTokenBefore(lastToken)
				tokenAfterLast := sc.GetTokenAfter(lastToken)
				if !astutils.IsTokenOnSameLine(tokenBeforeLast, lastToken) && tokenAfterLast != nil && astutils.IsTokenOnSameLine(lastToken, tokenAfterLast) {
					offsets.setDesiredOffset(lastToken, sc.GetFirstToken(node), 0)
				}
			}
		},

		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			var importSpecifiers []ast.Node
			for _, specifier := range node.Specifiers {
				if specifier.Type() == "ImportSpecifier" {
					importSpecifiers = append(importSpecifiers, specifier)
				}
			}
			if len(importSpecifiers) > 0 {
				openingCurly := sc.GetFirstToken(node, linter.Filter(astutils.IsOpeningBraceToken))
				closingCurly := sc.GetLastToken(node, linter.Filter(astutils.IsClosingBraceToken))
				addElementListIndent(importSpecifiers, openingCurly, closingCurly, options.importDeclaration)
			}
			fromToken := sc.GetLastToken(node, linter.Filter(func(t *linter.Token) bool { return t.Type == "Identifier" && t.Value == "from" }))
			sourceToken := sc.GetLastToken(node, linter.Filter(func(t *linter.Token) bool { return t.Type == "String" }))
			semiToken := sc.GetLastToken(node, punctuator(";"))
			if fromToken != nil {
				end := sourceToken.Range[1]
				if semiToken != nil && semiToken.Range[1] == sourceToken.Range[1] {
					end = node.Range[1]
				}
				offsets.setDesiredOffsets(ast.Range{fromToken.Range[0], end}, sc.GetFirstToken(node), 1, false)
			}
		},

		"ImportExpression": func(n ast.Node) {
			node := n.(*ast.ImportExpression)
			openingParen := sc.GetFirstToken(node, linter.Skip(1))
			closingParen := sc.GetLastToken(node)
			parameterParens[openingParen] = true
			parameterParens[closingParen] = true
			offsets.setDesiredOffset(openingParen, sc.GetTokenBefore(openingParen), 0)
			addElementListIndent([]ast.Node{node.Source}, openingParen, closingParen, options.callExpressionArgs)
		},

		"MemberExpression, JSXMemberExpression, MetaProperty": func(node ast.Node) {
			var object, property ast.Node
			computed := false
			switch n := node.(type) {
			case *ast.MemberExpression:
				object, property, computed = n.Object, n.Property, n.Computed
			case *ast.JSXMemberExpression:
				object, property = n.Object, n.Property
			case *ast.MetaProperty:
				object, property = n.Meta, n.Property
			}
			firstNonObjectToken := sc.GetFirstTokenBetween(object, property, isNotClosingParen)
			secondNonObjectToken := sc.GetTokenAfter(firstNonObjectToken)
			objectParenCount := len(sc.GetTokensBetween(object, property, linter.Filter(astutils.IsClosingParenToken)))
			var firstObjectToken *linter.Token
			if objectParenCount > 0 {
				firstObjectToken = sc.GetTokenBefore(object, linter.Skip(objectParenCount-1))
			} else {
				firstObjectToken = sc.GetFirstToken(object)
			}
			lastObjectToken := sc.GetTokenBefore(firstNonObjectToken)
			firstPropertyToken := secondNonObjectToken
			if computed {
				firstPropertyToken = firstNonObjectToken
			}
			if computed {
				// The closing bracket is aligned with the opening bracket.
				offsets.setDesiredOffset(sc.GetLastToken(node), firstNonObjectToken, 0)
				offsets.setDesiredOffsets(property.GetRange(), firstNonObjectToken, 1, false)
			}
			// When the object ends on the line where the property starts, the
			// property is offset from the last token of the object, so that
			// the expression is not indented; otherwise from its first token:
			// foo
			//   .bar
			//   .baz
			offsetBase := firstObjectToken
			if lastObjectToken.Loc.End.Line == firstPropertyToken.Loc.Start.Line {
				offsetBase = lastObjectToken
			}
			if options.memberExpression.mode == "number" {
				offsets.setDesiredOffset(firstNonObjectToken, offsetBase, options.memberExpression.number)
				from := offsetBase
				if computed {
					from = firstNonObjectToken
				}
				offsets.setDesiredOffset(secondNonObjectToken, from, options.memberExpression.number)
			} else {
				// With "off", the dot and the first token of the property are
				// ignored, and the tokens of the property depend on them.
				offsets.ignoreToken(firstNonObjectToken)
				offsets.ignoreToken(secondNonObjectToken)
				offsets.setDesiredOffset(firstNonObjectToken, offsetBase, 0)
				offsets.setDesiredOffset(secondNonObjectToken, firstNonObjectToken, 0)
			}
		},

		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			// The arguments are indented only when there are parentheses.
			if len(node.Arguments) > 0 || (astutils.IsClosingParenToken(sc.GetLastToken(node)) && astutils.IsOpeningParenToken(sc.GetLastToken(node, linter.Skip(1)))) {
				addFunctionCallIndent(node, node.Callee, node.Arguments, false)
			}
		},

		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			if !node.Shorthand && !node.Method && node.Kind == "init" {
				colon := sc.GetFirstTokenBetween(node.Key, node.Value, linter.Filter(astutils.IsColonToken))
				offsets.ignoreToken(sc.GetTokenAfter(colon))
			}
		},

		"PropertyDefinition": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			firstToken := sc.GetFirstToken(node)
			maybeSemicolonToken := sc.GetLastToken(node)
			var keyLastToken *linter.Token
			if node.Computed {
				bracketTokenL := sc.GetTokenBefore(node.Key, linter.Filter(astutils.IsOpeningBracketToken))
				bracketTokenR := sc.GetTokenAfter(node.Key, isClosingBracket)
				keyLastToken = bracketTokenR
				if bracketTokenL != firstToken {
					offsets.setDesiredOffset(bracketTokenL, firstToken, 0)
				}
				offsets.setDesiredOffsets(ast.Range{bracketTokenL.Range[1], bracketTokenR.Range[0]}, bracketTokenL, 1, false)
				offsets.setDesiredOffset(bracketTokenR, bracketTokenL, 0)
			} else {
				idToken := sc.GetFirstToken(node.Key)
				keyLastToken = idToken
				if idToken != firstToken {
					offsets.setDesiredOffset(idToken, firstToken, 1)
				}
			}
			if node.Value != nil {
				eqToken := sc.GetTokenBefore(node.Value, linter.Filter(astutils.IsEqToken))
				valueToken := sc.GetTokenAfter(eqToken)
				offsets.setDesiredOffset(eqToken, keyLastToken, 1)
				offsets.setDesiredOffset(valueToken, eqToken, 1)
				if astutils.IsSemicolonToken(maybeSemicolonToken) {
					offsets.setDesiredOffset(maybeSemicolonToken, eqToken, 1)
				}
			} else if astutils.IsSemicolonToken(maybeSemicolonToken) {
				offsets.setDesiredOffset(maybeSemicolonToken, keyLastToken, 1)
			}
		},

		"StaticBlock": func(n ast.Node) {
			node := n.(*ast.StaticBlock)
			openingCurly := sc.GetFirstToken(node, linter.Skip(1))
			closingCurly := sc.GetLastToken(node)
			addElementListIndent(node.Body, openingCurly, closingCurly, options.staticBlockBody)
		},

		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			openingCurly := sc.GetTokenAfter(node.Discriminant, linter.Filter(astutils.IsOpeningBraceToken))
			closingCurly := sc.GetLastToken(node)
			offsets.setDesiredOffsets(ast.Range{openingCurly.Range[1], closingCurly.Range[0]}, openingCurly, options.switchCase, false)
			if len(node.Cases) > 0 {
				for _, token := range sc.GetTokensBetween(node.Cases[len(node.Cases)-1], closingCurly, linter.IncludeComments(), linter.Filter(astutils.IsCommentToken)) {
					offsets.ignoreToken(token)
				}
			}
		},

		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			if len(node.Consequent) == 1 && node.Consequent[0].Type() == "BlockStatement" {
				return
			}
			caseKeyword := sc.GetFirstToken(node)
			tokenAfterCurrentCase := sc.GetTokenAfter(node)
			offsets.setDesiredOffsets(ast.Range{caseKeyword.Range[1], tokenAfterCurrentCase.Range[0]}, caseKeyword, 1, false)
		},

		"TemplateLiteral": func(n ast.Node) {
			node := n.(*ast.TemplateLiteral)
			for index := range node.Expressions {
				previousQuasi := node.Quasis[index]
				nextQuasi := node.Quasis[index+1]
				var tokenToAlignFrom *linter.Token
				if previousQuasi.GetLoc().Start.Line == previousQuasi.GetLoc().End.Line {
					tokenToAlignFrom = sc.GetFirstToken(previousQuasi)
				}
				offsets.setDesiredOffsets(ast.Range{previousQuasi.GetRange()[1], nextQuasi.GetRange()[0]}, tokenToAlignFrom, 1, false)
				offsets.setDesiredOffset(sc.GetFirstToken(nextQuasi), tokenToAlignFrom, 0)
			}
		},

		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			variableIndent := 1
			kindOption, hasKind := options.variableDeclarator[node.Kind]
			if hasKind {
				variableIndent = indentLevel(kindOption)
			}
			firstToken := sc.GetFirstToken(node)
			lastToken := sc.GetLastToken(node)
			if hasKind && kindOption.mode == "first" {
				if len(node.Declarations) > 1 {
					addElementListIndent(node.Declarations, firstToken, lastToken, indentListOption{mode: "first"})
					return
				}
				variableIndent = 1
			}
			// When a declaration has declarators after its first line, the
			// tokens on its first line are offset as well (force), so that
			// var foo = {
			//     ok: true,
			//   },
			//   bar = 1;
			// is correct.
			force := node.Declarations[len(node.Declarations)-1].GetLoc().Start.Line > node.Loc.Start.Line
			offsets.setDesiredOffsets(node.Range, firstToken, variableIndent, force)
			if astutils.IsSemicolonToken(lastToken) {
				offsets.ignoreToken(lastToken)
			}
		},

		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init == nil {
				return
			}
			equalOperator := sc.GetTokenBefore(node.Init, isNotOpeningParen)
			tokenAfterOperator := sc.GetTokenAfter(equalOperator)
			offsets.ignoreToken(equalOperator)
			offsets.ignoreToken(tokenAfterOperator)
			offsets.setDesiredOffsets(ast.Range{tokenAfterOperator.Range[0], node.Range[1]}, equalOperator, 1, false)
			offsets.setDesiredOffset(equalOperator, sc.GetLastToken(node.ID), 0)
		},

		"JSXAttribute[value]": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			equalsToken := sc.GetFirstTokenBetween(node.Name, node.Value, punctuator("="))
			offsets.setDesiredOffsets(ast.Range{equalsToken.Range[0], node.Value.GetRange()[1]}, sc.GetFirstToken(node.Name), 1, false)
		},

		"JSXElement": func(n ast.Node) {
			node := n.(*ast.JSXElement)
			if node.ClosingElement != nil {
				addElementListIndent(node.Children, sc.GetFirstToken(node.OpeningElement), sc.GetFirstToken(node.ClosingElement), indentNumberOption(1))
			}
		},

		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			firstToken := sc.GetFirstToken(node)
			var closingToken *linter.Token
			if node.SelfClosing {
				closingToken = sc.GetLastToken(node, linter.Skip(1))
				offsets.setDesiredOffset(sc.GetLastToken(node), closingToken, 0)
			} else {
				closingToken = sc.GetLastToken(node)
			}
			// Upstream passes no offset here; its undefined offset gives an
			// indentation of 0 levels.
			offsets.setDesiredOffsets(node.Name.GetRange(), sc.GetFirstToken(node), 0, false)
			addElementListIndent(node.Attributes, firstToken, closingToken, indentNumberOption(1))
		},

		"JSXClosingElement": func(n ast.Node) {
			node := n.(*ast.JSXClosingElement)
			offsets.setDesiredOffsets(node.Name.GetRange(), sc.GetFirstToken(node), 1, false)
		},

		"JSXFragment": func(n ast.Node) {
			node := n.(*ast.JSXFragment)
			addElementListIndent(node.Children, sc.GetFirstToken(node.OpeningFragment), sc.GetFirstToken(node.ClosingFragment), indentNumberOption(1))
		},

		"JSXOpeningFragment": func(node ast.Node) {
			firstToken := sc.GetFirstToken(node)
			closingToken := sc.GetLastToken(node)
			offsets.setDesiredOffsets(node.GetRange(), firstToken, 1, false)
			offsets.matchOffsetOf(firstToken, closingToken)
		},

		"JSXClosingFragment": func(node ast.Node) {
			firstToken := sc.GetFirstToken(node)
			slashToken := sc.GetLastToken(node, linter.Skip(1))
			closingToken := sc.GetLastToken(node)
			tokenToMatch := closingToken
			if astutils.IsTokenOnSameLine(slashToken, closingToken) {
				tokenToMatch = slashToken
			}
			offsets.setDesiredOffsets(node.GetRange(), firstToken, 1, false)
			offsets.matchOffsetOf(firstToken, tokenToMatch)
		},

		"JSXExpressionContainer": curlyContents,

		"JSXSpreadAttribute": curlyContents,

		"*": func(node ast.Node) {
			// The children of every node are indented at least as much as its
			// first token.
			firstToken := sc.GetFirstToken(node)
			if firstToken != nil && !ignoredNodeFirstTokens[firstToken] {
				offsets.setDesiredOffsets(node.GetRange(), firstToken, 0, false)
			}
		},
	}

	// The offset listeners run after traversal, in the order of the calls,
	// once the ignored nodes are known: a node can match several selectors,
	// and one of ignoredNodes may match a node after another listener of
	// the node has run.
	type queuedCall struct {
		listener func(ast.Node)
		node     ast.Node
	}
	var listenerCallQueue []queuedCall
	listeners := linter.Listeners{}
	for selector, listener := range baseOffsetListeners {
		listeners[selector] = func(node ast.Node) {
			listenerCallQueue = append(listenerCallQueue, queuedCall{listener, node})
		}
	}

	ignoredNodes := map[ast.Node]bool{}
	var ignoredNodeOrder []ast.Node
	addToIgnoredNodes := func(node ast.Node) {
		if !ignoredNodes[node] {
			ignoredNodes[node] = true
			ignoredNodeOrder = append(ignoredNodeOrder, node)
		}
		if token := sc.GetFirstToken(node); token != nil {
			ignoredNodeFirstTokens[token] = true
		}
	}
	for _, selector := range options.ignoredNodes {
		listeners[selector] = addToIgnoredNodes
	}

	listeners["*:exit"] = func(node ast.Node) {
		// The children of a node of a nonstandard type cannot be offset, so
		// it is ignored.
		if !indentKnownNodes[node.Type()] {
			addToIgnoredNodes(node)
		}
	}
	listeners["Program:exit"] = func(ast.Node) {
		if options.ignoreComments {
			for _, comment := range sc.GetAllComments() {
				offsets.ignoreToken(comment)
			}
		}
		for _, call := range listenerCallQueue {
			if !ignoredNodes[call.node] {
				call.listener(call.node)
			}
		}
		// The tokens of ignored nodes keep their indentation.
		for _, node := range ignoredNodeOrder {
			ignoreNode(node)
		}
		addParensIndent(sc.Tokens())

		// precedingTokens maps each comment to the token before it, since
		// getTokenBefore does not take a comment.
		precedingTokens := map[*linter.Token]*linter.Token{}
		for _, comment := range sc.GetAllComments() {
			tokenOrCommentBefore := sc.GetTokenBefore(comment, linter.IncludeComments())
			hasToken := tokenOrCommentBefore
			if preceding, ok := precedingTokens[tokenOrCommentBefore]; ok && tokenOrCommentBefore != nil {
				hasToken = preceding
			}
			precedingTokens[comment] = hasToken
		}

		for i := 1; i < len(sc.Lines)+1; i++ {
			firstTokenOfLine, ok := tokenInfo.firstTokensByLineNumber[i]
			if !ok {
				// Blank lines are not checked.
				continue
			}
			if firstTokenOfLine.Loc.Start.Line != i {
				// A token that spans lines is checked on its first line only.
				continue
			}
			if astutils.IsCommentToken(firstTokenOfLine) {
				tokenBefore := precedingTokens[firstTokenOfLine]
				var tokenAfter *linter.Token
				if tokenBefore != nil {
					tokenAfter = sc.GetTokenAfter(tokenBefore)
				} else if tokens := sc.Tokens(); len(tokens) > 0 {
					tokenAfter = tokens[0]
				}
				mayAlignWithBefore := tokenBefore != nil && !hasBlankLinesBetween(tokenBefore, firstTokenOfLine)
				mayAlignWithAfter := tokenAfter != nil && !hasBlankLinesBetween(firstTokenOfLine, tokenAfter)

				// A comment before a line that starts with a semicolon is
				// aligned with the semicolon:
				// let foo
				// // comment
				// ;(async () => {})()
				if tokenAfter != nil && astutils.IsSemicolonToken(tokenAfter) && !astutils.IsTokenOnSameLine(firstTokenOfLine, tokenAfter) {
					offsets.setDesiredOffset(firstTokenOfLine, tokenAfter, 0)
				}
				// A comment with the indentation of the token before or after
				// it is not reported.
				if (mayAlignWithBefore && validateTokenIndent(firstTokenOfLine, offsets.getDesiredIndent(tokenBefore))) ||
					(mayAlignWithAfter && validateTokenIndent(firstTokenOfLine, offsets.getDesiredIndent(tokenAfter))) {
					continue
				}
			}
			if validateTokenIndent(firstTokenOfLine, offsets.getDesiredIndent(firstTokenOfLine)) {
				continue
			}
			report(firstTokenOfLine, offsets.getDesiredIndent(firstTokenOfLine))
		}
	}
	return listeners
}

// indentLoopBody returns the body of a loop or with statement.
func indentLoopBody(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.DoWhileStatement:
		return n.Body
	case *ast.WhileStatement:
		return n.Body
	case *ast.ForInStatement:
		return n.Body
	case *ast.ForOfStatement:
		return n.Body
	case *ast.WithStatement:
		return n.Body
	case *ast.ForStatement:
		return n.Body
	}
	return nil
}
