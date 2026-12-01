package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-to-have-been-called", preferToHaveBeenCalled) }

// preferToHaveBeenCalled ports prefer-to-have-been-called. Upstream reads
// the type of the matcher's first argument without checking that there
// is one, and throws for toHaveBeenCalledTimes() without arguments; the
// port does not report such a call.
func preferToHaveBeenCalled(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			matcher := call.matcher
			if name := getAccessorValue(matcher); name != "toBeCalledTimes" && name != "toHaveBeenCalledTimes" {
				return
			}
			if len(call.args) == 0 {
				return
			}
			lit, ok := getFirstMatcherArg(call).(*ast.Literal)
			if !ok {
				return
			}
			if v, ok := lit.Value.(float64); !ok || v != 0 {
				return
			}
			var notModifier ast.Node
			for _, m := range call.modifiers {
				if getAccessorValue(m) == "not" {
					notModifier = m
					break
				}
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "preferMatcher",
				Node:      matcher,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					replacement := ".not.toHaveBeenCalled"
					from := matcher
					if notModifier != nil {
						replacement = ".toHaveBeenCalled"
						from = notModifier
					}
					return linter.Fixes(
						fixer.RemoveRange(ast.Range{call.args[0].GetRange()[0], call.args[len(call.args)-1].GetRange()[1]}),
						fixer.ReplaceTextRange(ast.Range{from.GetParent().(*ast.MemberExpression).Object.GetRange()[1], matcher.GetParent().GetRange()[1]}, replacement),
					)
				},
			})
		},
	}
}
