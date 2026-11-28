package tseslint

import (
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-type-constraint", noUnnecessaryTypeConstraint) }

// noUnnecessaryTypeConstraint ports no-unnecessary-type-constraint.
func noUnnecessaryTypeConstraint(ctx *linter.RuleContext) linter.Listeners {
	unnecessaryConstraints := map[string]string{"TSAnyKeyword": "any", "TSUnknownKeyword": "unknown"}
	requiresDisambiguation := false
	switch strings.ToLower(filepath.Ext(ctx.Filename)) {
	case ".cts", ".mts", ".tsx":
		requiresDisambiguation = true
	}
	checkNode := func(node *ast.TSTypeParameter, inArrowFunction bool) {
		constraint, ok := unnecessaryConstraints[node.Constraint.Type()]
		if !ok {
			return
		}
		shouldAddTrailingComma := func() bool {
			if !inArrowFunction || !requiresDisambiguation {
				return false
			}
			params := node.GetParent().(*ast.TSTypeParameterDeclaration).Params
			after := ctx.SourceCode.GetTokensAfter(node)
			return len(params) == 1 && (len(after) == 0 || after[0].Value != ",") && node.Default == nil
		}
		name := node.Name.(*ast.Identifier)
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "unnecessaryConstraint",
			Data:      map[string]any{"name": name.Name, "constraint": constraint},
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "removeUnnecessaryConstraint",
				Data:      map[string]any{"constraint": constraint},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					text := ""
					if shouldAddTrailingComma() {
						text = ","
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{name.Range[1], node.Constraint.GetRange()[1]}, text))
				},
			}},
		})
	}
	return linter.Listeners{
		":not(ArrowFunctionExpression) > TSTypeParameterDeclaration > TSTypeParameter[constraint]": func(n ast.Node) {
			checkNode(n.(*ast.TSTypeParameter), false)
		},
		"ArrowFunctionExpression > TSTypeParameterDeclaration > TSTypeParameter[constraint]": func(n ast.Node) {
			checkNode(n.(*ast.TSTypeParameter), true)
		},
	}
}
