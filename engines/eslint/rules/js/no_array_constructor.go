package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noArrayConstructor ports no-array-constructor.
func noArrayConstructor(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	hasCommentsInArrayConstructor := func(node, callee ast.Node) bool {
		firstToken := sc.GetFirstToken(node)
		lastToken := sc.GetLastToken(node)
		lastRelevant := sc.GetLastToken(callee)
		for lastRelevant != lastToken && !astutils.IsOpeningParenToken(lastRelevant) {
			lastRelevant = sc.GetTokenAfter(lastRelevant)
		}
		return sc.CommentsExistBetween(firstToken, lastRelevant)
	}
	getArgumentsText := func(node, callee ast.Node) string {
		lastToken := sc.GetLastToken(node)
		if !astutils.IsClosingParenToken(lastToken) {
			return ""
		}
		var current linter.Ranged = callee
		for {
			token := sc.GetTokenAfter(current)
			if token == nil || token == lastToken {
				return ""
			}
			current = token
			if astutils.IsOpeningParenToken(token) {
				return sc.Slice(token.Range[1], lastToken.Range[0])
			}
		}
	}
	check := func(n ast.Node) {
		var callee, typeArguments ast.Node
		var args []ast.Node
		optional := false
		switch x := n.(type) {
		case *ast.CallExpression:
			callee, typeArguments, args, optional = x.Callee, x.TypeArguments, x.Arguments, x.Optional
		case *ast.NewExpression:
			callee, typeArguments, args = x.Callee, x.TypeArguments, x.Arguments
		}
		if !astutils.IsSpecificID(callee, "Array") || typeArguments != nil || (len(args) == 1 && args[0].Type() != "SpreadElement") {
			return
		}
		variable := astutils.GetVariableByName(sc.GetScope(n), "Array")
		// A declared Array is not the global constructor.
		if variable == nil || len(variable.Identifiers) != 0 {
			return
		}
		argsText := getArgumentsText(n, callee)
		nonSpreadCount := 0
		for _, a := range args {
			if a.Type() != "SpreadElement" {
				nonSpreadCount++
			}
		}
		// A fix could change the meaning or lose comments; it is offered
		// as a suggestion instead.
		shouldSuggest := optional || (len(args) > 0 && nonSpreadCount < 2) || hasCommentsInArrayConstructor(n, callee)
		fixText, messageID := "["+argsText+"]", "useLiteral"
		if astutils.IsStartOfExpressionStatement(n) && astutils.NeedsPrecedingSemicolon(sc, n) {
			fixText, messageID = ";["+argsText+"]", "useLiteralAfterSemicolon"
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      n,
			MessageID: "preferLiteral",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if shouldSuggest {
					return nil
				}
				return linter.Fixes(f.ReplaceText(n, fixText))
			},
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: messageID,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if shouldSuggest {
						return linter.Fixes(f.ReplaceText(n, fixText))
					}
					return nil
				},
			}},
		})
	}
	return linter.Listeners{
		"CallExpression": check,
		"NewExpression":  check,
	}
}
