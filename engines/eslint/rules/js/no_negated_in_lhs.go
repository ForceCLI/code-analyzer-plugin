package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noNegatedInLHS ports no-negated-in-lhs.
func noNegatedInLHS(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if node.Operator != "in" {
				return
			}
			if left, ok := node.Left.(*ast.UnaryExpression); ok && left.Operator == "!" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "negatedLHS"})
			}
		},
	}
}
