package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noNewObject ports no-new-object.
func noNewObject(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			callee, ok := node.Callee.(*ast.Identifier)
			if !ok {
				return
			}
			if variable := astutils.GetVariableByName(sc.GetScope(node), callee.Name); variable != nil && len(variable.Identifiers) > 0 {
				return
			}
			if callee.Name == "Object" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferLiteral"})
			}
		},
	}
}
