package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// dotLocation ports dot-location.
func dotLocation(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	config, _ := ctx.Option(0).(string)
	onObject := config == "object" || config == ""

	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if node.Computed {
				return
			}
			property := node.Property
			dotToken := sc.GetTokenBefore(property)
			if onObject {
				// The object can be parenthesized; its parentheses are not part
				// of the object node.
				tokenBeforeDot := sc.GetTokenBefore(dotToken)
				if !astutils.IsTokenOnSameLine(tokenBeforeDot, dotToken) {
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						Loc:       linter.LocOf(dotToken.Loc),
						MessageID: "expectedDotAfterObject",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							text := dotToken.Value
							if strings.HasPrefix(dotToken.Value, ".") && astutils.IsDecimalIntegerNumericToken(tokenBeforeDot) {
								text = " " + dotToken.Value
							}
							return linter.Fixes(f.InsertTextAfter(tokenBeforeDot, text), f.Remove(dotToken))
						},
					})
				}
			} else if !astutils.IsTokenOnSameLine(dotToken, property) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(dotToken.Loc),
					MessageID: "expectedDotBeforeProperty",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.Remove(dotToken), f.InsertTextBefore(property, dotToken.Value))
					},
				})
			}
		},
	}
}
