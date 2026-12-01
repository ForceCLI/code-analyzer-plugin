package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// blockSpacing ports block-spacing.
func blockSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	always := ctx.Option(0) != "never"
	messageID := "extra"
	if always {
		messageID = "missing"
	}

	getOpenBrace := func(node ast.Node) *linter.Token {
		switch n := node.(type) {
		case *ast.SwitchStatement:
			if len(n.Cases) > 0 {
				return sc.GetTokenBefore(n.Cases[0])
			}
			return sc.GetLastToken(node, linter.Skip(1))
		case *ast.StaticBlock:
			// The first token is "static".
			return sc.GetFirstToken(node, linter.Skip(1))
		}
		return sc.GetFirstToken(node)
	}
	isValid := func(left, right *linter.Token) bool {
		return !astutils.IsTokenOnSameLine(left, right) || sc.IsSpaceBetweenTokens(left, right) == always
	}

	checkSpacingInsideBraces := func(node ast.Node) {
		openBrace := getOpenBrace(node)
		closeBrace := sc.GetLastToken(node)
		firstToken := sc.GetTokenAfter(openBrace, linter.IncludeComments())
		lastToken := sc.GetTokenBefore(closeBrace, linter.IncludeComments())
		if openBrace.Type != "Punctuator" || openBrace.Value != "{" || closeBrace.Type != "Punctuator" || closeBrace.Value != "}" || firstToken == closeBrace {
			return
		}
		if !always && firstToken.Type == "Line" {
			return
		}
		if !isValid(openBrace, firstToken) {
			loc := openBrace.Loc
			if messageID == "extra" {
				loc = ast.SourceLocation{Start: openBrace.Loc.End, End: firstToken.Loc.Start}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(loc),
				MessageID: messageID,
				Data:      map[string]any{"location": "after", "token": openBrace.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if always {
						return linter.Fixes(f.InsertTextBefore(firstToken, " "))
					}
					return linter.Fixes(f.RemoveRange(ast.Range{openBrace.Range[1], firstToken.Range[0]}))
				},
			})
		}
		if !isValid(lastToken, closeBrace) {
			loc := closeBrace.Loc
			if messageID == "extra" {
				loc = ast.SourceLocation{Start: lastToken.Loc.End, End: closeBrace.Loc.Start}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(loc),
				MessageID: messageID,
				Data:      map[string]any{"location": "before", "token": closeBrace.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if always {
						return linter.Fixes(f.InsertTextAfter(lastToken, " "))
					}
					return linter.Fixes(f.RemoveRange(ast.Range{lastToken.Range[1], closeBrace.Range[0]}))
				},
			})
		}
	}

	return linter.Listeners{
		"BlockStatement":  checkSpacingInsideBraces,
		"StaticBlock":     checkSpacingInsideBraces,
		"SwitchStatement": checkSpacingInsideBraces,
	}
}
