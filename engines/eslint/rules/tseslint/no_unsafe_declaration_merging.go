package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-declaration-merging", noUnsafeDeclarationMerging) }

// noUnsafeDeclarationMerging ports no-unsafe-declaration-merging.
func noUnsafeDeclarationMerging(ctx *linter.RuleContext) linter.Listeners {
	check := func(s *scope.Scope, node ast.Node, unsafeKind string) {
		id, ok := node.(*ast.Identifier)
		if !ok {
			return
		}
		variable := s.Set[id.Name]
		if variable == nil || len(variable.Defs) <= 1 {
			return
		}
		for _, def := range variable.Defs {
			if def.Node != nil && def.Node.Type() == unsafeKind {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsafeMerging"})
				return
			}
		}
	}
	return linter.Listeners{
		"ClassDeclaration": func(n ast.Node) {
			node := n.(*ast.ClassDeclaration)
			if node.ID == nil {
				return
			}
			// getScope gives the class scope; merged declarations are in the
			// scope around it.
			upper := ctx.SourceCode.GetScope(node).Upper
			if upper == nil {
				return
			}
			check(upper, node.ID, "TSInterfaceDeclaration")
		},
		"TSInterfaceDeclaration": func(n ast.Node) {
			node := n.(*ast.TSInterfaceDeclaration)
			check(ctx.SourceCode.GetScope(node), node.ID, "ClassDeclaration")
		},
	}
}
