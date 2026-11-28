package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-non-null-assertion", noNonNullAssertion) }

// noNonNullAssertion ports no-non-null-assertion.
func noNonNullAssertion(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"TSNonNullExpression": func(n ast.Node) {
			node := n.(*ast.TSNonNullExpression)
			suggest := []linter.SuggestionDescriptor{}
			nonNullOperator := sc.GetTokenAfter(node.Expression, linter.Filter(tsutil.IsNonNullAssertionPunctuator))
			replaceTokenWithOptional := func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(nonNullOperator, "?."))
			}
			removeToken := func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.Remove(nonNullOperator))
			}
			switch parent := node.GetParent().(type) {
			case *ast.MemberExpression:
				if parent.Object != node || tsutil.IsAssignee(parent) {
					break
				}
				switch {
				case parent.Optional:
					suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "suggestOptionalChain", Fix: removeToken})
				case parent.Computed:
					suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "suggestOptionalChain", Fix: replaceTokenWithOptional})
				default:
					suggest = append(suggest, linter.SuggestionDescriptor{
						MessageID: "suggestOptionalChain",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							punctuator := sc.GetTokenAfter(nonNullOperator)
							return linter.Fixes(f.Remove(nonNullOperator), f.InsertTextBefore(punctuator, "?"))
						},
					})
				}
			case *ast.CallExpression:
				if parent.Callee != node {
					break
				}
				if parent.Optional {
					suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "suggestOptionalChain", Fix: removeToken})
				} else {
					suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "suggestOptionalChain", Fix: replaceTokenWithOptional})
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noNonNull", Suggest: suggest})
		},
	}
}
