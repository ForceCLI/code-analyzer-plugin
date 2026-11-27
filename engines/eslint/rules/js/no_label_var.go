package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noLabelVar ports no-label-var.
func noLabelVar(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"LabeledStatement": func(n ast.Node) {
			node := n.(*ast.LabeledStatement)
			// The label's name is looked up from the scope of the
			// statement, so a variable declared after it is found too.
			if astutils.GetVariableByName(sc.GetScope(node), identName(node.Label)) != nil {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "identifierClashWithLabel"})
			}
		},
	}
}
