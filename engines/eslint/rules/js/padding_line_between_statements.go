package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	paddingLineBetweenStatementsPaddingLineSequence = optionRegExp(`^(\s*?[\r\n  ])\s*[\r\n  ](\s*;?)$`, "u")
	paddingLineBetweenStatementsCJSExport           = optionRegExp(`^(?:module\s*\.\s*)?exports(?:\s*\.|\s*\[|$)`, "u")
	paddingLineBetweenStatementsCJSImport           = optionRegExp(`^require\(`, "u")
)

// paddingLineBetweenStatementsTester decides whether a statement is of a
// statement type of the options.
type paddingLineBetweenStatementsTester func(node ast.Node, sc *linter.SourceCode) bool

func paddingLineBetweenStatementsKeyword(keyword string) paddingLineBetweenStatementsTester {
	return func(node ast.Node, sc *linter.SourceCode) bool {
		return sc.GetFirstToken(node).Value == keyword
	}
}

func paddingLineBetweenStatementsSinglelineKeyword(keyword string) paddingLineBetweenStatementsTester {
	return func(node ast.Node, sc *linter.SourceCode) bool {
		return node.GetLoc().Start.Line == node.GetLoc().End.Line && sc.GetFirstToken(node).Value == keyword
	}
}

func paddingLineBetweenStatementsMultilineKeyword(keyword string) paddingLineBetweenStatementsTester {
	return func(node ast.Node, sc *linter.SourceCode) bool {
		return node.GetLoc().Start.Line != node.GetLoc().End.Line && sc.GetFirstToken(node).Value == keyword
	}
}

func paddingLineBetweenStatementsNodeType(typ string) paddingLineBetweenStatementsTester {
	return func(node ast.Node, _ *linter.SourceCode) bool {
		return node.Type() == typ
	}
}

// paddingLineBetweenStatementsIsIIFE reports whether a statement is an
// immediately invoked function expression, optionally behind a unary
// operator.
func paddingLineBetweenStatementsIsIIFE(node ast.Node) bool {
	statement, ok := node.(*ast.ExpressionStatement)
	if !ok {
		return false
	}
	call := astutils.SkipChainExpression(statement.Expression)
	if unary, ok := call.(*ast.UnaryExpression); ok {
		call = astutils.SkipChainExpression(unary.Argument)
	}
	c, ok := call.(*ast.CallExpression)
	return ok && astutils.IsFunction(c.Callee)
}

// paddingLineBetweenStatementsIsBlockLike reports whether a statement ends
// with a block: a do-while statement with a block body, an IIFE, or a
// statement whose last token (before a semicolon) closes a block or a
// switch statement.
func paddingLineBetweenStatementsIsBlockLike(sc *linter.SourceCode, node ast.Node) bool {
	if doWhile, ok := node.(*ast.DoWhileStatement); ok && doWhile.Body.Type() == "BlockStatement" {
		return true
	}
	// An IIFE is block-like, as in JSCS's disallowPaddingNewLinesAfterBlocks.
	if paddingLineBetweenStatementsIsIIFE(node) {
		return true
	}
	lastToken := sc.GetLastToken(node, linter.Filter(astutils.Not(astutils.IsSemicolonToken)))
	if lastToken == nil || !astutils.IsClosingBraceToken(lastToken) {
		return false
	}
	belongingNode := sc.GetNodeByRangeIndex(lastToken.Range[0])
	return belongingNode != nil && (belongingNode.Type() == "BlockStatement" || belongingNode.Type() == "SwitchStatement")
}

func paddingLineBetweenStatementsIsExpression(node ast.Node) bool {
	return node.Type() == "ExpressionStatement" && !astutils.IsDirective(node)
}

// paddingLineBetweenStatementsTypes are the statement types of the options.
var paddingLineBetweenStatementsTypes = map[string]paddingLineBetweenStatementsTester{
	"*": func(ast.Node, *linter.SourceCode) bool { return true },
	"block-like": func(node ast.Node, sc *linter.SourceCode) bool {
		return paddingLineBetweenStatementsIsBlockLike(sc, node)
	},
	"cjs-export": func(node ast.Node, sc *linter.SourceCode) bool {
		statement, ok := node.(*ast.ExpressionStatement)
		if !ok {
			return false
		}
		assignment, ok := statement.Expression.(*ast.AssignmentExpression)
		return ok && jsTest(paddingLineBetweenStatementsCJSExport, sc.GetText(assignment.Left))
	},
	"cjs-import": func(node ast.Node, sc *linter.SourceCode) bool {
		declaration, ok := node.(*ast.VariableDeclaration)
		if !ok || len(declaration.Declarations) == 0 {
			return false
		}
		init := declaration.Declarations[0].(*ast.VariableDeclarator).Init
		return init != nil && jsTest(paddingLineBetweenStatementsCJSImport, sc.GetText(init))
	},
	"directive": func(node ast.Node, _ *linter.SourceCode) bool { return astutils.IsDirective(node) },
	"expression": func(node ast.Node, _ *linter.SourceCode) bool {
		return paddingLineBetweenStatementsIsExpression(node)
	},
	"iife": func(node ast.Node, _ *linter.SourceCode) bool { return paddingLineBetweenStatementsIsIIFE(node) },
	"multiline-block-like": func(node ast.Node, sc *linter.SourceCode) bool {
		return node.GetLoc().Start.Line != node.GetLoc().End.Line && paddingLineBetweenStatementsIsBlockLike(sc, node)
	},
	"multiline-expression": func(node ast.Node, _ *linter.SourceCode) bool {
		return node.GetLoc().Start.Line != node.GetLoc().End.Line && paddingLineBetweenStatementsIsExpression(node)
	},
	"multiline-const":  paddingLineBetweenStatementsMultilineKeyword("const"),
	"multiline-let":    paddingLineBetweenStatementsMultilineKeyword("let"),
	"multiline-var":    paddingLineBetweenStatementsMultilineKeyword("var"),
	"singleline-const": paddingLineBetweenStatementsSinglelineKeyword("const"),
	"singleline-let":   paddingLineBetweenStatementsSinglelineKeyword("let"),
	"singleline-var":   paddingLineBetweenStatementsSinglelineKeyword("var"),
	"block":            paddingLineBetweenStatementsNodeType("BlockStatement"),
	"empty":            paddingLineBetweenStatementsNodeType("EmptyStatement"),
	"function":         paddingLineBetweenStatementsNodeType("FunctionDeclaration"),
	"break":            paddingLineBetweenStatementsKeyword("break"),
	"case":             paddingLineBetweenStatementsKeyword("case"),
	"class":            paddingLineBetweenStatementsKeyword("class"),
	"const":            paddingLineBetweenStatementsKeyword("const"),
	"continue":         paddingLineBetweenStatementsKeyword("continue"),
	"debugger":         paddingLineBetweenStatementsKeyword("debugger"),
	"default":          paddingLineBetweenStatementsKeyword("default"),
	"do":               paddingLineBetweenStatementsKeyword("do"),
	"export":           paddingLineBetweenStatementsKeyword("export"),
	"for":              paddingLineBetweenStatementsKeyword("for"),
	"if":               paddingLineBetweenStatementsKeyword("if"),
	"import":           paddingLineBetweenStatementsKeyword("import"),
	"let":              paddingLineBetweenStatementsKeyword("let"),
	"return":           paddingLineBetweenStatementsKeyword("return"),
	"switch":           paddingLineBetweenStatementsKeyword("switch"),
	"throw":            paddingLineBetweenStatementsKeyword("throw"),
	"try":              paddingLineBetweenStatementsKeyword("try"),
	"var":              paddingLineBetweenStatementsKeyword("var"),
	"while":            paddingLineBetweenStatementsKeyword("while"),
	"with":             paddingLineBetweenStatementsKeyword("with"),
}

// paddingLineBetweenStatementsActualLastToken returns the last token of a
// statement, or the token before its semicolon when the semicolon is at
// the start of the next line (semicolon-less style).
func paddingLineBetweenStatementsActualLastToken(sc *linter.SourceCode, node ast.Node) *linter.Token {
	semiToken := sc.GetLastToken(node)
	prevToken := sc.GetTokenBefore(semiToken)
	nextToken := sc.GetTokenAfter(semiToken)
	isSemicolonLessStyle := prevToken != nil && nextToken != nil &&
		prevToken.Range[0] >= node.GetRange()[0] &&
		astutils.IsSemicolonToken(semiToken) &&
		semiToken.Loc.Start.Line != prevToken.Loc.End.Line &&
		semiToken.Loc.End.Line == nextToken.Loc.Start.Line
	if isSemicolonLessStyle {
		return prevToken
	}
	return semiToken
}

// paddingLineBetweenStatements ports padding-line-between-statements.
func paddingLineBetweenStatements(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode

	type configure struct {
		blankLine  string
		prev, next any
	}
	var configureList []configure
	for _, option := range ctx.Options {
		o, _ := option.(map[string]any)
		blankLine, _ := o["blankLine"].(string)
		configureList = append(configureList, configure{blankLine: blankLine, prev: o["prev"], next: o["next"]})
	}

	type scope struct {
		upper    *scope
		prevNode ast.Node
	}
	var scopeInfo *scope
	enterScope := func(ast.Node) {
		scopeInfo = &scope{upper: scopeInfo}
	}
	exitScope := func(ast.Node) {
		scopeInfo = scopeInfo.upper
	}

	var match func(node ast.Node, typ any) bool
	match = func(node ast.Node, typ any) bool {
		inner := node
		for {
			labeled, ok := inner.(*ast.LabeledStatement)
			if !ok {
				break
			}
			inner = labeled.Body
		}
		if types, ok := typ.([]any); ok {
			for _, t := range types {
				if match(inner, t) {
					return true
				}
			}
			return false
		}
		name, _ := typ.(string)
		return paddingLineBetweenStatementsTypes[name](inner, sc)
	}
	getPaddingType := func(prevNode, nextNode ast.Node) string {
		for i := len(configureList) - 1; i >= 0; i-- {
			c := configureList[i]
			if match(prevNode, c.prev) && match(nextNode, c.next) {
				return c.blankLine
			}
		}
		return "any"
	}
	getPaddingLineSequences := func(prevNode, nextNode ast.Node) [][2]*linter.Token {
		var pairs [][2]*linter.Token
		prevToken := paddingLineBetweenStatementsActualLastToken(sc, prevNode)
		if nextNode.GetLoc().Start.Line-prevToken.Loc.End.Line >= 2 {
			for {
				token := sc.GetTokenAfter(prevToken, linter.IncludeComments())
				if token.Loc.Start.Line-prevToken.Loc.End.Line >= 2 {
					pairs = append(pairs, [2]*linter.Token{prevToken, token})
				}
				prevToken = token
				if prevToken.Range[0] >= nextNode.GetRange()[0] {
					break
				}
			}
		}
		return pairs
	}
	verifyForNever := func(nextNode ast.Node, paddingLines [][2]*linter.Token) {
		if len(paddingLines) == 0 {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      nextNode,
			MessageID: "unexpectedBlankLine",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if len(paddingLines) >= 2 {
					return nil
				}
				start := paddingLines[0][0].Range[1]
				end := paddingLines[0][1].Range[0]
				text := sc.Slice(start, end)
				if m := jsExec(paddingLineBetweenStatementsPaddingLineSequence, text); m != nil {
					trailingSpaces, _ := m.GroupString(1)
					indentSpaces, _ := m.GroupString(2)
					text = trailingSpaces + indentSpaces
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{start, end}, text))
			},
		})
	}
	verifyForAlways := func(prevNode, nextNode ast.Node, paddingLines [][2]*linter.Token) {
		if len(paddingLines) > 0 {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      nextNode,
			MessageID: "expectedBlankLine",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				prevToken := paddingLineBetweenStatementsActualLastToken(sc, prevNode)
				var nextToken linter.Locatable = nextNode
				// Comments on the line of the previous statement stay on
				// that line; the blank line goes after the last of them.
				if token := sc.GetFirstTokenBetween(prevToken, nextNode, linter.IncludeComments(), linter.Filter(func(token *linter.Token) bool {
					if astutils.IsTokenOnSameLine(prevToken, token) {
						prevToken = token
						return false
					}
					return true
				})); token != nil {
					nextToken = token
				}
				insertText := "\n"
				if astutils.IsTokenOnSameLine(prevToken, nextToken) {
					insertText = "\n\n"
				}
				return linter.Fixes(f.InsertTextAfter(prevToken, insertText))
			},
		})
	}
	verify := func(node ast.Node) {
		parentType := node.GetParent().Type()
		if !astutils.StatementListParents[parentType] && parentType != "SwitchStatement" {
			return
		}
		if prevNode := scopeInfo.prevNode; prevNode != nil {
			paddingLines := getPaddingLineSequences(prevNode, node)
			switch getPaddingType(prevNode, node) {
			case "never":
				verifyForNever(node, paddingLines)
			case "always":
				verifyForAlways(prevNode, node, paddingLines)
			}
		}
		scopeInfo.prevNode = node
	}

	return linter.Listeners{
		"Program":              enterScope,
		"BlockStatement":       enterScope,
		"SwitchStatement":      enterScope,
		"StaticBlock":          enterScope,
		"Program:exit":         exitScope,
		"BlockStatement:exit":  exitScope,
		"SwitchStatement:exit": exitScope,
		"StaticBlock:exit":     exitScope,
		":statement":           verify,
		"SwitchCase":           func(node ast.Node) { verify(node); enterScope(node) },
		"SwitchCase:exit":      exitScope,
	}
}
