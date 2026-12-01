package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// jsxQuotes ports jsx-quotes.
func jsxQuotes(ctx *linter.RuleContext) linter.Listeners {
	quoteOption, _ := ctx.Option(0).(string)
	quote, other, description := `"`, "'", "singlequote"
	if quoteOption == "prefer-single" {
		quote, other, description = "'", `"`, "doublequote"
	}
	usesExpectedQuotes := func(node *ast.Literal) bool {
		value, _ := node.Value.(string)
		return strings.Contains(value, quote) || astutils.IsSurroundedBy(node.Raw, quote)
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			value, ok := node.Value.(*ast.Literal)
			if !ok || !astutils.IsStringLiteral(value) || usesExpectedQuotes(value) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      value,
				MessageID: "unexpected",
				Data:      map[string]any{"description": description},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(value, strings.ReplaceAll(value.Raw, other, quote)))
				},
			})
		},
	}
}
