package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noConfusingArrow ports no-confusing-arrow.
func noConfusingArrow(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	config := ctx.ObjectOption(0)
	allowParens := optionBool(config, "allowParens", true)
	onlyOneSimpleParam := optionBool(config, "onlyOneSimpleParam", false)
	return linter.Listeners{
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			body := node.Body
			if _, ok := body.(*ast.ConditionalExpression); !ok {
				return
			}
			if allowParens && astutils.IsParenthesised(sc, body) {
				return
			}
			if onlyOneSimpleParam {
				if len(node.Params) != 1 {
					return
				}
				if _, ok := node.Params[0].(*ast.Identifier); !ok {
					return
				}
			}
			d := linter.ReportDescriptor{Node: node, MessageID: "confusing"}
			if allowParens {
				d.Fix = func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(body, "("+sc.GetText(body)+")"))
				}
			}
			ctx.Report(d)
		},
	}
}
