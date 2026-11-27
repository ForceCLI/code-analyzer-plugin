package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noNewWrappers ports no-new-wrappers.
func noNewWrappers(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			id, ok := node.Callee.(*ast.Identifier)
			if !ok || (id.Name != "String" && id.Name != "Number" && id.Name != "Boolean") {
				return
			}
			variable := astutils.GetVariableByName(sc.GetScope(node), id.Name)
			if variable != nil && len(variable.Identifiers) == 0 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noConstructor", Data: map[string]any{"fn": id.Name}})
			}
		},
	}
}
