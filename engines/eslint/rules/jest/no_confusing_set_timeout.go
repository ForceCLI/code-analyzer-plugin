package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-confusing-set-timeout", noConfusingSetTimeout) }

// noConfusingSetTimeout ports no-confusing-set-timeout.
func noConfusingSetTimeout(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	seenJestTimeout := false
	shouldEmitOrderSetTimeout := false
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil {
				return
			}
			setTimeout := "setTimeout"
			if call.kind != "jest" || len(call.members) != 1 || !isIdentifier(call.members[0], &setTimeout) {
				shouldEmitOrderSetTimeout = true
				return
			}
			if t := ctx.SourceCode.GetScope(n).Type; t != scope.TypeGlobal && t != scope.TypeModule {
				ctx.Report(linter.ReportDescriptor{MessageID: "globalSetTimeout", Node: n})
			}
			if shouldEmitOrderSetTimeout {
				ctx.Report(linter.ReportDescriptor{MessageID: "orderSetTimeout", Node: n})
			}
			if seenJestTimeout {
				ctx.Report(linter.ReportDescriptor{MessageID: "multipleSetTimeouts", Node: n})
			}
			seenJestTimeout = true
		},
	}
}
