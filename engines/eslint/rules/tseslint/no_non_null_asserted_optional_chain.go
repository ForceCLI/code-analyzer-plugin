package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-non-null-asserted-optional-chain", noNonNullAssertedOptionalChain) }

// noNonNullAssertedOptionalChain ports no-non-null-asserted-optional-chain.
func noNonNullAssertedOptionalChain(ctx *linter.RuleContext) linter.Listeners {
	report := func(node, assertion ast.Node) {
		r := assertion.GetRange()
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "noNonNullOptionalChain",
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemovingNonNull",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{r[1] - 1, r[1]}))
				},
			}},
		})
	}
	return linter.Listeners{
		"TSNonNullExpression > ChainExpression": func(node ast.Node) { report(node, node.GetParent()) },
		"ChainExpression > TSNonNullExpression": func(node ast.Node) { report(node, node) },
	}
}
