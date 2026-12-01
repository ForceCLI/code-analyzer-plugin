package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// wrapRegex ports wrap-regex.
func wrapRegex(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			token := sc.GetFirstToken(node)
			if token == nil || token.Type != "RegularExpression" {
				return
			}
			beforeToken := sc.GetTokenBefore(node)
			afterToken := sc.GetTokenAfter(node)
			parent, ok := node.GetParent().(*ast.MemberExpression)
			if !ok || parent.Object != ast.Node(node) {
				return
			}
			if beforeToken != nil && beforeToken.Value == "(" && afterToken != nil && afterToken.Value == ")" {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "requireParens",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(node, "("+sc.GetText(node)+")"))
				},
			})
		},
	}
}
