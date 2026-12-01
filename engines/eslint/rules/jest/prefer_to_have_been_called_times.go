package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-to-have-been-called-times", preferToHaveBeenCalledTimes) }

// preferToHaveBeenCalledTimes ports prefer-to-have-been-called-times.
// Upstream reads the type of expect's first argument without checking
// that there is one, and throws for expect() without arguments; the port
// does not report such a call.
func preferToHaveBeenCalledTimes(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			expect, ok := call.head.node.GetParent().(*ast.CallExpression)
			if !ok {
				return
			}
			matcher := call.matcher
			if !is(matcher, "toHaveLength") {
				return
			}
			if len(expect.Arguments) == 0 {
				return
			}
			argument, ok := expect.Arguments[0].(*ast.MemberExpression)
			if !ok || !is(argument.Property, "calls") {
				return
			}
			object, ok := argument.Object.(*ast.MemberExpression)
			if !ok || !is(object.Property, "mock") {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "preferMatcher",
				Node:      matcher,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					matcherParent := matcher.GetParent().(*ast.MemberExpression)
					return linter.Fixes(
						fixer.RemoveRange(ast.Range{object.Property.GetRange()[0] - 1, argument.GetRange()[1]}),
						fixer.ReplaceTextRange(ast.Range{matcherParent.Object.GetRange()[1], matcherParent.GetRange()[1]}, ".toHaveBeenCalledTimes"),
					)
				},
			})
		},
	}
}
