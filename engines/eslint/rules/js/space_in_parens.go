package js

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// spaceInParens ports space-in-parens.
func spaceInParens(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	always := ctx.Option(0) == "always"
	var exceptionsOption []string
	if list, ok := ctx.ObjectOption(1)["exceptions"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptionsOption = append(exceptionsOption, s)
			}
		}
	}
	var braceException, bracketException, parenException, empty bool
	if len(exceptionsOption) > 0 {
		braceException = slices.Contains(exceptionsOption, "{}")
		bracketException = slices.Contains(exceptionsOption, "[]")
		parenException = slices.Contains(exceptionsOption, "()")
		empty = slices.Contains(exceptionsOption, "empty")
	}
	var openers, closers []string
	if braceException {
		openers, closers = append(openers, "{"), append(closers, "}")
	}
	if bracketException {
		openers, closers = append(openers, "["), append(closers, "]")
	}
	if parenException {
		openers, closers = append(openers, "("), append(closers, ")")
	}
	if empty {
		openers, closers = append(openers, ")"), append(closers, "(")
	}
	isOpenerException := func(t *linter.Token) bool { return slices.Contains(openers, t.Value) }
	isCloserException := func(t *linter.Token) bool { return slices.Contains(closers, t.Value) }

	openerMissingSpace := func(paren, after *linter.Token) bool {
		if sc.IsSpaceBetweenTokens(paren, after) {
			return false
		}
		if !empty && astutils.IsClosingParenToken(after) {
			return false
		}
		if always {
			return !isOpenerException(after)
		}
		return isOpenerException(after)
	}
	openerRejectsSpace := func(paren, after *linter.Token) bool {
		if !astutils.IsTokenOnSameLine(paren, after) || after.Type == "Line" || !sc.IsSpaceBetweenTokens(paren, after) {
			return false
		}
		if always {
			return isOpenerException(after)
		}
		return !isOpenerException(after)
	}
	closerMissingSpace := func(before, paren *linter.Token) bool {
		if sc.IsSpaceBetweenTokens(before, paren) {
			return false
		}
		if !empty && astutils.IsOpeningParenToken(before) {
			return false
		}
		if always {
			return !isCloserException(before)
		}
		return isCloserException(before)
	}
	closerRejectsSpace := func(before, paren *linter.Token) bool {
		if !astutils.IsTokenOnSameLine(before, paren) || !sc.IsSpaceBetweenTokens(before, paren) {
			return false
		}
		if always {
			return isCloserException(before)
		}
		return !isCloserException(before)
	}

	return linter.Listeners{
		"Program": func(node ast.Node) {
			tokens := sc.TokensAndComments
			for i, token := range tokens {
				if !astutils.IsOpeningParenToken(token) && !astutils.IsClosingParenToken(token) {
					continue
				}
				var prev, next *linter.Token
				if i > 0 {
					prev = tokens[i-1]
				}
				if i+1 < len(tokens) {
					next = tokens[i+1]
				}
				if token.Value == "(" && next != nil {
					if openerMissingSpace(token, next) {
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							Loc:       linter.LocOf(token.Loc),
							MessageID: "missingOpeningSpace",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.InsertTextAfter(token, " "))
							},
						})
					}
					if openerRejectsSpace(token, next) {
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							Loc:       linter.LocOf(ast.SourceLocation{Start: token.Loc.End, End: next.Loc.Start}),
							MessageID: "rejectedOpeningSpace",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.RemoveRange(ast.Range{token.Range[1], next.Range[0]}))
							},
						})
					}
				}
				if token.Value == ")" && prev != nil {
					if closerMissingSpace(prev, token) {
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							Loc:       linter.LocOf(token.Loc),
							MessageID: "missingClosingSpace",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.InsertTextBefore(token, " "))
							},
						})
					}
					if closerRejectsSpace(prev, token) {
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							Loc:       linter.LocOf(ast.SourceLocation{Start: prev.Loc.End, End: token.Loc.Start}),
							MessageID: "rejectedClosingSpace",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.RemoveRange(ast.Range{prev.Range[1], token.Range[0]}))
							},
						})
					}
				}
			}
		},
	}
}
