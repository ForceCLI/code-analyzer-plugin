package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUndefInit ports no-undef-init.
func noUndefInit(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			name := sc.GetText(node.ID)
			undefinedVar := astutils.GetVariableByName(sc.GetScope(node), "undefined")
			shadowed := undefinedVar != nil && len(undefinedVar.Defs) > 0
			lastToken := sc.GetLastToken(node)
			kind := node.GetParent().(*ast.VariableDeclaration).Kind
			if node.Init == nil || !astutils.IsSpecificID(node.Init, "undefined") || kind == "const" || kind == "using" || kind == "await using" || shadowed {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unnecessaryUndefinedInit",
				Data:      map[string]any{"name": name},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if kind == "var" || node.ID.Type() == "ArrayPattern" || node.ID.Type() == "ObjectPattern" || sc.CommentsExistBetween(node.ID, lastToken) {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{node.ID.GetRange()[1], node.GetRange()[1]}))
				},
			})
		},
	}
}
