package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-comparison-matcher", preferComparisonMatcher) }

func preferComparisonMatcherIsString(n ast.Node) bool {
	return isStringNode(n, nil) || n.Type() == "TemplateLiteral"
}

// preferComparisonMatcherFor is upstream's determineMatcher: the
// comparison matcher of an operator, inverted when negated.
func preferComparisonMatcherFor(operator string, negated bool) string {
	if negated {
		switch operator {
		case ">":
			operator = "<="
		case "<":
			operator = ">="
		case ">=":
			operator = "<"
		case "<=":
			operator = ">"
		default:
			return ""
		}
	}
	switch operator {
	case ">":
		return "toBeGreaterThan"
	case "<":
		return "toBeLessThan"
	case ">=":
		return "toBeGreaterThanOrEqual"
	case "<=":
		return "toBeLessThanOrEqual"
	}
	return ""
}

// preferComparisonMatcher ports prefer-comparison-matcher.
func preferComparisonMatcher(ctx *linter.RuleContext) linter.Listeners {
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
			if preferComparisonMatcherIsString(comparison.Left) || preferComparisonMatcherIsString(comparison.Right) ||
				!matchers1IsEqualityMatcher(getAccessorValue(matcher)) || !isBooleanLiteral(matcherArg) {
				return
			}
			hasNot := matchers1NotModifier(call) != nil
			preferred := preferComparisonMatcherFor(comparison.Operator, matcherArg.(*ast.Literal).Value.(bool) == hasNot)
			if preferred == "" {
				return
			}
			expectCallEnd := expect.GetRange()[1]
			ctx.Report(linter.ReportDescriptor{
				MessageID: "useToBeComparison",
				Data:      map[string]any{"preferredMatcher": preferred},
				Node:      matcher,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					sc := ctx.SourceCode
					return []linter.Fix{
						fixer.ReplaceText(comparison, sc.GetText(comparison.Left)),
						fixer.ReplaceTextRange(ast.Range{expectCallEnd, matcher.GetParent().GetRange()[1]}, matchers1ModifierText(call)+"."+preferred),
						fixer.ReplaceText(matcherArg, sc.GetText(comparison.Right)),
					}
				},
			})
		},
	}
}
