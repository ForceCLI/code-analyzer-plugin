package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-to-have-length", preferToHaveLength) }

// preferToHaveLength ports prefer-to-have-length.
func preferToHaveLength(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			expect := matchers1ExpectCall(call)
			if expect == nil {
				return
			}
			matcher := call.matcher
			if !matchers1IsEqualityMatcher(getAccessorValue(matcher)) {
				return
			}
			// Upstream reads the type of the first argument of expect
			// and throws when expect has none.
			argument, ok := matchers1FirstArgument(expect).(*ast.MemberExpression)
			if !ok || !is(argument.Property, "length") {
				return
			}
			member := matcher.GetParent().(*ast.MemberExpression)
			ctx.Report(linter.ReportDescriptor{
				MessageID: "useToHaveLength",
				Node:      matcher,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return []linter.Fix{
						fixer.RemoveRange(ast.Range{matchers1AccessStart(ctx.SourceCode, argument), argument.GetRange()[1]}),
						fixer.ReplaceTextRange(ast.Range{member.Object.GetRange()[1], member.GetRange()[1]}, ".toHaveLength"),
					}
				},
			})
		},
	}
}
