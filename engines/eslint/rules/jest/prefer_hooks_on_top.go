package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-hooks-on-top", preferHooksOnTop) }

// preferHooksOnTop ports prefer-hooks-on-top.
func preferHooksOnTop(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	hooksContext := []bool{false}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if p.isType(n, "test") {
				hooksContext[len(hooksContext)-1] = true
			}
			if hooksContext[len(hooksContext)-1] && p.isType(n, "hook") {
				ctx.Report(linter.ReportDescriptor{MessageID: "noHookOnTop", Node: n})
			}
			hooksContext = append(hooksContext, false)
		},
		"CallExpression:exit": func(ast.Node) {
			hooksContext = hooksContext[:len(hooksContext)-1]
		},
	}
}
