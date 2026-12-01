package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// multilineTernary ports multiline-ternary.
func multilineTernary(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option, _ := ctx.Option(0).(string)
	multiline := option != "never"
	allowSingleLine := option == "always-multiline"
	notClosingParen := linter.Filter(astutils.Not(astutils.IsClosingParenToken))

	span := func(first, last *linter.Token) *linter.ReportLoc {
		end := last.Loc.End
		return &linter.ReportLoc{Start: first.Loc.Start, End: &end}
	}

	return linter.Listeners{
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			questionToken := sc.GetTokenAfter(node.Test, notClosingParen)
			colonToken := sc.GetTokenAfter(node.Consequent, notClosingParen)

			firstTokenOfTest := sc.GetFirstToken(node)
			lastTokenOfTest := sc.GetTokenBefore(questionToken)
			firstTokenOfConsequent := sc.GetTokenAfter(questionToken)
			lastTokenOfConsequent := sc.GetTokenBefore(colonToken)
			firstTokenOfAlternate := sc.GetTokenAfter(colonToken)

			areTestAndConsequentOnSameLine := astutils.IsTokenOnSameLine(lastTokenOfTest, firstTokenOfConsequent)
			areConsequentAndAlternateOnSameLine := astutils.IsTokenOnSameLine(lastTokenOfConsequent, firstTokenOfAlternate)
			hasComments := len(sc.GetCommentsInside(node)) > 0

			// removeLineBreaks removes the text around a token that is not on
			// the line of the token before or after it.
			removeLineBreaks := func(before, token, after *linter.Token) func(*linter.RuleFixer) []linter.Fix {
				return func(f *linter.RuleFixer) []linter.Fix {
					if hasComments {
						return nil
					}
					var fixes []linter.Fix
					if !astutils.IsTokenOnSameLine(before, token) {
						fixes = append(fixes, f.RemoveRange(ast.Range{before.Range[1], token.Range[0]}))
					}
					if !astutils.IsTokenOnSameLine(token, after) {
						fixes = append(fixes, f.RemoveRange(ast.Range{token.Range[1], after.Range[0]}))
					}
					return fixes
				}
			}
			insertLineBreak := func(before, token *linter.Token) func(*linter.RuleFixer) []linter.Fix {
				return func(f *linter.RuleFixer) []linter.Fix {
					if hasComments {
						return nil
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{before.Range[1], token.Range[0]}, "\n"))
				}
			}

			if !multiline {
				if !areTestAndConsequentOnSameLine {
					ctx.Report(linter.ReportDescriptor{
						Node:      node.Test,
						Loc:       span(firstTokenOfTest, lastTokenOfTest),
						MessageID: "unexpectedTestCons",
						Fix:       removeLineBreaks(lastTokenOfTest, questionToken, firstTokenOfConsequent),
					})
				}
				if !areConsequentAndAlternateOnSameLine {
					ctx.Report(linter.ReportDescriptor{
						Node:      node.Consequent,
						Loc:       span(firstTokenOfConsequent, lastTokenOfConsequent),
						MessageID: "unexpectedConsAlt",
						Fix:       removeLineBreaks(lastTokenOfConsequent, colonToken, firstTokenOfAlternate),
					})
				}
				return
			}
			if allowSingleLine && node.Loc.Start.Line == node.Loc.End.Line {
				return
			}
			if areTestAndConsequentOnSameLine {
				ctx.Report(linter.ReportDescriptor{
					Node:      node.Test,
					Loc:       span(firstTokenOfTest, lastTokenOfTest),
					MessageID: "expectedTestCons",
					Fix:       insertLineBreak(lastTokenOfTest, questionToken),
				})
			}
			if areConsequentAndAlternateOnSameLine {
				ctx.Report(linter.ReportDescriptor{
					Node:      node.Consequent,
					Loc:       span(firstTokenOfConsequent, lastTokenOfConsequent),
					MessageID: "expectedConsAlt",
					Fix:       insertLineBreak(lastTokenOfConsequent, colonToken),
				})
			}
		},
	}
}
