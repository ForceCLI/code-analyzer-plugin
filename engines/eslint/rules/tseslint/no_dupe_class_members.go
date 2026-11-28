package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-dupe-class-members", noDupeClassMembers) }

// noDupeClassMembers ports no-dupe-class-members, which wraps the core
// rule's member listener to skip computed members and overload
// signatures.
func noDupeClassMembers(ctx *linter.RuleContext) linter.Listeners {
	rules := js.Rules["no-dupe-class-members"](ctx)
	listeners := linter.Listeners{}
	for k, v := range rules {
		listeners[k] = v
	}
	const selector = "MethodDefinition, PropertyDefinition"
	core := rules[selector].(func(ast.Node))
	listeners[selector] = func(node ast.Node) {
		if tsutil.IsComputed(node) {
			return
		}
		if m, ok := node.(*ast.MethodDefinition); ok && m.Value != nil && m.Value.Type() == "TSEmptyBodyFunctionExpression" {
			return
		}
		core(node)
	}
	return listeners
}
