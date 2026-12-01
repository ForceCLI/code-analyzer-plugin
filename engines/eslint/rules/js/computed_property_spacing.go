package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// computedPropertySpacing ports computed-property-spacing.
func computedPropertySpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	propertyNameMustBeSpaced := ctx.Option(0) == "always"
	enforceForClassMembers := ctx.Option(1) == nil || optionBool(ctx.ObjectOption(1), "enforceForClassMembers", false)

	reportSpace := func(node ast.Node, messageID string, token *linter.Token, loc ast.SourceLocation, fix func(f *linter.RuleFixer) linter.Fix) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       linter.LocOf(loc),
			MessageID: messageID,
			Data:      map[string]any{"tokenValue": token.Value},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(fix(f))
			},
		})
	}

	checkSpacing := func(node ast.Node, computed bool, property ast.Node) {
		if !computed {
			return
		}
		before := sc.GetTokenBefore(property, linter.Filter(astutils.IsOpeningBracketToken))
		first := sc.GetTokenAfter(before, linter.IncludeComments())
		after := sc.GetTokenAfter(property, linter.Filter(astutils.IsClosingBracketToken))
		last := sc.GetTokenBefore(after, linter.IncludeComments())

		if astutils.IsTokenOnSameLine(before, first) {
			if propertyNameMustBeSpaced {
				if !sc.IsSpaceBetweenTokens(before, first) {
					reportSpace(node, "missingSpaceAfter", before, before.Loc, func(f *linter.RuleFixer) linter.Fix {
						return f.InsertTextAfter(before, " ")
					})
				}
			} else if sc.IsSpaceBetweenTokens(before, first) {
				reportSpace(node, "unexpectedSpaceAfter", before, ast.SourceLocation{Start: before.Loc.End, End: first.Loc.Start}, func(f *linter.RuleFixer) linter.Fix {
					return f.RemoveRange(ast.Range{before.Range[1], first.Range[0]})
				})
			}
		}
		if astutils.IsTokenOnSameLine(last, after) {
			if propertyNameMustBeSpaced {
				if !sc.IsSpaceBetweenTokens(last, after) {
					reportSpace(node, "missingSpaceBefore", after, after.Loc, func(f *linter.RuleFixer) linter.Fix {
						return f.InsertTextBefore(after, " ")
					})
				}
			} else if sc.IsSpaceBetweenTokens(last, after) {
				reportSpace(node, "unexpectedSpaceBefore", after, ast.SourceLocation{Start: last.Loc.End, End: after.Loc.Start}, func(f *linter.RuleFixer) linter.Fix {
					return f.RemoveRange(ast.Range{last.Range[1], after.Range[0]})
				})
			}
		}
	}

	listeners := linter.Listeners{
		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			checkSpacing(node, node.Computed, node.Key)
		},
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			checkSpacing(node, node.Computed, node.Property)
		},
	}
	if enforceForClassMembers {
		listeners["MethodDefinition"] = func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			checkSpacing(node, node.Computed, node.Key)
		}
		listeners["PropertyDefinition"] = func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			checkSpacing(node, node.Computed, node.Key)
		}
	}
	return listeners
}
