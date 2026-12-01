package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unneeded-async-expect-function", noUnneededAsyncExpectFunction) }

// noUnneededAsyncExpectFunction ports no-unneeded-async-expect-function.
func noUnneededAsyncExpectFunction(ctx *linter.RuleContext) linter.Listeners {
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
			awaitNode := parent.Arguments[0]
			if !isFunction(awaitNode) || !functionAsync(awaitNode) {
				return
			}
			body, ok := functionBody(awaitNode).(*ast.BlockStatement)
			if !ok || len(body.Body) != 1 {
				return
			}
			statement, ok := body.Body[0].(*ast.ExpressionStatement)
			if !ok {
				return
			}
			await, ok := statement.Expression.(*ast.AwaitExpression)
			if !ok || typeOf(await.Argument) != "CallExpression" {
				return
			}
			inner := await.Argument
			ctx.Report(linter.ReportDescriptor{
				Node:      awaitNode,
				MessageID: "noAsyncWrapperForExpectedPromise",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceTextRange(awaitNode.GetRange(), ctx.SourceCode.GetText(inner)))
				},
			})
		},
	}
}
