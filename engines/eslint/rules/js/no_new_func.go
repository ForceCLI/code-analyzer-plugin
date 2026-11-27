package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noNewFunc ports no-new-func.
func noNewFunc(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	callMethods := map[string]bool{"apply": true, "bind": true, "call": true}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			variable := sc.GetScope(node).Set["Function"]
			if variable == nil || len(variable.Defs) != 0 {
				return
			}
			for _, ref := range variable.References {
				idNode := ref.Identifier
				var evalNode ast.Node
				switch parent := idNode.GetParent().(type) {
				case *ast.NewExpression:
					if parent.Callee == idNode {
						evalNode = parent
					}
				case *ast.CallExpression:
					if parent.Callee == idNode {
						evalNode = parent
					}
				case *ast.MemberExpression:
					name, ok := astutils.GetStaticPropertyName(parent)
					if parent.Object == idNode && ok && callMethods[name] {
						var maybeCallee ast.Node = parent
						if parent.GetParent().Type() == "ChainExpression" {
							maybeCallee = parent.GetParent()
						}
						if call, ok := maybeCallee.GetParent().(*ast.CallExpression); ok && call.Callee == maybeCallee {
							evalNode = call
						}
					}
				}
				if evalNode != nil {
					ctx.Report(linter.ReportDescriptor{Node: evalNode, MessageID: "noFunctionConstructor"})
				}
			}
		},
	}
}
