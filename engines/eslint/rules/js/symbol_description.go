package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// symbolDescription ports symbol-description.
func symbolDescription(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			variable := astutils.GetVariableByName(sc.GetScope(node), "Symbol")
			if variable == nil || len(variable.Defs) != 0 {
				return
			}
			for _, ref := range variable.References {
				idNode := ref.Identifier
				if astutils.IsCallee(idNode) {
					if call := idNode.GetParent().(*ast.CallExpression); len(call.Arguments) == 0 {
						ctx.Report(linter.ReportDescriptor{Node: call, MessageID: "expected"})
					}
				}
			}
		},
	}
}
