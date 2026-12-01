package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-expect-resolves", preferExpectResolves) }

// preferExpectResolves ports prefer-expect-resolves. Upstream reads the
// type of expect's first argument without checking that there is one,
// and throws for expect() without arguments; the port does not report
// such a call. Upstream's fix removes the text from `await` to the start
// of the awaited expression, which leaves the closing parenthesis of a
// parenthesized expression (expect(await (a)) becomes expect(a))); the
// port removes the text from `await` to the token after it.
func preferExpectResolves(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			parent, ok := call.head.node.GetParent().(*ast.CallExpression)
			if !ok || len(parent.Arguments) == 0 {
				return
			}
			awaitNode, ok := parent.Arguments[0].(*ast.AwaitExpression)
			if !ok {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      awaitNode,
				MessageID: "expectResolves",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(
						fixer.InsertTextBefore(parent, "await "),
						fixer.RemoveRange(ast.Range{awaitNode.GetRange()[0], ctx.SourceCode.GetTokenAfter(ctx.SourceCode.GetFirstToken(awaitNode)).GetRange()[0]}),
						fixer.InsertTextAfter(parent, ".resolves"),
					)
				},
			})
		},
	}
}
