package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// newParens ports new-parens.
func newParens(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	always := ctx.Option(0) != "never"
	return linter.Listeners{
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			if len(node.Arguments) != 0 {
				return
			}
			lastToken := sc.GetLastToken(node)
			hasLastParen := lastToken != nil && astutils.IsClosingParenToken(lastToken)
			// hasParens is true only if the new expression ends with its
			// own parentheses: new new foo() does not.
			hasParens := hasLastParen &&
				astutils.IsOpeningParenToken(sc.GetTokenBefore(lastToken)) &&
				node.Callee.GetRange()[1] < node.Range[1]
			if always {
				if !hasParens {
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						MessageID: "missing",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.InsertTextAfter(node, "()"))
						},
					})
				}
			} else if hasParens {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "unnecessary",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(
							f.Remove(sc.GetTokenBefore(lastToken)),
							f.Remove(lastToken),
							f.InsertTextBefore(node, "("),
							f.InsertTextAfter(node, ")"),
						)
					},
				})
			}
		},
	}
}
