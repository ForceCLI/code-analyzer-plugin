package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

type namedAsDefaultMemberLookup struct {
	node     ast.Node
	propName string
}

// importNoNamedAsDefaultMember ports rules/no-named-as-default-member.js:
// a property of a default import, read with a member expression or a
// destructuring declaration, that is a named export of the module.
//
// Upstream reads the name of the property node also when the property is
// computed, so that obj[name] and const { [name]: x } = obj count as the
// property "name". The port leaves out computed properties, whose name is
// not known.
func importNoNamedAsDefaultMember(ctx *linter.RuleContext) linter.Listeners {
	type fileImport struct {
		exportMap  *exportMap
		sourcePath string
	}
	fileImports := map[string]fileImport{}
	var objectNames []string
	lookups := map[string][]namedAsDefaultMemberLookup{}
	store := func(objectName, propName string, node ast.Node) {
		if _, ok := lookups[objectName]; !ok {
			objectNames = append(objectNames, objectName)
		}
		lookups[objectName] = append(lookups[objectName], namedAsDefaultMemberLookup{node: node, propName: propName})
	}
	return linter.Listeners{
		"ImportDefaultSpecifier": func(n ast.Node) {
			node := n.(*ast.ImportDefaultSpecifier)
			declaration := nodeImportDeclaration(node)
			source := nodeSource(declaration)
			sourceValue, _ := literalValue(source)
			m := getExportMap(sourceValue, ctx)
			if m == nil {
				return
			}
			if len(m.errors) > 0 {
				m.reportErrors(ctx, source)
				return
			}
			fileImports[idName(node.Local)] = fileImport{exportMap: m, sourcePath: sourceValue}
		},
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			object, ok := node.Object.(*ast.Identifier)
			if !ok || node.Computed {
				return
			}
			store(object.Name, idName(node.Property), node)
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			pattern, ok := node.ID.(*ast.ObjectPattern)
			if !ok {
				return
			}
			init, ok := node.Init.(*ast.Identifier)
			if !ok {
				return
			}
			for _, p := range pattern.Properties {
				property, ok := p.(*ast.Property)
				if !ok || property.Computed {
					continue
				}
				// Upstream stores the name of the key, which is undefined
				// for a string or number key and matches no export.
				key, ok := property.Key.(*ast.Identifier)
				if !ok {
					continue
				}
				store(init.Name, key.Name, key)
			}
		},
		"Program:exit": func(ast.Node) {
			for _, objectName := range objectNames {
				imported, ok := fileImports[objectName]
				if !ok {
					continue
				}
				for _, lookup := range lookups[objectName] {
					if lookup.propName == "default" || !imported.exportMap.namespace.has(lookup.propName) {
						continue
					}
					ctx.Report(linter.ReportDescriptor{
						Node:    lookup.node,
						Message: "Caution: `" + objectName + "` also has a named export `" + lookup.propName + "`. Check if you meant to write `import {" + lookup.propName + "} from '" + imported.sourcePath + "'` instead.",
					})
				}
			}
		},
	}
}
