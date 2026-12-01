package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-strict-equal", preferStrictEqual) }

// preferStrictEqual ports prefer-strict-equal.
func preferStrictEqual(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" || !is(call.matcher, "toEqual") {
				return
			}
			matcher := call.matcher
			ctx.Report(linter.ReportDescriptor{
				MessageID: "useToStrictEqual",
				Node:      matcher,
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestReplaceWithStrictEqual",
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(replaceAccessorFixer(fixer, matcher, "toStrictEqual"))
					},
				}},
			})
		},
	}
}
