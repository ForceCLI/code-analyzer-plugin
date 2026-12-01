package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// arrowSpacing ports arrow-spacing.
func arrowSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	before := options["before"] != false
	after := options["after"] != false

	return linter.Listeners{
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			arrow := sc.GetTokenBefore(node.Body, linter.Filter(astutils.IsArrowToken))
			beforeToken := sc.GetTokenBefore(arrow)
			afterToken := sc.GetTokenAfter(arrow)
			countBefore := arrow.Range[0] - beforeToken.Range[1]
			countAfter := afterToken.Range[0] - arrow.Range[1]

			if before {
				if countBefore == 0 {
					ctx.Report(linter.ReportDescriptor{
						Node:      beforeToken,
						MessageID: "expectedBefore",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.InsertTextBefore(arrow, " "))
						},
					})
				}
			} else if countBefore > 0 {
				ctx.Report(linter.ReportDescriptor{
					Node:      beforeToken,
					MessageID: "unexpectedBefore",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.RemoveRange(ast.Range{beforeToken.Range[1], arrow.Range[0]}))
					},
				})
			}

			if after {
				if countAfter == 0 {
					ctx.Report(linter.ReportDescriptor{
						Node:      afterToken,
						MessageID: "expectedAfter",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.InsertTextAfter(arrow, " "))
						},
					})
				}
			} else if countAfter > 0 {
				ctx.Report(linter.ReportDescriptor{
					Node:      afterToken,
					MessageID: "unexpectedAfter",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.RemoveRange(ast.Range{arrow.Range[1], afterToken.Range[0]}))
					},
				})
			}
		},
	}
}

// arrowParens ports arrow-parens.
func arrowParens(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	asNeeded := ctx.Option(0) == "as-needed"
	requireForBlockBody := asNeeded && ctx.ObjectOption(1)["requireForBlockBody"] == true

	findOpeningParenOfParams := func(node *ast.ArrowFunctionExpression) *linter.Token {
		tokenBeforeParams := sc.GetTokenBefore(node.Params[0])
		if tokenBeforeParams != nil && astutils.IsOpeningParenToken(tokenBeforeParams) && node.Range[0] <= tokenBeforeParams.Range[0] {
			return tokenBeforeParams
		}
		return nil
	}
	getClosingParenOfParams := func(node *ast.ArrowFunctionExpression) *linter.Token {
		return sc.GetTokenAfter(node.Params[0], linter.Filter(astutils.IsClosingParenToken))
	}

	return linter.Listeners{
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			if len(node.Params) != 1 {
				return
			}
			_, blockBody := node.Body.(*ast.BlockStatement)
			shouldHaveParens := !asNeeded || (requireForBlockBody && blockBody)
			openingParen := findOpeningParenOfParams(node)
			hasParens := openingParen != nil
			param := node.Params[0]

			if shouldHaveParens && !hasParens {
				messageID := "expectedParens"
				if requireForBlockBody {
					messageID = "expectedParensBlock"
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: messageID,
					Loc:       linter.LocOf(param.GetLoc()),
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextBefore(param, "("), f.InsertTextAfter(param, ")"))
					},
				})
			}

			if shouldHaveParens || !hasParens {
				return
			}
			id, ok := param.(*ast.Identifier)
			if !ok || id.TypeAnnotation != nil || node.ReturnType != nil {
				return
			}
			if sc.CommentsExistBetween(openingParen, getClosingParenOfParams(node)) {
				return
			}
			skip := 0
			if node.Async {
				skip = 1
			}
			if sc.GetFirstToken(node, linter.Skip(skip)) != openingParen {
				return
			}
			messageID := "unexpectedParens"
			if requireForBlockBody {
				messageID = "unexpectedParensInline"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: messageID,
				Loc:       linter.LocOf(param.GetLoc()),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					var fixes []linter.Fix
					tokenBeforeOpeningParen := sc.GetTokenBefore(openingParen)
					closingParen := getClosingParenOfParams(node)
					if tokenBeforeOpeningParen != nil && tokenBeforeOpeningParen.Range[1] == openingParen.Range[0] &&
						!astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBeforeOpeningParen), astutils.TokenOf(sc.GetFirstToken(param))) {
						fixes = append(fixes, f.InsertTextBefore(openingParen, " "))
					}
					return append(fixes,
						f.RemoveRange(ast.Range{openingParen.Range[0], param.GetRange()[0]}),
						f.RemoveRange(ast.Range{param.GetRange()[1], closingParen.Range[1]}),
					)
				},
			})
		},
	}
}

// restSpreadSpacing ports rest-spread-spacing.
func restSpreadSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	alwaysSpace := ctx.Option(0) == "always"

	checkWhiteSpace := func(node ast.Node) {
		operator := sc.GetFirstToken(node)
		nextToken := sc.GetTokenAfter(operator)
		hasWhitespace := sc.IsSpaceBetweenTokens(operator, nextToken)
		var typ string
		switch node.(type) {
		case *ast.SpreadElement:
			typ = "spread"
			if _, ok := node.GetParent().(*ast.ObjectExpression); ok {
				typ += " property"
			}
		case *ast.RestElement:
			typ = "rest"
			if _, ok := node.GetParent().(*ast.ObjectPattern); ok {
				typ += " property"
			}
		default:
			return
		}
		data := map[string]any{"type": typ}
		if alwaysSpace && !hasWhitespace {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(operator.Loc),
				MessageID: "expectedWhitespace",
				Data:      data,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{operator.Range[1], nextToken.Range[0]}, " "))
				},
			})
		} else if !alwaysSpace && hasWhitespace {
			end := nextToken.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       &linter.ReportLoc{Start: operator.Loc.End, End: &end},
				MessageID: "unexpectedWhitespace",
				Data:      data,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{operator.Range[1], nextToken.Range[0]}))
				},
			})
		}
	}
	return linter.Listeners{
		"SpreadElement": checkWhiteSpace,
		"RestElement":   checkWhiteSpace,
	}
}
