package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-empty-function", noEmptyFunction) }

// noEmptyFunction ports no-empty-function: ESLint's no-empty-function
// with exceptions for constructors and methods that the options allow.
func noEmptyFunction(ctx *linter.RuleContext) linter.Listeners {
	rules := js.Rules["no-empty-function"](ctx)
	allow := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	isBodyEmpty := func(node *ast.FunctionExpression) bool {
		block, ok := node.Body.(*ast.BlockStatement)
		return ok && len(block.Body) == 0
	}
	isAllowedEmptyConstructor := func(node *ast.FunctionExpression) bool {
		parent, ok := node.Parent.(*ast.MethodDefinition)
		if !isBodyEmpty(node) || !ok || parent.Kind != "constructor" {
			return false
		}
		if parent.Accessibility == "protected" && allow["protected-constructors"] || parent.Accessibility == "private" && allow["private-constructors"] {
			return true
		}
		for _, p := range node.Params {
			if p.Type() == "TSParameterProperty" {
				return true
			}
		}
		return false
	}
	isAllowedEmptyDecoratedFunction := func(node *ast.FunctionExpression) bool {
		if allow["decoratedFunctions"] && isBodyEmpty(node) {
			parent, ok := node.Parent.(*ast.MethodDefinition)
			return ok && len(parent.Decorators) > 0
		}
		return false
	}
	isAllowedEmptyOverrideMethod := func(node *ast.FunctionExpression) bool {
		parent, ok := node.Parent.(*ast.MethodDefinition)
		return allow["overrideMethods"] && isBodyEmpty(node) && ok && parent.Override
	}
	listeners := linter.Listeners{}
	for k, v := range rules {
		listeners[k] = v
	}
	base := rules["FunctionExpression"].(func(ast.Node))
	listeners["FunctionExpression"] = func(n ast.Node) {
		node := n.(*ast.FunctionExpression)
		if isAllowedEmptyConstructor(node) || isAllowedEmptyDecoratedFunction(node) || isAllowedEmptyOverrideMethod(node) {
			return
		}
		base(n)
	}
	return listeners
}
