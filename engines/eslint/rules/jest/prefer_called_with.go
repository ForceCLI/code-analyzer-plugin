package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-called-with", preferCalledWith) }

// preferCalledWith ports prefer-called-with.
func preferCalledWith(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" || matchers1NotModifier(call) != nil {
				return
			}
			matcherName := getAccessorValue(call.matcher)
			if matcherName == "toBeCalled" || matcherName == "toHaveBeenCalled" {
				ctx.Report(linter.ReportDescriptor{MessageID: "preferCalledWith", Data: map[string]any{"matcherName": matcherName}, Node: call.matcher})
			}
		},
	}
}
