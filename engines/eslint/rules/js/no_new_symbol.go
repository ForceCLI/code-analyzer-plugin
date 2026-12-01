package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noNewSymbol ports no-new-symbol.
func noNewSymbol(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			variable := sc.GetScope(node).Set["Symbol"]
			if variable == nil || len(variable.Defs) != 0 {
				return
			}
			for _, ref := range variable.References {
				idNode := ref.Identifier
				if parent, ok := idNode.GetParent().(*ast.NewExpression); ok && parent.Callee == idNode {
					ctx.Report(linter.ReportDescriptor{Node: idNode, MessageID: "noNewSymbol"})
				}
			}
		},
	}
}
