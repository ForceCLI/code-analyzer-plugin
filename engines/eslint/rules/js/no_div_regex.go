package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noDivRegex ports no-div-regex.
func noDivRegex(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Literal": func(node ast.Node) {
			token := sc.GetFirstToken(node)
			if token.Type == "RegularExpression" && len(token.Value) > 1 && token.Value[1] == '=' {
				ctx.Report(linter.ReportDescriptor{
					Node:      node.(linter.Locatable),
					MessageID: "unexpected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{token.Range[0] + 1, token.Range[0] + 2}, "[=]"))
					},
				})
			}
		},
	}
}
