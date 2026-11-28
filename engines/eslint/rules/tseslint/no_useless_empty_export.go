package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-useless-empty-export", noUselessEmptyExport) }

// noUselessEmptyExport ports no-useless-empty-export. Upstream also
// listens to TSModuleDeclaration, whose body is a TSModuleBlock and not a
// list of statements, so only the Program is checked.
func noUselessEmptyExport(ctx *linter.RuleContext) linter.Listeners {
	if tsutil.IsDefinitionFile(ctx.Filename) {
		return linter.Listeners{}
	}
	return linter.Listeners{
		"Program": func(n ast.Node) {
			var emptyExports []ast.Node
			foundOtherExport := false
			for _, statement := range n.(*ast.Program).Body {
				if e, ok := statement.(*ast.ExportNamedDeclaration); ok && len(e.Specifiers) == 0 && e.Declaration == nil {
					emptyExports = append(emptyExports, statement)
					continue
				}
				switch statement.Type() {
				case "ExportAllDeclaration", "ExportDefaultDeclaration", "ExportNamedDeclaration", "ExportSpecifier", "ImportDeclaration", "TSExportAssignment", "TSImportEqualsDeclaration":
					foundOtherExport = true
				}
			}
			if !foundOtherExport {
				return
			}
			for _, emptyExport := range emptyExports {
				ctx.Report(linter.ReportDescriptor{
					Node:      emptyExport,
					MessageID: "uselessExport",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.Remove(emptyExport))
					},
				})
			}
		},
	}
}
