package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-import-type-side-effects", noImportTypeSideEffects) }

// noImportTypeSideEffects ports no-import-type-side-effects.
func noImportTypeSideEffects(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		`ImportDeclaration[importKind!="type"]`: func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if len(node.Specifiers) == 0 {
				return
			}
			var specifiers []*ast.ImportSpecifier
			for _, s := range node.Specifiers {
				specifier, ok := s.(*ast.ImportSpecifier)
				if !ok || specifier.ImportKind != "type" {
					return
				}
				specifiers = append(specifiers, specifier)
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "useTopLevelQualifier",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					var fixes []linter.Fix
					for _, specifier := range specifiers {
						qualifier := sc.GetFirstToken(specifier, linter.Filter(tsutil.IsTypeKeyword))
						fixes = append(fixes, f.RemoveRange(ast.Range{qualifier.Range[0], specifier.Imported.GetRange()[0]}))
					}
					importKeyword := sc.GetFirstToken(node, linter.Filter(tsutil.IsImportKeyword))
					return append(fixes, f.InsertTextAfter(importKeyword, " type"))
				},
			})
		},
	}
}
