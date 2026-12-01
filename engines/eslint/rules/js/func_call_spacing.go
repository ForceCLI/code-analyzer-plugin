package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// funcCallSpacingBlockComment matches a block comment that is on one line,
// as /\/\*.*?\*\//gu does.
var funcCallSpacingBlockComment = regexp.MustCompile(`/\*[^\n\r\x{2028}\x{2029}]*?\*/`)

// funcCallSpacingIsJSWhitespace reports whether r matches /\s/u.
func funcCallSpacingIsJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// funcCallSpacing ports func-call-spacing.
func funcCallSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	never := ctx.Option(0) != "always"
	allowNewlines := !never && optionBool(ctx.ObjectOption(1), "allowNewlines", false)

	checkSpacing := func(node ast.Node, optional bool, leftToken, rightToken *linter.Token) {
		textBetweenTokens := funcCallSpacingBlockComment.ReplaceAllString(sc.Slice(leftToken.Range[1], rightToken.Range[0]), "")
		hasWhitespace := strings.IndexFunc(textBetweenTokens, funcCallSpacingIsJSWhitespace) >= 0
		hasNewline := hasWhitespace && astutils.LineBreakPattern.MatchString(textBetweenTokens)

		switch {
		case never && hasWhitespace:
			end := ast.Position{Line: rightToken.Loc.Start.Line, Column: rightToken.Loc.Start.Column - 1}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       &linter.ReportLoc{Start: leftToken.Loc.End, End: &end},
				MessageID: "unexpectedWhitespace",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if sc.CommentsExistBetween(leftToken, rightToken) {
						return nil
					}
					if optional {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{leftToken.Range[1], rightToken.Range[0]}, "?."))
					}
					if hasNewline {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{leftToken.Range[1], rightToken.Range[0]}))
				},
			})
		case !never && !hasWhitespace:
			end := rightToken.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       &linter.ReportLoc{Start: ast.Position{Line: leftToken.Loc.End.Line, Column: leftToken.Loc.End.Column - 1}, End: &end},
				MessageID: "missing",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if optional {
						return nil
					}
					return linter.Fixes(f.InsertTextBefore(rightToken, " "))
				},
			})
		case !never && !allowNewlines && hasNewline:
			end := rightToken.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       &linter.ReportLoc{Start: leftToken.Loc.End, End: &end},
				MessageID: "unexpectedNewline",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if !optional || sc.CommentsExistBetween(leftToken, rightToken) {
						return nil
					}
					r := ast.Range{leftToken.Range[1], rightToken.Range[0]}
					qdToken := sc.GetTokenAfter(leftToken)
					if qdToken.Range[0] == leftToken.Range[1] {
						return linter.Fixes(f.ReplaceTextRange(r, "?. "))
					}
					if qdToken.Range[1] == rightToken.Range[0] {
						return linter.Fixes(f.ReplaceTextRange(r, " ?."))
					}
					return linter.Fixes(f.ReplaceTextRange(r, " ?. "))
				},
			})
		}
	}

	checkCall := func(node ast.Node, callee ast.Node, optional bool) {
		lastToken := sc.GetLastToken(node)
		lastCalleeToken := sc.GetLastToken(callee)
		parenToken := sc.GetFirstTokenBetween(lastCalleeToken, lastToken, linter.Filter(astutils.IsOpeningParenToken))
		if parenToken == nil || parenToken.Range[1] >= node.GetRange()[1] {
			return
		}
		prevToken := sc.GetTokenBefore(parenToken, linter.Filter(astutils.Not(astutils.IsQuestionDotToken)))
		checkSpacing(node, optional, prevToken, parenToken)
	}

	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			checkCall(node, node.Callee, node.Optional)
		},
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			checkCall(node, node.Callee, false)
		},
		"ImportExpression": func(n ast.Node) {
			leftToken := sc.GetFirstToken(n)
			rightToken := sc.GetTokenAfter(leftToken)
			checkSpacing(n, false, leftToken, rightToken)
		},
	}
}

// noSpacedFunc ports no-spaced-func.
func noSpacedFunc(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	detectOpenSpaces := func(node ast.Node, callee ast.Node) {
		lastCalleeToken := sc.GetLastToken(callee)
		prevToken := lastCalleeToken
		parenToken := sc.GetTokenAfter(lastCalleeToken)
		end := node.GetRange()[1]
		for parenToken != nil && parenToken.Range[1] < end && parenToken.Value != "(" {
			prevToken = parenToken
			parenToken = sc.GetTokenAfter(parenToken)
		}
		if parenToken != nil && parenToken.Range[1] < end && sc.IsSpaceBetweenTokens(prevToken, parenToken) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocAt(lastCalleeToken.Loc.Start),
				MessageID: "noSpacedFunction",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{prevToken.Range[1], parenToken.Range[0]}))
				},
			})
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) { detectOpenSpaces(n, n.(*ast.CallExpression).Callee) },
		"NewExpression":  func(n ast.Node) { detectOpenSpaces(n, n.(*ast.NewExpression).Callee) },
	}
}
