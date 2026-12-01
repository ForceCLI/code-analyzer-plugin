package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("require-to-throw-message", requireToThrowMessage) }

// requireToThrowMessage ports require-to-throw-message.
func requireToThrowMessage(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			matcherName := getAccessorValue(call.matcher)
			if len(call.args) != 0 || (matcherName != "toThrow" && matcherName != "toThrowError") {
				return
			}
			for _, m := range call.modifiers {
				if getAccessorValue(m) == "not" {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "addErrorMessage",
				Data:      map[string]any{"matcherName": matcherName},
				Node:      call.matcher,
			})
		},
	}
}
