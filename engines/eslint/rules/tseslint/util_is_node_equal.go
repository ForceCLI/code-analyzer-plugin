package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isNodeEqual ports isNodeEqual of the plugin's util: this, literals with
// the same value, identifiers with the same name and member expressions of
// equal parts.
func isNodeEqual(a, b ast.Node) bool {
	if a.Type() != b.Type() {
		return false
	}
	switch x := a.(type) {
	case *ast.ThisExpression:
		return true
	case *ast.Literal:
		return astutils.StrictEquals(x.Value, b.(*ast.Literal).Value)
	case *ast.Identifier:
		return x.Name == b.(*ast.Identifier).Name
	case *ast.MemberExpression:
		y := b.(*ast.MemberExpression)
		return isNodeEqual(x.Property, y.Property) && isNodeEqual(x.Object, y.Object)
	}
	return false
}
