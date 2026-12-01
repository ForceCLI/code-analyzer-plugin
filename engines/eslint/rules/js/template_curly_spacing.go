package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// templateCurlySpacing ports template-curly-spacing.
func templateCurlySpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	always := ctx.Option(0) == "always"

	checkSpacingBefore := func(token *linter.Token) {
		// A token that starts with a backtick is the first element of the
		// template literal.
		if !strings.HasPrefix(token.Value, "}") {
			return
		}
		prevToken := sc.GetTokenBefore(token, linter.IncludeComments())
		hasSpace := sc.IsSpaceBetween(prevToken, token)
		if !astutils.IsTokenOnSameLine(prevToken, token) {
			return
		}
		if always && !hasSpace {
			end := ast.Position{Line: token.Loc.Start.Line, Column: token.Loc.Start.Column + 1}
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: token.Loc.Start, End: &end},
				MessageID: "expectedBefore",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(token, " "))
				},
			})
		}
		if !always && hasSpace {
			end := token.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: prevToken.Loc.End, End: &end},
				MessageID: "unexpectedBefore",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{prevToken.Range[1], token.Range[0]}))
				},
			})
		}
	}

	checkSpacingAfter := func(token *linter.Token) {
		// A token that ends with a backtick is the last element of the
		// template literal.
		if !strings.HasSuffix(token.Value, "${") {
			return
		}
		nextToken := sc.GetTokenAfter(token, linter.IncludeComments())
		hasSpace := sc.IsSpaceBetween(token, nextToken)
		if !astutils.IsTokenOnSameLine(token, nextToken) {
			return
		}
		if always && !hasSpace {
			end := token.Loc.End
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: ast.Position{Line: token.Loc.End.Line, Column: token.Loc.End.Column - 2}, End: &end},
				MessageID: "expectedAfter",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(token, " "))
				},
			})
		}
		if !always && hasSpace {
			end := nextToken.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: token.Loc.End, End: &end},
				MessageID: "unexpectedAfter",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{token.Range[1], nextToken.Range[0]}))
				},
			})
		}
	}

	return linter.Listeners{
		"TemplateElement": func(node ast.Node) {
			token := sc.GetFirstToken(node)
			checkSpacingBefore(token)
			checkSpacingAfter(token)
		},
	}
}

// templateTagSpacing ports template-tag-spacing.
func templateTagSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	never := ctx.Option(0) != "always"
	return linter.Listeners{
		"TaggedTemplateExpression": func(n ast.Node) {
			node := n.(*ast.TaggedTemplateExpression)
			tagToken := sc.GetTokenBefore(node.Quasi)
			literalToken := sc.GetFirstToken(node.Quasi)
			hasWhitespace := sc.IsSpaceBetweenTokens(tagToken, literalToken)
			if never && hasWhitespace {
				end := literalToken.Loc.Start
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       &linter.ReportLoc{Start: tagToken.Loc.End, End: &end},
					MessageID: "unexpected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						comments := sc.GetCommentsBefore(node.Quasi)
						text := ""
						for _, comment := range comments {
							// A line comment after the tag is not fixed.
							if comment.Type == "Line" {
								return nil
							}
							text += sc.GetText(comment)
						}
						return linter.Fixes(f.ReplaceTextRange(ast.Range{tagToken.Range[1], literalToken.Range[0]}, text))
					},
				})
			} else if !never && !hasWhitespace {
				end := literalToken.Loc.Start
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       &linter.ReportLoc{Start: node.Loc.Start, End: &end},
					MessageID: "missing",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(tagToken, " "))
					},
				})
			}
		},
	}
}

// switchColonSpacing ports switch-colon-spacing.
func switchColonSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	beforeSpacing := options["before"] == true
	afterSpacing := options["after"] != false

	isValidSpacing := func(left, right *linter.Token, expected bool) bool {
		return astutils.IsClosingBraceToken(right) ||
			!astutils.IsTokenOnSameLine(left, right) ||
			sc.IsSpaceBetweenTokens(left, right) == expected
	}
	fix := func(f *linter.RuleFixer, left, right *linter.Token, spacing bool) []linter.Fix {
		if sc.GetFirstTokenBetween(left, right, linter.IncludeComments(), linter.Filter(astutils.IsCommentToken)) != nil {
			return nil
		}
		if spacing {
			return linter.Fixes(f.InsertTextAfter(left, " "))
		}
		return linter.Fixes(f.RemoveRange(ast.Range{left.Range[1], right.Range[0]}))
	}

	return linter.Listeners{
		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			colonToken := astutils.GetSwitchCaseColonToken(node, sc)
			beforeToken := sc.GetTokenBefore(colonToken)
			afterToken := sc.GetTokenAfter(colonToken)
			if !isValidSpacing(beforeToken, colonToken, beforeSpacing) {
				messageID := "unexpectedBefore"
				if beforeSpacing {
					messageID = "expectedBefore"
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(colonToken.Loc),
					MessageID: messageID,
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return fix(f, beforeToken, colonToken, beforeSpacing)
					},
				})
			}
			if !isValidSpacing(colonToken, afterToken, afterSpacing) {
				messageID := "unexpectedAfter"
				if afterSpacing {
					messageID = "expectedAfter"
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(colonToken.Loc),
					MessageID: messageID,
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return fix(f, colonToken, afterToken, afterSpacing)
					},
				})
			}
		},
	}
}

// noWhitespaceBeforeProperty ports no-whitespace-before-property.
func noWhitespaceBeforeProperty(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if !astutils.IsTokenOnSameLine(node.Object, node.Property) {
				return
			}
			var leftToken, rightToken *linter.Token
			if node.Computed {
				rightToken = sc.GetTokenBefore(node.Property, linter.Filter(astutils.IsOpeningBracketToken))
				skip := 0
				if node.Optional {
					skip = 1
				}
				leftToken = sc.GetTokenBefore(rightToken, linter.Skip(skip))
			} else {
				rightToken = sc.GetFirstToken(node.Property)
				leftToken = sc.GetTokenBefore(rightToken, linter.Skip(1))
			}
			if !sc.IsSpaceBetweenTokens(leftToken, rightToken) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedWhitespace",
				Data:      map[string]any{"propName": sc.GetText(node.Property)},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// The space of `5 .toString()` is needed: removing it
					// would make the dot part of the number.
					if !node.Computed && !node.Optional && astutils.IsDecimalInteger(node.Object) {
						return nil
					}
					if sc.CommentsExistBetween(leftToken, rightToken) {
						return nil
					}
					replacementText := ""
					if node.Optional {
						replacementText = "?."
					} else if !node.Computed {
						replacementText = "."
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{leftToken.Range[1], rightToken.Range[0]}, replacementText))
				},
			})
		},
	}
}
