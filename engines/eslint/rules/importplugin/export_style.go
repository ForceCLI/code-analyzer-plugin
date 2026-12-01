package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoNamedDefault ports rules/no-named-default.js.
func importNoNamedDefault(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			for _, s := range n.(*ast.ImportDeclaration).Specifiers {
				if kind, _ := s.Prop("importKind"); kind == "type" || kind == "typeof" {
					continue
				}
				specifier, ok := s.(*ast.ImportSpecifier)
				if !ok || moduleExportName(specifier.Imported) != "default" {
					continue
				}
				ctx.Report(linter.ReportDescriptor{Node: specifier.Local, Message: "Use default import syntax to import '" + idName(specifier.Local) + "'."})
			}
		},
	}
}

// importNoNamedExport ports rules/no-named-export.js.
func importNoNamedExport(ctx *linter.RuleContext) linter.Listeners {
	if sourceType(ctx) != "module" {
		return linter.Listeners{}
	}
	const message = "Named exports are not allowed."
	return linter.Listeners{
		"ExportAllDeclaration": func(n ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: message})
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			if len(node.Specifiers) == 0 {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: message})
				return
			}
			for _, s := range node.Specifiers {
				if moduleExportName(specifierExported(s)) != "default" {
					ctx.Report(linter.ReportDescriptor{Node: n, Message: message})
					return
				}
			}
		},
	}
}

// specifierExported returns the exported name node of an export
// specifier, including Babel's ExportDefaultSpecifier and
// ExportNamespaceSpecifier.
func specifierExported(s ast.Node) ast.Node {
	if es, ok := s.(*ast.ExportSpecifier); ok {
		return es.Exported
	}
	v, _ := s.Prop("exported")
	exported, _ := v.(ast.Node)
	return exported
}

// importNoDefaultExport ports rules/no-default-export.js.
func importNoDefaultExport(ctx *linter.RuleContext) linter.Listeners {
	if sourceType(ctx) != "module" {
		return linter.Listeners{}
	}
	const preferNamed = "Prefer named exports."
	// secondTokenLoc is the location of the declaration's second token,
	// which upstream reports in place of the node's location when there
	// is one.
	secondTokenLoc := func(n ast.Node) *linter.ReportLoc {
		tokens := ctx.SourceCode.GetFirstTokens(n, linter.Count(2))
		if len(tokens) < 2 {
			return nil
		}
		return linter.LocOf(tokens[1].Loc)
	}
	return linter.Listeners{
		"ExportDefaultDeclaration": func(n ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: preferNamed, Loc: secondTokenLoc(n)})
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			for _, s := range n.(*ast.ExportNamedDeclaration).Specifiers {
				if moduleExportName(specifierExported(s)) != "default" {
					continue
				}
				switch specifier := s.(type) {
				case *ast.ExportSpecifier:
					local := idName(specifier.Local)
					ctx.Report(linter.ReportDescriptor{Node: n, Message: "Do not alias `" + local + "` as `default`. Just export `" + local + "` itself instead.", Loc: secondTokenLoc(n)})
				default:
					if s.Type() == "ExportDefaultSpecifier" {
						ctx.Report(linter.ReportDescriptor{Node: n, Message: preferNamed, Loc: secondTokenLoc(n)})
					}
				}
			}
		},
	}
}

// anonymousDefaultExportDefs are the defs of rules/no-anonymous-default-export.js:
// the option that allows each kind of declaration and the message.
var anonymousDefaultExportDefs = map[string]struct {
	option  string
	message string
	// named is set for declarations that are reported only without an id.
	named bool
}{
	"ArrayExpression":         {option: "allowArray", message: "Assign array to a variable before exporting as module default"},
	"ArrowFunctionExpression": {option: "allowArrowFunction", message: "Assign arrow function to a variable before exporting as module default"},
	"CallExpression":          {option: "allowCallExpression", message: "Assign call result to a variable before exporting as module default"},
	"ClassDeclaration":        {option: "allowAnonymousClass", message: "Unexpected default export of anonymous class", named: true},
	"FunctionDeclaration":     {option: "allowAnonymousFunction", message: "Unexpected default export of anonymous function", named: true},
	"Literal":                 {option: "allowLiteral", message: "Assign literal to a variable before exporting as module default"},
	"ObjectExpression":        {option: "allowObject", message: "Assign object to a variable before exporting as module default"},
	"TemplateLiteral":         {option: "allowLiteral", message: "Assign literal to a variable before exporting as module default"},
	"NewExpression":           {option: "allowNew", message: "Assign instance to a variable before exporting as module default"},
}

// importNoAnonymousDefaultExport ports rules/no-anonymous-default-export.js.
func importNoAnonymousDefaultExport(ctx *linter.RuleContext) linter.Listeners {
	options := map[string]bool{"allowCallExpression": true}
	for key, value := range ctx.ObjectOption(0) {
		options[key] = jsTruthy(value)
	}
	return linter.Listeners{
		"ExportDefaultDeclaration": func(n ast.Node) {
			declaration := n.(*ast.ExportDefaultDeclaration).Declaration
			def, ok := anonymousDefaultExportDefs[declaration.Type()]
			if !ok || options[def.option] {
				return
			}
			if def.named {
				if v, _ := declaration.Prop("id"); v != nil {
					if id, ok := v.(ast.Node); ok && id != nil {
						return
					}
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: n, Message: def.message})
		},
	}
}

// importNoMutableExports ports rules/no-mutable-exports.js.
func importNoMutableExports(ctx *linter.RuleContext) linter.Listeners {
	checkDeclaration := func(n ast.Node) {
		declaration, ok := n.(*ast.VariableDeclaration)
		if !ok {
			return
		}
		if declaration.Kind == "var" || declaration.Kind == "let" {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "Exporting mutable '" + declaration.Kind + "' binding, use 'const' instead."})
		}
	}
	checkDeclarationsInScope := func(n ast.Node, name string) {
		for _, variable := range ctx.SourceCode.GetScope(n).Variables {
			if variable.Name != name {
				continue
			}
			for _, def := range variable.Defs {
				if def.Type == "Variable" && def.Parent != nil {
					checkDeclaration(def.Parent)
				}
			}
		}
	}
	return linter.Listeners{
		"ExportDefaultDeclaration": func(n ast.Node) {
			declaration := n.(*ast.ExportDefaultDeclaration).Declaration
			v, ok := declaration.Prop("name")
			if !ok {
				return
			}
			if name, ok := v.(string); ok && name != "" {
				checkDeclarationsInScope(n, name)
			}
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			if node.Declaration != nil {
				checkDeclaration(node.Declaration)
				return
			}
			if node.Source != nil {
				return
			}
			for _, s := range node.Specifiers {
				if es, ok := s.(*ast.ExportSpecifier); ok {
					checkDeclarationsInScope(n, idName(es.Local))
				}
			}
		},
	}
}
