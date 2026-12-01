package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-error-equal", noErrorEqual) }

// noErrorEqual ports no-error-equal, which requires type information.
func noErrorEqual(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			head, ok := call.head.node.GetParent().(*ast.CallExpression)
			if !ok {
				return
			}
			if matcher := getAccessorValue(call.matcher); matcher != "toEqual" && matcher != "toStrictEqual" {
				return
			}
			var argument ast.Node
			if len(head.Arguments) > 0 {
				argument = head.Arguments[0]
			}
			if argument == nil {
				return
			}
			if tu.IsBuiltinSymbolLike(services.Program, services.Checker(), services.GetTypeAtLocation(argument), "Error") {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "equalError"})
			}
		},
	}
}
