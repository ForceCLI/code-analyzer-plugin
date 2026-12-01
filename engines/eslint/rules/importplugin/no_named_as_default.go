package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoNamedAsDefault ports rules/no-named-as-default.js: a default
// import (or a default export of a module, export v from) whose local
// name is a named export of the module.
func importNoNamedAsDefault(ctx *linter.RuleContext) linter.Listeners {
	checkDefault := func(nameKey string, defaultSpecifier ast.Node) {
		v, _ := defaultSpecifier.Prop(nameKey)
		nameNode, _ := v.(ast.Node)
		analyzedName := idName(nameNode)
		if analyzedName == "default" {
			return
		}
		declaration := nodeImportDeclaration(defaultSpecifier)
		source := nodeSource(declaration)
		sourceValue, _ := literalValue(source)
		importedModule := getExportMap(sourceValue, ctx)
		if importedModule == nil {
			return
		}
		if len(importedModule.errors) > 0 {
			importedModule.reportErrors(ctx, source)
			return
		}
		if !importedModule.hasDefault() || !importedModule.has(analyzedName, nil) {
			return
		}
		named, namedOK := importedModule.reexports.get(analyzedName)
		def, defOK := importedModule.reexports.get("default")
		if namedOK && defOK {
			// Upstream means to skip a default export that re-exports the
			// same binding as the named export: it compares the paths of
			// the two modules and the local property of each module,
			// which an ExportMap does not have, so that any two
			// re-exports from one module count as the same binding. The
			// port compares the local names of the two re-exports.
			// Upstream also reads .path of null and throws when a
			// re-export's module is not one with exports (a CommonJS,
			// ignored or missing module); the port then compares nothing,
			// and reports.
			namedModule := named.getImport()
			defaultModule := def.getImport()
			if namedModule != nil && defaultModule != nil && namedModule.path == defaultModule.path && named.local == def.local {
				return
			}
		}
		kind := "export"
		if nameKey == "local" {
			kind = "import"
		}
		ctx.Report(linter.ReportDescriptor{Node: defaultSpecifier, Message: "Using exported name '" + analyzedName + "' as identifier for default " + kind + "."})
	}
	return linter.Listeners{
		"ImportDefaultSpecifier": func(n ast.Node) { checkDefault("local", n) },
		"ExportDefaultSpecifier": func(n ast.Node) { checkDefault("exported", n) },
	}
}
