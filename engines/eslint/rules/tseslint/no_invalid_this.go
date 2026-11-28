package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-invalid-this", noInvalidThis) }

// noInvalidThis ports no-invalid-this: ESLint's rule, except that `this`
// is valid in functions with a `this` parameter and in class property
// and accessor initializers.
func noInvalidThis(ctx *linter.RuleContext) linter.Listeners {
	base := js.Rules["no-invalid-this"](ctx)
	baseThis := base["ThisExpression"].(func(ast.Node))
	var thisIsValidStack []bool
	push := func(valid bool) { thisIsValidStack = append(thisIsValidStack, valid) }
	pop := func(ast.Node) {
		if len(thisIsValidStack) > 0 {
			thisIsValidStack = thisIsValidStack[:len(thisIsValidStack)-1]
		}
	}
	hasThisParam := func(params []ast.Node) bool {
		for _, p := range params {
			if id, ok := p.(*ast.Identifier); ok && id.Name == "this" {
				return true
			}
		}
		return false
	}
	listeners := linter.Listeners{}
	for k, v := range base {
		listeners[k] = v
	}
	listeners["AccessorProperty"] = func(ast.Node) { push(true) }
	listeners["AccessorProperty:exit"] = pop
	listeners["FunctionDeclaration"] = func(n ast.Node) { push(hasThisParam(n.(*ast.FunctionDeclaration).Params)) }
	listeners["FunctionDeclaration:exit"] = pop
	listeners["FunctionExpression"] = func(n ast.Node) { push(hasThisParam(n.(*ast.FunctionExpression).Params)) }
	listeners["FunctionExpression:exit"] = pop
	listeners["PropertyDefinition"] = func(ast.Node) { push(true) }
	listeners["PropertyDefinition:exit"] = pop
	listeners["ThisExpression"] = func(node ast.Node) {
		if len(thisIsValidStack) > 0 && thisIsValidStack[len(thisIsValidStack)-1] {
			return
		}
		baseThis(node)
	}
	return listeners
}
