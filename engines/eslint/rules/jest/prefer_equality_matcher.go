package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-equality-matcher", preferEqualityMatcher) }

// preferEqualityMatcher ports prefer-equality-matcher.
func preferEqualityMatcher(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" || len(call.args) == 0 {
				return
			}
			expect := matchers1ExpectCall(call)
			if expect == nil {
				return
			}
			// Upstream reads the type of the first argument of expect
			// and throws when expect has none.
			comparison, ok := matchers1FirstArgument(expect).(*ast.BinaryExpression)
			if !ok {
				return
			}
			matcher := call.matcher
			matcherArg := getFirstMatcherArg(call)
			if (comparison.Operator != "===" && comparison.Operator != "!==") ||
				!matchers1IsEqualityMatcher(getAccessorValue(matcher)) || !isBooleanLiteral(matcherArg) {
				return
			}
			matcherValue := matcherArg.(*ast.Literal).Value.(bool)
			hasNot := matchers1NotModifier(call) != nil
			if comparison.Operator == "!==" {
				matcherValue = !matcherValue
			}
			addNotModifier := matcherValue == hasNot
			expectCallEnd := expect.GetRange()[1]
			buildFix := func(equalityMatcher string) func(*linter.RuleFixer) []linter.Fix {
				return func(fixer *linter.RuleFixer) []linter.Fix {
					sc := ctx.SourceCode
					modifierText := matchers1ModifierText(call)
					if addNotModifier {
						modifierText += ".not"
					}
					return []linter.Fix{
						fixer.ReplaceText(comparison, sc.GetText(comparison.Left)),
						fixer.ReplaceTextRange(ast.Range{expectCallEnd, matcher.GetParent().GetRange()[1]}, modifierText+"."+equalityMatcher),
						fixer.ReplaceText(matcherArg, sc.GetText(comparison.Right)),
					}
				}
			}
			var suggest []linter.SuggestionDescriptor
			for _, m := range []string{"toBe", "toEqual", "toStrictEqual"} {
				suggest = append(suggest, linter.SuggestionDescriptor{
					MessageID: "suggestEqualityMatcher",
					Data:      map[string]any{"equalityMatcher": m},
					Fix:       buildFix(m),
				})
			}
			ctx.Report(linter.ReportDescriptor{MessageID: "useEqualityMatcher", Node: matcher, Suggest: suggest})
		},
	}
}
