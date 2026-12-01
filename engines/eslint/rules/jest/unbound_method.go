package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("unbound-method", unboundMethod) }

var unboundMethodToThrowMatchers = map[string]bool{
	"toThrow":                            true,
	"toThrowError":                       true,
	"toThrowErrorMatchingSnapshot":       true,
	"toThrowErrorMatchingInlineSnapshot": true,
}

// unboundMethod ports unbound-method, which runs the listeners of
// @typescript-eslint/unbound-method (installed with code analyzer) except
// for member expressions that are arguments of jest.mocked() and of
// expect() calls with a matcher other than the toThrow matchers.
func unboundMethod(ctx *linter.RuleContext) linter.Listeners {
	base := tseslint.Rules["@typescript-eslint/unbound-method"](ctx)
	baseMemberExpression, _ := base["MemberExpression"].(func(ast.Node))
	p := newParser(ctx)
	isArgumentToJestMocked := func(node *ast.MemberExpression) bool {
		call, ok := node.GetParent().(*ast.CallExpression)
		if !ok {
			return false
		}
		callee, ok := call.Callee.(*ast.MemberExpression)
		return ok && is(callee.Object, "jest") && is(callee.Property, "mocked")
	}
	mocked := "mocked"
	isMockedIdentifier := func(n ast.Node) bool { return isIdentifier(n, &mocked) }
	listeners := linter.Listeners{}
	for selector, listener := range base {
		listeners[selector] = listener
	}
	listeners["MemberExpression"] = func(n ast.Node) {
		node := n.(*ast.MemberExpression)
		if isArgumentToJestMocked(node) {
			return
		}
		if parent, ok := node.GetParent().(*ast.CallExpression); ok {
			call := p.parse(findTopMostCallExpression(parent))
			if call != nil && call.kind == "jest" && len(call.members) >= 1 && isMockedIdentifier(call.members[0]) {
				return
			}
			if call != nil && call.kind == "expect" && !unboundMethodToThrowMatchers[getAccessorValue(call.matcher)] {
				return
			}
		}
		if baseMemberExpression != nil {
			baseMemberExpression(n)
		}
	}
	return listeners
}
