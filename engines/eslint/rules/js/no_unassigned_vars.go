package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUnassignedVars ports no-unassigned-vars.
func noUnassignedVars(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	insideDeclareModule := false
	return linter.Listeners{
		"TSModuleDeclaration[declare=true]":      func() { insideDeclareModule = true },
		"TSModuleDeclaration[declare=true]:exit": func() { insideDeclareModule = false },
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			declaration := node.GetParent().(*ast.VariableDeclaration)
			if node.Init != nil || node.ID.Type() != "Identifier" || declaration.Kind == "const" || declaration.Declare || insideDeclareModule {
				return
			}
			variables := sc.GetDeclaredVariables(node)
			if len(variables) == 0 {
				return
			}
			hasRead := false
			for _, reference := range variables[0].References {
				if reference.IsWrite() {
					return
				}
				if reference.IsRead() {
					hasRead = true
				}
			}
			if hasRead {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unassigned", Data: map[string]any{"name": identName(node.ID)}})
			}
		},
	}
}
