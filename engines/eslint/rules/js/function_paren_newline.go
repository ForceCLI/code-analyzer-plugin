package js

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// functionParenNewline ports function-paren-newline.
func functionParenNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	rawOption := ctx.Option(0)
	if rawOption == nil || rawOption == "" {
		rawOption = "multiline"
	}
	multilineOption := rawOption == "multiline"
	multilineArgumentsOption := rawOption == "multiline-arguments"
	consistentOption := rawOption == "consistent"
	// minItems is NaN when an object option has no minItems: upstream
	// compares the count with undefined, which is false.
	minItems := math.NaN()
	switch v := rawOption.(type) {
	case map[string]any:
		if n, ok := v["minItems"].(float64); ok {
			minItems = n
		}
	case string:
		switch v {
		case "always":
			minItems = 0
		case "never":
			minItems = math.Inf(1)
		}
	}

	shouldHaveNewlines := func(elements []ast.Node, hasLeftNewline bool) bool {
		if multilineArgumentsOption && len(elements) == 1 {
			return hasLeftNewline
		}
		if multilineOption || multilineArgumentsOption {
			for i := 0; i < len(elements)-1; i++ {
				if elements[i].GetLoc().End.Line != elements[i+1].GetLoc().Start.Line {
					return true
				}
			}
			return false
		}
		if consistentOption {
			return hasLeftNewline
		}
		return float64(len(elements)) >= minItems
	}

	validateParens := func(leftParen, rightParen *linter.Token, elements []ast.Node) {
		tokenAfterLeftParen := sc.GetTokenAfter(leftParen)
		tokenBeforeRightParen := sc.GetTokenBefore(rightParen)
		hasLeftNewline := !astutils.IsTokenOnSameLine(leftParen, tokenAfterLeftParen)
		hasRightNewline := !astutils.IsTokenOnSameLine(tokenBeforeRightParen, rightParen)
		needsNewlines := shouldHaveNewlines(elements, hasLeftNewline)

		if hasLeftNewline && !needsNewlines {
			ctx.Report(linter.ReportDescriptor{
				Node:      leftParen,
				MessageID: "unexpectedAfter",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// No fix when a comment is between the ( and the first element.
					if strings.TrimSpace(sc.Slice(leftParen.Range[1], tokenAfterLeftParen.Range[0])) != "" {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{leftParen.Range[1], tokenAfterLeftParen.Range[0]}))
				},
			})
		} else if !hasLeftNewline && needsNewlines {
			ctx.Report(linter.ReportDescriptor{
				Node:      leftParen,
				MessageID: "expectedAfter",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(leftParen, "\n"))
				},
			})
		}

		if hasRightNewline && !needsNewlines {
			ctx.Report(linter.ReportDescriptor{
				Node:      rightParen,
				MessageID: "unexpectedBefore",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// No fix when a comment is between the last element and the ).
					if strings.TrimSpace(sc.Slice(tokenBeforeRightParen.Range[1], rightParen.Range[0])) != "" {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{tokenBeforeRightParen.Range[1], rightParen.Range[0]}))
				},
			})
		} else if !hasRightNewline && needsNewlines {
			ctx.Report(linter.ReportDescriptor{
				Node:      rightParen,
				MessageID: "expectedBefore",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(rightParen, "\n"))
				},
			})
		}
	}

	validateArguments := func(leftParen *linter.Token, elements []ast.Node) {
		tokenAfterLeftParen := sc.GetTokenAfter(leftParen)
		hasLeftNewline := !astutils.IsTokenOnSameLine(leftParen, tokenAfterLeftParen)
		needsNewlines := shouldHaveNewlines(elements, hasLeftNewline)
		for i := 0; i <= len(elements)-2; i++ {
			currentElement := elements[i]
			nextElement := elements[i+1]
			hasNewLine := currentElement.GetLoc().End.Line != nextElement.GetLoc().Start.Line
			if !hasNewLine && needsNewlines {
				ctx.Report(linter.ReportDescriptor{
					Node:      currentElement,
					MessageID: "expectedBetween",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextBefore(nextElement, "\n"))
					},
				})
			}
		}
	}

	// functionParens returns the parentheses of the parameters of a
	// function whose opening parenthesis is firstToken.
	functionParens := func(params []ast.Node, firstToken *linter.Token) (*linter.Token, *linter.Token) {
		leftParen := firstToken
		var rightParen *linter.Token
		if len(params) > 0 {
			rightParen = sc.GetTokenAfter(params[len(params)-1], linter.Filter(astutils.IsClosingParenToken))
		} else {
			rightParen = sc.GetTokenAfter(leftParen)
		}
		return leftParen, rightParen
	}

	check := func(n ast.Node) {
		var leftParen, rightParen *linter.Token
		var params []ast.Node
		switch node := n.(type) {
		case *ast.NewExpression:
			params = node.Arguments
			if len(node.Arguments) == 0 && !(astutils.IsOpeningParenToken(sc.GetLastToken(node, linter.Skip(1))) &&
				astutils.IsClosingParenToken(sc.GetLastToken(node)) &&
				node.Callee.GetRange()[1] < node.Range[1]) {
				// new Foo without parentheses.
				return
			}
			leftParen = sc.GetTokenAfter(node.Callee, linter.Filter(astutils.IsOpeningParenToken))
			rightParen = sc.GetLastToken(node)
		case *ast.CallExpression:
			params = node.Arguments
			leftParen = sc.GetTokenAfter(node.Callee, linter.Filter(astutils.IsOpeningParenToken))
			rightParen = sc.GetLastToken(node)
		case *ast.FunctionDeclaration:
			params = node.Params
			leftParen, rightParen = functionParens(params, sc.GetFirstToken(node, linter.Filter(astutils.IsOpeningParenToken)))
		case *ast.FunctionExpression:
			params = node.Params
			leftParen, rightParen = functionParens(params, sc.GetFirstToken(node, linter.Filter(astutils.IsOpeningParenToken)))
		case *ast.ArrowFunctionExpression:
			params = node.Params
			skip := 0
			if node.Async {
				skip = 1
			}
			firstToken := sc.GetFirstToken(node, linter.Skip(skip))
			if !astutils.IsOpeningParenToken(firstToken) {
				// A single parameter without parentheses.
				return
			}
			leftParen, rightParen = functionParens(params, firstToken)
		case *ast.ImportExpression:
			params = []ast.Node{node.Source}
			leftParen = sc.GetFirstToken(node, linter.Skip(1))
			rightParen = sc.GetLastToken(node)
		default:
			return
		}
		validateParens(leftParen, rightParen, params)
		if multilineArgumentsOption {
			validateArguments(leftParen, params)
		}
	}

	return linter.Listeners{
		"ArrowFunctionExpression": check,
		"CallExpression":          check,
		"FunctionDeclaration":     check,
		"FunctionExpression":      check,
		"ImportExpression":        check,
		"NewExpression":           check,
	}
}
