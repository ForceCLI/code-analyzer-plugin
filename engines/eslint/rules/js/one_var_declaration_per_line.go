package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// oneVarDeclarationPerLine ports one-var-declaration-per-line.
func oneVarDeclarationPerLine(ctx *linter.RuleContext) linter.Listeners {
	always := ctx.Option(0) == "always"
	return linter.Listeners{
		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			switch node.GetParent().(type) {
			case *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement:
				return
			}
			var prev *ast.VariableDeclarator
			for _, d := range node.Declarations {
				current := d.(*ast.VariableDeclarator)
				if prev != nil && prev.GetLoc().End.Line == current.GetLoc().Start.Line {
					if always || prev.Init != nil || current.Init != nil {
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							MessageID: "expectVarOnNewline",
							Loc:       linter.LocOf(current.GetLoc()),
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.InsertTextBefore(current, "\n"))
							},
						})
					}
				}
				prev = current
			}
		},
	}
}
