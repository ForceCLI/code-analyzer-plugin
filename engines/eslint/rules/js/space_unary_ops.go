package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// spaceUnaryOps ports space-unary-ops.
func spaceUnaryOps(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	words, nonwords := true, false
	if ctx.Option(0) != nil {
		// Without the option, upstream uses { words: true, nonwords: false };
		// with it, the schema's defaults fill in the missing properties.
		words = optionBool(options, "words", false)
		nonwords = optionBool(options, "nonwords", false)
	}
	overrides, _ := options["overrides"].(map[string]any)
	override := func(operator string) (enforce, exists bool) {
		v, ok := overrides[operator]
		if !ok {
			return false, false
		}
		b, _ := v.(bool)
		return b, true
	}

	verifyWordHasSpaces := func(node ast.Node, first, second *linter.Token, word string) {
		if second.Range[0] == first.Range[1] {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "wordOperator",
				Data:      map[string]any{"word": word},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(first, " "))
				},
			})
		}
	}
	verifyWordDoesntHaveSpaces := func(node ast.Node, first, second *linter.Token, word string) {
		if astutils.CanTokensBeAdjacent(astutils.TokenOf(first), astutils.TokenOf(second)) && second.Range[0] > first.Range[1] {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedAfterWord",
				Data:      map[string]any{"word": word},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{first.Range[1], second.Range[0]}))
				},
			})
		}
	}
	checkUnaryWordOperatorForSpaces := func(node ast.Node, first, second *linter.Token, word string) {
		if enforce, ok := override(word); ok {
			if enforce {
				verifyWordHasSpaces(node, first, second, word)
			} else {
				verifyWordDoesntHaveSpaces(node, first, second, word)
			}
		} else if words {
			verifyWordHasSpaces(node, first, second, word)
		} else {
			verifyWordDoesntHaveSpaces(node, first, second, word)
		}
	}

	isFirstBangInBangBangExpression := func(node ast.Node) bool {
		u, ok := node.(*ast.UnaryExpression)
		if !ok {
			return false
		}
		arg, ok := u.Argument.(*ast.UnaryExpression)
		return ok && arg.Operator == "!"
	}
	verifyNonWordsHaveSpaces := func(node ast.Node, prefix bool, first, second *linter.Token) {
		if prefix {
			if isFirstBangInBangBangExpression(node) {
				return
			}
			if first.Range[1] == second.Range[0] {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "operator",
					Data:      map[string]any{"operator": first.Value},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(first, " "))
					},
				})
			}
		} else if first.Range[1] == second.Range[0] {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "beforeUnaryExpressions",
				Data:      map[string]any{"token": second.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(second, " "))
				},
			})
		}
	}
	verifyNonWordsDontHaveSpaces := func(node ast.Node, prefix bool, first, second *linter.Token) {
		if prefix {
			if second.Range[0] > first.Range[1] {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "unexpectedAfter",
					Data:      map[string]any{"operator": first.Value},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if astutils.CanTokensBeAdjacent(astutils.TokenOf(first), astutils.TokenOf(second)) {
							return linter.Fixes(f.RemoveRange(ast.Range{first.Range[1], second.Range[0]}))
						}
						return nil
					},
				})
			}
		} else if second.Range[0] > first.Range[1] {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedBefore",
				Data:      map[string]any{"operator": second.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{first.Range[1], second.Range[0]}))
				},
			})
		}
	}

	checkForSpaces := func(node ast.Node) {
		prefix := false
		isNew := false
		switch n := node.(type) {
		case *ast.UnaryExpression:
			prefix = n.Prefix
		case *ast.UpdateExpression:
			prefix = n.Prefix
		case *ast.NewExpression:
			isNew = true
		}
		var tokens []*linter.Token
		if _, ok := node.(*ast.UpdateExpression); ok && !prefix {
			tokens = sc.GetLastTokens(node, linter.Count(2))
		} else {
			tokens = sc.GetFirstTokens(node, linter.Count(2))
		}
		first, second := tokens[0], tokens[1]
		if (isNew || prefix) && first.Type == "Keyword" {
			checkUnaryWordOperatorForSpaces(node, first, second, first.Value)
			return
		}
		operator := tokens[1].Value
		if prefix {
			operator = tokens[0].Value
		}
		if enforce, ok := override(operator); ok {
			if enforce {
				verifyNonWordsHaveSpaces(node, prefix, first, second)
			} else {
				verifyNonWordsDontHaveSpaces(node, prefix, first, second)
			}
		} else if nonwords {
			verifyNonWordsHaveSpaces(node, prefix, first, second)
		} else {
			verifyNonWordsDontHaveSpaces(node, prefix, first, second)
		}
	}

	return linter.Listeners{
		"UnaryExpression":  checkForSpaces,
		"UpdateExpression": checkForSpaces,
		"NewExpression":    checkForSpaces,
		"YieldExpression": func(n ast.Node) {
			node := n.(*ast.YieldExpression)
			if node.Argument == nil || node.Delegate {
				return
			}
			tokens := sc.GetFirstTokens(node, linter.Count(3))
			checkUnaryWordOperatorForSpaces(node, tokens[0], tokens[1], "yield")
		},
		"AwaitExpression": func(n ast.Node) {
			tokens := sc.GetFirstTokens(n, linter.Count(3))
			checkUnaryWordOperatorForSpaces(n, tokens[0], tokens[1], "await")
		},
	}
}
