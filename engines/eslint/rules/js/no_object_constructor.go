package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noObjectConstructor ports no-object-constructor.
func noObjectConstructor(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	needsParentheses := func(node ast.Node) bool {
		if astutils.IsStartOfExpressionStatement(node) {
			return true
		}
		prevToken := sc.GetTokenBefore(node)
		return prevToken != nil && astutils.IsArrowToken(prevToken)
	}
	check := func(n ast.Node) {
		var callee ast.Node
		var args []ast.Node
		switch x := n.(type) {
		case *ast.CallExpression:
			callee, args = x.Callee, x.Arguments
		case *ast.NewExpression:
			callee, args = x.Callee, x.Arguments
		}
		if !astutils.IsSpecificID(callee, "Object") || len(args) > 0 {
			return
		}
		variable := astutils.GetVariableByName(sc.GetScope(n), "Object")
		if variable == nil || len(variable.Identifiers) != 0 {
			return
		}
		replacement, fixText, messageID := "{}", "{}", "useLiteral"
		if needsParentheses(n) {
			replacement, fixText = "({})", "({})"
			if astutils.NeedsPrecedingSemicolon(sc, n) {
				fixText, messageID = ";({})", "useLiteralAfterSemicolon"
			}
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      n,
			MessageID: "preferLiteral",
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: messageID,
				Data:      map[string]any{"replacement": replacement},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(n, fixText))
				},
			}},
		})
	}
	return linter.Listeners{
		"CallExpression": check,
		"NewExpression":  check,
	}
}
