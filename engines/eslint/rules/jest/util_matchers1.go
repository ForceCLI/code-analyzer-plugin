package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// matchers1IsEqualityMatcher reports whether a matcher name is a member
// of upstream's EqualityMatcher enum (an own property of the enum
// object).
func matchers1IsEqualityMatcher(name string) bool {
	return name == "toBe" || name == "toEqual" || name == "toStrictEqual"
}

// matchers1NotModifier returns the first `not` modifier of an expect
// call, or nil.
func matchers1NotModifier(call *jestFnCall) ast.Node {
	for _, m := range call.modifiers {
		if getAccessorValue(m) == "not" {
			return m
		}
	}
	return nil
}

// matchers1ExpectCall returns the call of expect that heads an expect
// chain, or nil when the head's parent is not a call.
func matchers1ExpectCall(call *jestFnCall) *ast.CallExpression {
	c, _ := call.head.node.GetParent().(*ast.CallExpression)
	return c
}

// matchers1FirstArgument returns the first argument of a call, or nil
// when it has none.
func matchers1FirstArgument(call *ast.CallExpression) ast.Node {
	if len(call.Arguments) == 0 {
		return nil
	}
	return call.Arguments[0]
}

// matchers1ModifierText is the text of the first modifier of an expect
// call, with its leading dot, when it is not `not`; it is empty
// otherwise.
func matchers1ModifierText(call *jestFnCall) string {
	if len(call.modifiers) > 0 && getAccessorValue(call.modifiers[0]) != "not" {
		return "." + getAccessorValue(call.modifiers[0])
	}
	return ""
}

// matchers1AccessStart is the start of the `.`, `?.` or `[` token of a
// member expression. Upstream removes a member access from one character
// before its property, which is that token only when the property follows
// it without space and without parentheses; otherwise the fix leaves
// part of the access behind (`expect(a].toBeDefined()` for
// `expect(a)['not'].toBeUndefined()`) and produces code that does not
// parse.
func matchers1AccessStart(sc *linter.SourceCode, member *ast.MemberExpression) int {
	tok := sc.GetTokenAfter(member.Object)
	for tok != nil && tok.Value == ")" {
		tok = sc.GetTokenAfter(tok)
	}
	return tok.Range[0]
}
