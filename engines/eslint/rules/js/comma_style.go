package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// commaStyle ports comma-style.
func commaStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	style, _ := ctx.Option(0).(string)
	if style == "" {
		style = "last"
	}
	exceptions := map[string]bool{
		"ArrayPattern":            true,
		"ArrowFunctionExpression": true,
		"CallExpression":          true,
		"FunctionDeclaration":     true,
		"FunctionExpression":      true,
		"ImportDeclaration":       true,
		"ObjectPattern":           true,
		"NewExpression":           true,
	}
	if len(ctx.Options) == 2 {
		if userExceptions, ok := ctx.ObjectOption(1)["exceptions"].(map[string]any); ok {
			for key, value := range userExceptions {
				exceptions[key] = value == true
			}
		}
	}

	getReplacedText := func(styleType, text string) string {
		switch styleType {
		case "between":
			// LINEBREAK_MATCHER is not global: only the first line break
			// is removed.
			if loc := astutils.LineBreakPattern.FindStringIndex(text); loc != nil {
				text = text[:loc[0]] + text[loc[1]:]
			}
			return "," + text
		case "first":
			return text + ","
		case "last":
			return "," + text
		}
		return ""
	}

	getFixerFunction := func(styleType string, previousItemToken, commaToken, currentItemToken *linter.Token) func(*linter.RuleFixer) []linter.Fix {
		text := sc.Slice(previousItemToken.Range[1], commaToken.Range[0]) + sc.Slice(commaToken.Range[1], currentItemToken.Range[0])
		r := ast.Range{previousItemToken.Range[1], currentItemToken.Range[0]}
		return func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.ReplaceTextRange(r, getReplacedText(styleType, text)))
		}
	}

	validateCommaItemSpacing := func(previousItemToken, commaToken, currentItemToken *linter.Token, reportItem linter.Locatable) {
		commaOnLineOfCurrent := astutils.IsTokenOnSameLine(commaToken, currentItemToken)
		commaOnLineOfPrevious := astutils.IsTokenOnSameLine(previousItemToken, commaToken)
		switch {
		case commaOnLineOfCurrent && commaOnLineOfPrevious:
		case !commaOnLineOfCurrent && !commaOnLineOfPrevious:
			styleType := "between"
			if comments := sc.GetCommentsAfter(commaToken); len(comments) > 0 && comments[0].Type == "Block" && astutils.IsTokenOnSameLine(commaToken, comments[0]) {
				styleType = style
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      reportItem,
				Loc:       linter.LocOf(commaToken.Loc),
				MessageID: "unexpectedLineBeforeAndAfterComma",
				Fix:       getFixerFunction(styleType, previousItemToken, commaToken, currentItemToken),
			})
		case style == "first" && !commaOnLineOfCurrent:
			ctx.Report(linter.ReportDescriptor{
				Node:      reportItem,
				Loc:       linter.LocOf(commaToken.Loc),
				MessageID: "expectedCommaFirst",
				Fix:       getFixerFunction(style, previousItemToken, commaToken, currentItemToken),
			})
		case style == "last" && commaOnLineOfCurrent:
			ctx.Report(linter.ReportDescriptor{
				Node:      reportItem,
				Loc:       linter.LocOf(commaToken.Loc),
				MessageID: "expectedCommaLast",
				Fix:       getFixerFunction(style, previousItemToken, commaToken, currentItemToken),
			})
		}
	}

	validateComma := func(node ast.Node, items []ast.Node) {
		_, isArrayExpression := node.(*ast.ArrayExpression)
		_, isArrayPattern := node.(*ast.ArrayPattern)
		arrayLiteral := isArrayExpression || isArrayPattern
		if len(items) <= 1 && !arrayLiteral {
			return
		}
		// The token before the first item is the opening token of the
		// node.
		previousItemToken := sc.GetFirstToken(node)
		for _, item := range items {
			var commaToken, currentItemToken *linter.Token
			var reportItem linter.Locatable
			if item != nil {
				commaToken = sc.GetTokenBefore(item)
				currentItemToken = sc.GetFirstToken(item)
				reportItem = item
			} else {
				commaToken = previousItemToken
				currentItemToken = sc.GetTokenAfter(commaToken)
				reportItem = currentItemToken
			}
			if astutils.IsCommaToken(commaToken) {
				validateCommaItemSpacing(previousItemToken, commaToken, currentItemToken, reportItem)
			}
			if item != nil {
				tokenAfterItem := sc.GetTokenAfter(item, linter.Filter(astutils.Not(astutils.IsClosingParenToken)))
				if tokenAfterItem != nil {
					previousItemToken = sc.GetTokenBefore(tokenAfterItem)
				} else {
					tokens := sc.Tokens()
					previousItemToken = tokens[len(tokens)-1]
				}
			} else {
				previousItemToken = currentItemToken
			}
		}
		// An array with an empty last item, such as [ 1, 2, ], has two
		// items in the tree; its trailing comma is checked here.
		if arrayLiteral {
			lastToken := sc.GetLastToken(node)
			nextToLastToken := sc.GetTokenBefore(lastToken)
			if astutils.IsCommaToken(nextToLastToken) {
				validateCommaItemSpacing(sc.GetTokenBefore(nextToLastToken), nextToLastToken, lastToken, lastToken)
			}
		}
	}

	listeners := linter.Listeners{}
	add := func(nodeType string, items func(ast.Node) []ast.Node) {
		if exceptions[nodeType] {
			return
		}
		listeners[nodeType] = func(node ast.Node) {
			validateComma(node, items(node))
		}
	}
	add("VariableDeclaration", func(n ast.Node) []ast.Node { return n.(*ast.VariableDeclaration).Declarations })
	add("ObjectExpression", func(n ast.Node) []ast.Node { return n.(*ast.ObjectExpression).Properties })
	add("ObjectPattern", func(n ast.Node) []ast.Node { return n.(*ast.ObjectPattern).Properties })
	add("ArrayExpression", func(n ast.Node) []ast.Node { return n.(*ast.ArrayExpression).Elements })
	add("ArrayPattern", func(n ast.Node) []ast.Node { return n.(*ast.ArrayPattern).Elements })
	add("FunctionDeclaration", astutils.FunctionParams)
	add("FunctionExpression", astutils.FunctionParams)
	add("ArrowFunctionExpression", astutils.FunctionParams)
	add("CallExpression", func(n ast.Node) []ast.Node { return n.(*ast.CallExpression).Arguments })
	add("ImportDeclaration", func(n ast.Node) []ast.Node { return n.(*ast.ImportDeclaration).Specifiers })
	add("NewExpression", func(n ast.Node) []ast.Node { return n.(*ast.NewExpression).Arguments })
	return listeners
}
