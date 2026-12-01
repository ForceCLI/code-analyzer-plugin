package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-hooks", noHooks) }

// noHooks ports no-hooks.
func noHooks(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	allow := stringsOption(ctx.ObjectOption(0), "allow", nil)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "hook" {
				return
			}
			for _, a := range allow {
				if a == call.name {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpectedHook", Data: map[string]any{"hookName": call.name}})
		},
	}
}
