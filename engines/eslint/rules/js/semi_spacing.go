package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// semiSpacing ports semi-spacing.
func semiSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	requireSpaceBefore, requireSpaceAfter := false, true
	if config, ok := ctx.Option(0).(map[string]any); ok {
		requireSpaceBefore = optionBool(config, "before", false)
		requireSpaceAfter = optionBool(config, "after", false)
	}

	hasLeadingSpace := func(token *linter.Token) bool {
		tokenBefore := sc.GetTokenBefore(token)
		return tokenBefore != nil && astutils.IsTokenOnSameLine(tokenBefore, token) && sc.IsSpaceBetweenTokens(tokenBefore, token)
	}
	hasTrailingSpace := func(token *linter.Token) bool {
		tokenAfter := sc.GetTokenAfter(token)
		return tokenAfter != nil && astutils.IsTokenOnSameLine(token, tokenAfter) && sc.IsSpaceBetweenTokens(token, tokenAfter)
	}
	isLastTokenInCurrentLine := func(token *linter.Token) bool {
		tokenAfter := sc.GetTokenAfter(token)
		return !(tokenAfter != nil && astutils.IsTokenOnSameLine(token, tokenAfter))
	}
	isFirstTokenInCurrentLine := func(token *linter.Token) bool {
		tokenBefore := sc.GetTokenBefore(token)
		return !(tokenBefore != nil && astutils.IsTokenOnSameLine(token, tokenBefore))
	}
	isBeforeClosingParen := func(token *linter.Token) bool {
		nextToken := sc.GetTokenAfter(token)
		return astutils.IsClosingBraceToken(nextToken) || astutils.IsClosingParenToken(nextToken)
	}

	checkSemicolonSpacing := func(token *linter.Token, node ast.Node) {
		if token == nil || !astutils.IsSemicolonToken(token) {
			return
		}
		if hasLeadingSpace(token) {
			if !requireSpaceBefore {
				tokenBefore := sc.GetTokenBefore(token)
				end := token.Loc.Start
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       &linter.ReportLoc{Start: tokenBefore.Loc.End, End: &end},
					MessageID: "unexpectedWhitespaceBefore",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.RemoveRange(ast.Range{tokenBefore.Range[1], token.Range[0]}))
					},
				})
			}
		} else if requireSpaceBefore {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(token.Loc),
				MessageID: "missingWhitespaceBefore",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(token, " "))
				},
			})
		}
		if isFirstTokenInCurrentLine(token) || isLastTokenInCurrentLine(token) || isBeforeClosingParen(token) {
			return
		}
		if hasTrailingSpace(token) {
			if !requireSpaceAfter {
				tokenAfter := sc.GetTokenAfter(token)
				end := tokenAfter.Loc.Start
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       &linter.ReportLoc{Start: token.Loc.End, End: &end},
					MessageID: "unexpectedWhitespaceAfter",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.RemoveRange(ast.Range{token.Range[1], tokenAfter.Range[0]}))
					},
				})
			}
		} else if requireSpaceAfter {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(token.Loc),
				MessageID: "missingWhitespaceAfter",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(token, " "))
				},
			})
		}
	}

	checkNode := func(node ast.Node) {
		checkSemicolonSpacing(sc.GetLastToken(node), node)
	}

	listeners := linter.Listeners{
		"ForStatement": func(n ast.Node) {
			node := n.(*ast.ForStatement)
			if node.Init != nil {
				checkSemicolonSpacing(sc.GetTokenAfter(node.Init), node)
			}
			if node.Test != nil {
				checkSemicolonSpacing(sc.GetTokenAfter(node.Test), node)
			}
		},
	}
	for _, t := range []string{"VariableDeclaration", "ExpressionStatement", "BreakStatement", "ContinueStatement", "DebuggerStatement", "DoWhileStatement", "ReturnStatement", "ThrowStatement", "ImportDeclaration", "ExportNamedDeclaration", "ExportAllDeclaration", "ExportDefaultDeclaration", "PropertyDefinition"} {
		listeners[t] = checkNode
	}
	return listeners
}
