package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("max-expects", maxExpects) }

// structure1MaxOption returns the number of the max option, which the
// rule's defaultOptions give when the configuration does not.
func structure1MaxOption(ctx *linter.RuleContext) any {
	return ctx.ObjectOption(0)["max"]
}

// maxExpects ports max-expects.
func maxExpects(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	maxOption := structure1MaxOption(ctx)
	max, _ := maxOption.(float64)
	count := 0
	maybeResetCount := func(n ast.Node) {
		parent := n.GetParent()
		if typeOf(parent) != "CallExpression" || p.isType(parent, "test") {
			count = 0
		}
	}
	return linter.Listeners{
		"FunctionExpression":           maybeResetCount,
		"FunctionExpression:exit":      maybeResetCount,
		"ArrowFunctionExpression":      maybeResetCount,
		"ArrowFunctionExpression:exit": maybeResetCount,
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call != nil && call.kind == "test" {
				count = 0
			}
			if call == nil || call.kind != "expect" || typeOf(call.head.node.GetParent()) == "MemberExpression" {
				return
			}
			count++
			if float64(count) > max {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "exceededMaxAssertion", Data: map[string]any{"count": count, "max": maxOption}})
			}
		},
	}
}
