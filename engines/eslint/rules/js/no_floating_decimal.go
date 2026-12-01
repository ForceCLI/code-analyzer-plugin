package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noFloatingDecimal ports no-floating-decimal.
func noFloatingDecimal(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if _, ok := node.Value.(float64); !ok {
				return
			}
			if strings.HasPrefix(node.Raw, ".") {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "leading",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						tokenBefore := sc.GetTokenBefore(node)
						needsSpaceBefore := false
						if tokenBefore != nil && tokenBefore.Range[1] == node.Range[0] {
							first, ok := astutils.FirstTokenOf("0" + node.Raw)
							needsSpaceBefore = !ok || !astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBefore), first)
						}
						text := "0"
						if needsSpaceBefore {
							text = " 0"
						}
						return linter.Fixes(f.InsertTextBefore(node, text))
					},
				})
			}
			if strings.Index(node.Raw, ".") == len(node.Raw)-1 {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "trailing",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(node, "0"))
					},
				})
			}
		},
	}
}
