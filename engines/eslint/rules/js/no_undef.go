package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUndef ports no-undef.
func noUndef(ctx *linter.RuleContext) linter.Listeners {
	considerTypeOf, _ := ctx.ObjectOption(0)["typeof"].(bool)
	sc := ctx.SourceCode
	hasTypeOfOperator := func(node ast.Node) bool {
		u, ok := node.GetParent().(*ast.UnaryExpression)
		return ok && u.Operator == "typeof"
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			globalScope := sc.GetScope(node)
			for _, ref := range globalScope.Through {
				identifier := ref.Identifier
				if !considerTypeOf && hasTypeOfOperator(identifier) {
					continue
				}
				// The data of the report is the identifier node, whose
				// name fills {{name}}.
				name, _ := identifier.Prop("name")
				ctx.Report(linter.ReportDescriptor{Node: identifier, MessageID: "undef", Data: map[string]any{"name": name}})
			}
		},
	}
}
