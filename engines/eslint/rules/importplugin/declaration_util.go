package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// nodeDeclaredScope ports eslint-module-utils/declaredScope.js: the type of
// the scope that declares the variable of the first reference to name in
// the scope of node, or "" (undefined) when there is none or it does not
// resolve.
func nodeDeclaredScope(ctx *linter.RuleContext, name string, node ast.Node) string {
	for _, r := range ctx.SourceCode.GetScope(node).References {
		if idName(r.Identifier) == name {
			if r.Resolved == nil {
				return ""
			}
			return r.Resolved.Scope.Type
		}
	}
	return ""
}

// nodeImportDeclaration ports src/importDeclaration.js: the parent of a
// specifier.
func nodeImportDeclaration(node ast.Node) ast.Node {
	return node.GetParent()
}

// nodeSource returns the source of an import or export declaration.
func nodeSource(declaration ast.Node) ast.Node {
	v, _ := declaration.Prop("source")
	source, _ := v.(ast.Node)
	return source
}
