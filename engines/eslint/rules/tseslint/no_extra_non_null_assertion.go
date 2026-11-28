package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-extra-non-null-assertion", noExtraNonNullAssertion) }

// noExtraNonNullAssertion ports no-extra-non-null-assertion.
func noExtraNonNullAssertion(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node) {
		r := node.GetRange()
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "noExtraNonNullAssertion",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.RemoveRange(ast.Range{r[1] - 1, r[1]}))
			},
		})
	}
	return linter.Listeners{
		"CallExpression[optional = true] > TSNonNullExpression.callee":   check,
		"MemberExpression[optional = true] > TSNonNullExpression.object": check,
		"TSNonNullExpression > TSNonNullExpression":                      check,
	}
}
