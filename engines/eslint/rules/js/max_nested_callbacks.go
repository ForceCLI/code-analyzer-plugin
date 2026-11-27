package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxNestedCallbacks ports max-nested-callbacks.
func maxNestedCallbacks(ctx *linter.RuleContext) linter.Listeners {
	threshold := maximumOption(ctx.Option(0), float64(10))
	var callbackStack []ast.Node
	check := func(node ast.Node) {
		if node.GetParent().Type() == "CallExpression" {
			callbackStack = append(callbackStack, node)
		}
		if jsvalue.GreaterThan(float64(len(callbackStack)), threshold) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "exceed", Data: map[string]any{"num": len(callbackStack), "max": threshold}})
		}
	}
	// As in ESLint, the stack is popped at the exit of every function,
	// whether or not the function was pushed.
	pop := func(ast.Node) {
		if len(callbackStack) > 0 {
			callbackStack = callbackStack[:len(callbackStack)-1]
		}
	}
	return linter.Listeners{
		"ArrowFunctionExpression":      check,
		"ArrowFunctionExpression:exit": pop,
		"FunctionExpression":           check,
		"FunctionExpression:exit":      pop,
	}
}
