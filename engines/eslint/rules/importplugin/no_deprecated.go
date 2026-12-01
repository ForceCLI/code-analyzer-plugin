package importplugin

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func deprecatedMessage(deprecation exportDocTag) string {
	if deprecation.hasDescription && deprecation.description != "" {
		return "Deprecated: " + deprecation.description
	}
	return "Deprecated."
}

// deprecatedTag ports getDeprecation: the @deprecated tag of the doc of an
// export.
func deprecatedTag(meta *exportMeta) (exportDocTag, bool) {
	if meta == nil || meta.doc == nil {
		return exportDocTag{}, false
	}
	return meta.doc.tag("deprecated")
}

// importNoDeprecated ports rules/no-deprecated.js: imports of modules and
// names whose doc comments have a @deprecated tag, and the uses of such
// names and of deprecated members of imported namespaces.
func importNoDeprecated(ctx *linter.RuleContext) linter.Listeners {
	deprecated := map[string]exportDocTag{}
	namespaces := map[string]*exportMap{}
	checkSpecifiers := func(n ast.Node) {
		node, ok := n.(*ast.ImportDeclaration)
		if !ok || node.Source == nil {
			return
		}
		sourceValue, _ := literalValue(node.Source)
		imports := getExportMap(sourceValue, ctx)
		if imports == nil {
			return
		}
		if moduleDeprecation, ok := imports.doc.tag("deprecated"); ok {
			ctx.Report(linter.ReportDescriptor{Node: node, Message: deprecatedMessage(moduleDeprecation)})
		}
		if len(imports.errors) > 0 {
			imports.reportErrors(ctx, node.Source)
			return
		}
		for _, specifier := range node.Specifiers {
			var imported, local string
			switch s := specifier.(type) {
			case *ast.ImportNamespaceSpecifier:
				if imports.size(nil) == 0 {
					continue
				}
				namespaces[idName(s.Local)] = imports
				continue
			case *ast.ImportDefaultSpecifier:
				imported, local = "default", idName(s.Local)
			case *ast.ImportSpecifier:
				// Upstream reads imported.name, which is undefined for a
				// string literal name and matches no export.
				id, ok := s.Imported.(*ast.Identifier)
				if !ok {
					continue
				}
				imported, local = id.Name, idName(s.Local)
			default:
				continue
			}
			exported, result := imports.get(imported, nil)
			if result != lookupFound {
				continue
			}
			if exported.namespace != nil {
				if ns := exported.namespace(); ns != nil {
					namespaces[local] = ns
				}
			}
			deprecation, ok := deprecatedTag(exported)
			if !ok {
				continue
			}
			ctx.Report(linter.ReportDescriptor{Node: specifier, Message: deprecatedMessage(deprecation)})
			deprecated[local] = deprecation
		}
	}
	return linter.Listeners{
		"Program": func(n ast.Node) {
			for _, statement := range n.(*ast.Program).Body {
				checkSpecifiers(statement)
			}
		},
		"Identifier": func(n ast.Node) {
			node := n.(*ast.Identifier)
			parent := node.GetParent()
			if member, ok := parent.(*ast.MemberExpression); ok && member.Property == ast.Node(node) {
				return
			}
			if strings.HasPrefix(parent.Type(), "Import") {
				return
			}
			deprecation, ok := deprecated[node.Name]
			if !ok {
				return
			}
			if nodeDeclaredScope(ctx, node.Name, node) != "module" {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, Message: deprecatedMessage(deprecation)})
		},
		"MemberExpression": func(n ast.Node) {
			dereference := n.(*ast.MemberExpression)
			object, ok := dereference.Object.(*ast.Identifier)
			if !ok {
				return
			}
			namespace, ok := namespaces[object.Name]
			if !ok {
				return
			}
			if nodeDeclaredScope(ctx, object.Name, dereference) != "module" {
				return
			}
			var current ast.Node = dereference
			for namespace != nil {
				member, ok := current.(*ast.MemberExpression)
				if !ok || member.Computed {
					return
				}
				metadata, result := namespace.get(idName(member.Property), nil)
				if result != lookupFound {
					break
				}
				if deprecation, ok := deprecatedTag(metadata); ok {
					ctx.Report(linter.ReportDescriptor{Node: member.Property, Message: deprecatedMessage(deprecation)})
				}
				namespace = nil
				if metadata.namespace != nil {
					namespace = metadata.namespace()
				}
				current = member.GetParent()
			}
		},
	}
}
