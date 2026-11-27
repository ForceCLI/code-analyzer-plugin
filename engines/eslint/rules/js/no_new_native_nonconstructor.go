package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noNewNativeNonconstructor ports no-new-native-nonconstructor.
func noNewNativeNonconstructor(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			globalScope := sc.GetScope(node)
			for _, name := range []string{"Symbol", "BigInt"} {
				variable := globalScope.Set[name]
				if variable == nil || len(variable.Defs) != 0 {
					continue
				}
				for _, ref := range variable.References {
					idNode := ref.Identifier
					if parent, ok := idNode.GetParent().(*ast.NewExpression); ok && parent.Callee == idNode {
						ctx.Report(linter.ReportDescriptor{Node: idNode, MessageID: "noNewNonconstructor", Data: map[string]any{"name": name}})
					}
				}
			}
		},
	}
}
