package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	register("no-non-null-asserted-nullish-coalescing", noNonNullAssertedNullishCoalescing)
}

// noNonNullAssertedNullishCoalescing ports
// no-non-null-asserted-nullish-coalescing.
func noNonNullAssertedNullishCoalescing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		`LogicalExpression[operator = "??"] > TSNonNullExpression.left`: func(n ast.Node) {
			node := n.(*ast.TSNonNullExpression)
			if id, ok := node.Expression.(*ast.Identifier); ok {
				variable := astutils.FindVariable(sc.GetScope(node), id.Name)
				if variable != nil && !hasAssignmentBeforeNode(variable, node) {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "noNonNullAssertedNullishCoalescing",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestRemovingNonNull",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.Remove(sc.GetLastToken(node, linter.Filter(tsutil.IsNonNullAssertionPunctuator))))
					},
				}},
			})
		},
	}
}

func hasAssignmentBeforeNode(variable *scope.Variable, node ast.Node) bool {
	end := node.GetRange()[1]
	for _, ref := range variable.References {
		if ref.IsWrite() && ref.Identifier.GetRange()[1] < end {
			return true
		}
	}
	for _, def := range variable.Defs {
		if def.Type != scope.DefVariable {
			continue
		}
		decl, ok := def.Node.(*ast.VariableDeclarator)
		if ok && (decl.Definite || decl.Init != nil) && def.Node.GetRange()[1] < end {
			return true
		}
	}
	return false
}
