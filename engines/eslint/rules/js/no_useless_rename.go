package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUselessRename ports no-useless-rename.
func noUselessRename(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	ignoreDestructuring, ignoreImport, ignoreExport := optionBool(options, "ignoreDestructuring", false), optionBool(options, "ignoreImport", false), optionBool(options, "ignoreExport", false)
	reportError := func(node, initial ast.Node, kind string) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "unnecessarilyRenamed",
			Data:      map[string]any{"name": astutils.GetModuleExportName(initial), "type": kind},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				var replacement ast.Node
				switch n := node.(type) {
				case *ast.Property:
					replacement = n.Value
				case *ast.ImportSpecifier:
					replacement = n.Local
				case *ast.ExportSpecifier:
					replacement = n.Local
				}
				if len(sc.GetCommentsInside(node)) > len(sc.GetCommentsInside(replacement)) {
					return nil
				}
				if ap, ok := replacement.(*ast.AssignmentPattern); ok && astutils.IsParenthesised(sc, ap.Left) {
					return nil
				}
				return linter.Fixes(f.ReplaceText(node, sc.GetText(replacement)))
			},
		})
	}
	return linter.Listeners{
		"ObjectPattern": func(n ast.Node) {
			if ignoreDestructuring {
				return
			}
			for _, p := range n.(*ast.ObjectPattern).Properties {
				property, ok := p.(*ast.Property)
				if !ok || property.Shorthand || property.Computed {
					continue
				}
				key, okKey := "", false
				switch k := property.Key.(type) {
				case *ast.Identifier:
					key, okKey = k.Name, true
				case *ast.Literal:
					key, okKey = k.Value.(string)
				}
				value := property.Value
				if ap, ok := value.(*ast.AssignmentPattern); ok {
					value = ap.Left
				}
				id, okID := value.(*ast.Identifier)
				if okKey && okID && key == id.Name {
					reportError(property, property.Key, "Destructuring assignment")
				}
			}
		},
		"ImportSpecifier": func(n ast.Node) {
			node := n.(*ast.ImportSpecifier)
			if ignoreImport {
				return
			}
			if node.Imported.GetRange()[0] != node.Local.GetRange()[0] && astutils.GetModuleExportName(node.Imported) == astutils.GetModuleExportName(node.Local) {
				reportError(node, node.Imported, "Import")
			}
		},
		"ExportSpecifier": func(n ast.Node) {
			node := n.(*ast.ExportSpecifier)
			if ignoreExport {
				return
			}
			if node.Local.GetRange()[0] != node.Exported.GetRange()[0] && astutils.GetModuleExportName(node.Local) == astutils.GetModuleExportName(node.Exported) {
				reportError(node, node.Local, "Export")
			}
		},
	}
}
