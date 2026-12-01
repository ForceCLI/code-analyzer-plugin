package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// commaSpacing ports comma-spacing.
func commaSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	tokensAndComments := sc.TokensAndComments

	// The options keep upstream's values: an object option without
	// "before" or "after" leaves it undefined, which differs from both
	// true and false.
	var before, after any = false, true
	if ctx.Option(0) != nil {
		options := ctx.ObjectOption(0)
		before, after = options["before"], options["after"]
	}
	differs := func(option any, isSpace bool) bool {
		b, ok := option.(bool)
		return !ok || b != isSpace
	}

	// commaTokensToIgnore are the commas that end holes of arrays.
	commaTokensToIgnore := map[*linter.Token]bool{}

	report := func(token *linter.Token, loc string, otherToken *linter.Token) {
		option := before
		if loc == "after" {
			option = after
		}
		messageID := "unexpected"
		if option == true {
			messageID = "missing"
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      token,
			MessageID: messageID,
			Data:      map[string]any{"loc": loc},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if option == true {
					if loc == "before" {
						return linter.Fixes(f.InsertTextBefore(token, " "))
					}
					return linter.Fixes(f.InsertTextAfter(token, " "))
				}
				if loc == "before" {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{otherToken.Range[1], token.Range[0]}, ""))
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{token.Range[1], otherToken.Range[0]}, ""))
			},
		})
	}

	addNullElementsToIgnoreList := func(n ast.Node) {
		var elements []ast.Node
		switch node := n.(type) {
		case *ast.ArrayExpression:
			elements = node.Elements
		case *ast.ArrayPattern:
			elements = node.Elements
		}
		previousToken := sc.GetFirstToken(n)
		for _, element := range elements {
			var token *linter.Token
			if element == nil {
				token = sc.GetTokenAfter(previousToken)
				if astutils.IsCommaToken(token) {
					commaTokensToIgnore[token] = true
				}
			} else {
				token = sc.GetTokenAfter(element)
			}
			previousToken = token
		}
	}

	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for i, token := range tokensAndComments {
				if !astutils.IsCommaToken(token) {
					continue
				}
				var previousToken, nextToken *linter.Token
				if i > 0 {
					previousToken = tokensAndComments[i-1]
				}
				if i+1 < len(tokensAndComments) {
					nextToken = tokensAndComments[i+1]
				}
				if previousToken != nil &&
					!astutils.IsCommaToken(previousToken) &&
					!commaTokensToIgnore[token] &&
					astutils.IsTokenOnSameLine(previousToken, token) &&
					differs(before, sc.IsSpaceBetweenTokens(previousToken, token)) {
					report(token, "before", previousToken)
				}
				if nextToken != nil &&
					!astutils.IsCommaToken(nextToken) &&
					!astutils.IsClosingParenToken(nextToken) &&
					!astutils.IsClosingBracketToken(nextToken) &&
					!astutils.IsClosingBraceToken(nextToken) &&
					!(after != true && nextToken.Type == "Line") &&
					astutils.IsTokenOnSameLine(token, nextToken) &&
					differs(after, sc.IsSpaceBetweenTokens(token, nextToken)) {
					report(token, "after", nextToken)
				}
			}
		},
		"ArrayExpression": addNullElementsToIgnoreList,
		"ArrayPattern":    addNullElementsToIgnoreList,
	}
}
