package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// braceStyle ports brace-style.
func braceStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	style, _ := ctx.Option(0).(string)
	if style == "" {
		style = "1tbs"
	}
	allowSingleLine := optionBool(ctx.ObjectOption(1), "allowSingleLine", false)

	// removeNewlineBetween fixes a line break between two tokens, unless a
	// comment is between them.
	removeNewlineBetween := func(firstToken, secondToken *linter.Token) func(*linter.RuleFixer) []linter.Fix {
		// Only whitespace and comments separate two adjacent tokens.
		if sc.CommentsExistBetween(firstToken, secondToken) {
			return nil
		}
		return func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.ReplaceTextRange(ast.Range{firstToken.Range[1], secondToken.Range[0]}, " "))
		}
	}

	validateCurlyPair := func(openingCurly, closingCurly *linter.Token) {
		tokenBeforeOpeningCurly := sc.GetTokenBefore(openingCurly)
		tokenAfterOpeningCurly := sc.GetTokenAfter(openingCurly)
		tokenBeforeClosingCurly := sc.GetTokenBefore(closingCurly)
		singleLineException := allowSingleLine && astutils.IsTokenOnSameLine(openingCurly, closingCurly)

		if style != "allman" && !astutils.IsTokenOnSameLine(tokenBeforeOpeningCurly, openingCurly) {
			ctx.Report(linter.ReportDescriptor{
				Node:      openingCurly,
				MessageID: "nextLineOpen",
				Fix:       removeNewlineBetween(tokenBeforeOpeningCurly, openingCurly),
			})
		}
		if style == "allman" && astutils.IsTokenOnSameLine(tokenBeforeOpeningCurly, openingCurly) && !singleLineException {
			ctx.Report(linter.ReportDescriptor{
				Node:      openingCurly,
				MessageID: "sameLineOpen",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(openingCurly, "\n"))
				},
			})
		}
		if astutils.IsTokenOnSameLine(openingCurly, tokenAfterOpeningCurly) && tokenAfterOpeningCurly != closingCurly && !singleLineException {
			ctx.Report(linter.ReportDescriptor{
				Node:      openingCurly,
				MessageID: "blockSameLine",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(openingCurly, "\n"))
				},
			})
		}
		if tokenBeforeClosingCurly != openingCurly && !singleLineException && astutils.IsTokenOnSameLine(tokenBeforeClosingCurly, closingCurly) {
			ctx.Report(linter.ReportDescriptor{
				Node:      closingCurly,
				MessageID: "singleLineClose",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(closingCurly, "\n"))
				},
			})
		}
	}

	// validateCurlyBeforeKeyword checks the line break between a closing
	// brace and the keyword after it (else, catch or finally).
	validateCurlyBeforeKeyword := func(curlyToken *linter.Token) {
		keywordToken := sc.GetTokenAfter(curlyToken)
		if style == "1tbs" && !astutils.IsTokenOnSameLine(curlyToken, keywordToken) {
			ctx.Report(linter.ReportDescriptor{
				Node:      curlyToken,
				MessageID: "nextLineClose",
				Fix:       removeNewlineBetween(curlyToken, keywordToken),
			})
		}
		if style != "1tbs" && astutils.IsTokenOnSameLine(curlyToken, keywordToken) {
			ctx.Report(linter.ReportDescriptor{
				Node:      curlyToken,
				MessageID: "sameLineClose",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(curlyToken, "\n"))
				},
			})
		}
	}

	return linter.Listeners{
		"BlockStatement": func(n ast.Node) {
			if !astutils.StatementListParents[n.GetParent().Type()] {
				validateCurlyPair(sc.GetFirstToken(n), sc.GetLastToken(n))
			}
		},
		"StaticBlock": func(n ast.Node) {
			// The first token is the static keyword.
			validateCurlyPair(sc.GetFirstToken(n, linter.Skip(1)), sc.GetLastToken(n))
		},
		"ClassBody": func(n ast.Node) {
			validateCurlyPair(sc.GetFirstToken(n), sc.GetLastToken(n))
		},
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			closingCurly := sc.GetLastToken(node)
			var openingCurly *linter.Token
			if len(node.Cases) > 0 {
				openingCurly = sc.GetTokenBefore(node.Cases[0])
			} else {
				openingCurly = sc.GetTokenBefore(closingCurly)
			}
			validateCurlyPair(openingCurly, closingCurly)
		},
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			if _, ok := node.Consequent.(*ast.BlockStatement); ok && node.Alternate != nil {
				validateCurlyBeforeKeyword(sc.GetLastToken(node.Consequent))
			}
		},
		"TryStatement": func(n ast.Node) {
			node := n.(*ast.TryStatement)
			validateCurlyBeforeKeyword(sc.GetLastToken(node.Block))
			if node.Handler != nil && node.Finalizer != nil {
				validateCurlyBeforeKeyword(sc.GetLastToken(node.Handler.(*ast.CatchClause).Body))
			}
		},
	}
}
