package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-to-contain", preferToContain) }

// preferToContainIncludesCall ports isFixableIncludesCallExpression: a
// call of an `includes` member with one argument that is not a spread
// element.
func preferToContainIncludesCall(n ast.Node) (*ast.CallExpression, *ast.MemberExpression) {
	call, ok := n.(*ast.CallExpression)
	if !ok {
		return nil, nil
	}
	callee, ok := call.Callee.(*ast.MemberExpression)
	if !ok || !is(callee.Property, "includes") || len(call.Arguments) != 1 || call.Arguments[0].Type() == "SpreadElement" {
		return nil, nil
	}
	return call, callee
}

// preferToContain ports prefer-to-contain.
func preferToContain(ctx *linter.RuleContext) linter.Listeners {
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
			first := matchers1FirstArgument(expect)
			matcher := call.matcher
			matcherArg := getFirstMatcherArg(call)
			if first == nil || matcherArg.Type() == "SpreadElement" || !matchers1IsEqualityMatcher(getAccessorValue(matcher)) || !isBooleanLiteral(matcherArg) {
				return
			}
			includesCall, callee := preferToContainIncludesCall(first)
			if includesCall == nil {
				return
			}
			hasNot := matchers1NotModifier(call) != nil
			expectCallEnd := expect.GetRange()[1]
			ctx.Report(linter.ReportDescriptor{
				MessageID: "useToContain",
				Node:      matcher,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					replacement := ".toContain"
					if matcherArg.(*ast.Literal).Value.(bool) == hasNot {
						replacement = ".not.toContain"
					}
					return []linter.Fix{
						fixer.RemoveRange(ast.Range{matchers1AccessStart(ctx.SourceCode, callee), includesCall.GetRange()[1]}),
						fixer.ReplaceTextRange(ast.Range{expectCallEnd, matcher.GetParent().GetRange()[1]}, replacement),
						fixer.ReplaceText(call.args[0], ctx.SourceCode.GetText(includesCall.Arguments[0])),
					}
				},
			})
		},
	}
}
