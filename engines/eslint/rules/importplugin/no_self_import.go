package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoSelfImport ports rules/no-self-import.js: a module path, of an
// import, export, import() or require call, that resolves to the linted
// file.
func importNoSelfImport(ctx *linter.RuleContext) linter.Listeners {
	return moduleVisitor(func(source ast.Node, value string, importer ast.Node) {
		filePath := physicalFilename(ctx)
		if filePath == "<text>" {
			return
		}
		path, _ := resolveForContext(value, ctx)
		if path != "" && filePath == path {
			ctx.Report(linter.ReportDescriptor{Node: importer, Message: "Module imports itself."})
		}
	}, map[string]any{"commonjs": true})
}
