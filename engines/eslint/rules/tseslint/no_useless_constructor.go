package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-useless-constructor", noUselessConstructor) }

// noUselessConstructor ports no-useless-constructor, which runs ESLint's
// rule on constructors that are not private, protected or public in a
// derived class, and that have no parameter properties or decorated
// parameters.
func noUselessConstructor(ctx *linter.RuleContext) linter.Listeners {
	base := js.Rules["no-useless-constructor"](ctx)
	baseMethod := base["MethodDefinition"].(func(ast.Node))
	return linter.Listeners{
		"MethodDefinition": func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			fn, ok := node.Value.(*ast.FunctionExpression)
			if ok && uselessConstructorCheckAccessibility(node) && uselessConstructorCheckParams(fn) {
				baseMethod(node)
			}
		},
	}
}

func uselessConstructorCheckAccessibility(node *ast.MethodDefinition) bool {
	switch node.Accessibility {
	case "protected", "private":
		return false
	case "public":
		if superClass, _ := node.GetParent().GetParent().Prop("superClass"); superClass != nil {
			if n, ok := superClass.(ast.Node); ok && n != nil {
				return false
			}
		}
	}
	return true
}

func uselessConstructorCheckParams(fn *ast.FunctionExpression) bool {
	for _, param := range fn.Params {
		if param.Type() == "TSParameterProperty" {
			return false
		}
		if v, _ := param.Prop("decorators"); v != nil {
			if list, ok := v.([]ast.Node); ok && len(list) > 0 {
				return false
			}
		}
	}
	return true
}
