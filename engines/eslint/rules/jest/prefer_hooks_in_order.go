package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-hooks-in-order", preferHooksInOrder) }

var preferHooksInOrderOrder = []string{"beforeAll", "beforeEach", "afterEach", "afterAll"}

// preferHooksInOrder ports prefer-hooks-in-order.
func preferHooksInOrder(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	previousHookIndex := -1
	inHook := false
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if inHook {
				// The calls in a hook's arguments are not checked.
				return
			}
			call := p.parse(n)
			if call == nil || call.kind != "hook" {
				previousHookIndex = -1
				return
			}
			inHook = true
			currentHookIndex := -1
			for i, name := range preferHooksInOrderOrder {
				if name == call.name {
					currentHookIndex = i
				}
			}
			if currentHookIndex < previousHookIndex {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "reorderHooks",
					Node:      n,
					Data:      map[string]any{"previousHook": preferHooksInOrderOrder[previousHookIndex], "currentHook": call.name},
				})
				return
			}
			previousHookIndex = currentHookIndex
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "hook") {
				inHook = false
				return
			}
			if inHook {
				return
			}
			previousHookIndex = -1
		},
	}
}
