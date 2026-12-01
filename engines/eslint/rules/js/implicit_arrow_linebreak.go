package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// implicitArrowLinebreak ports implicit-arrow-linebreak.
func implicitArrowLinebreak(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option, _ := ctx.Option(0).(string)
	if option == "" {
		option = "beside"
	}
	return linter.Listeners{
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			if _, ok := node.Body.(*ast.BlockStatement); ok {
				return
			}
			arrowToken := sc.GetTokenBefore(node.Body, linter.Filter(astutils.Not(astutils.IsOpeningParenToken)))
			firstTokenOfBody := sc.GetTokenAfter(arrowToken)
			sameLine := arrowToken.Loc.End.Line == firstTokenOfBody.Loc.Start.Line
			if sameLine && option == "below" {
				ctx.Report(linter.ReportDescriptor{
					Node:      firstTokenOfBody,
					MessageID: "expected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextBefore(firstTokenOfBody, "\n"))
					},
				})
			} else if !sameLine && option == "beside" {
				ctx.Report(linter.ReportDescriptor{
					Node:      firstTokenOfBody,
					MessageID: "unexpected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if sc.GetFirstTokenBetween(arrowToken, firstTokenOfBody, linter.IncludeComments(), linter.Filter(astutils.IsCommentToken)) != nil {
							return nil
						}
						return linter.Fixes(f.ReplaceTextRange(ast.Range{arrowToken.Range[1], firstTokenOfBody.Range[0]}, " "))
					},
				})
			}
		},
	}
}
