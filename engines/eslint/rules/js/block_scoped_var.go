package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// blockScopedVar ports block-scoped-var.
func blockScopedVar(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var stack []ast.Range
	enterScope := func(node ast.Node) { stack = append(stack, node.GetRange()) }
	exitScope := func(ast.Node) { stack = stack[:len(stack)-1] }
	listeners := linter.Listeners{
		"Program": func(node ast.Node) { stack = []ast.Range{node.GetRange()} },
		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			if node.Kind != "var" {
				return
			}
			scopeRange := stack[len(stack)-1]
			for _, variable := range sc.GetDeclaredVariables(node) {
				for _, ref := range variable.References {
					idRange := ref.Identifier.GetRange()
					if idRange[0] >= scopeRange[0] && idRange[1] <= scopeRange[1] {
						continue
					}
					for _, def := range variable.Defs {
						if def.Parent != ast.Node(node) {
							continue
						}
						position := def.Name.GetLoc().Start
						ctx.Report(linter.ReportDescriptor{
							Node:      ref.Identifier,
							MessageID: "outOfScope",
							Data:      map[string]any{"name": identName(ref.Identifier), "definitionLine": position.Line, "definitionColumn": position.Column + 1},
						})
						break
					}
				}
			}
		},
	}
	for _, t := range []string{"BlockStatement", "ForStatement", "ForInStatement", "ForOfStatement", "SwitchStatement", "CatchClause", "StaticBlock"} {
		listeners[t] = enterScope
		listeners[t+":exit"] = exitScope
	}
	return listeners
}
