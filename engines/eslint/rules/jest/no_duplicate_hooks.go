package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-duplicate-hooks", noDuplicateHooks) }

// noDuplicateHooks ports no-duplicate-hooks.
func noDuplicateHooks(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	hookContexts := []map[string]int{{}}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call != nil && call.kind == "describe" {
				hookContexts = append(hookContexts, map[string]int{})
			}
			if call == nil || call.kind != "hook" {
				return
			}
			currentLayer := hookContexts[len(hookContexts)-1]
			currentLayer[call.name]++
			if currentLayer[call.name] > 1 {
				ctx.Report(linter.ReportDescriptor{MessageID: "noDuplicateHook", Data: map[string]any{"hook": call.name}, Node: n})
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "describe") {
				hookContexts = hookContexts[:len(hookContexts)-1]
			}
		},
	}
}
