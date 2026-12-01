// Package importplugin ports the 46 rules of eslint-plugin-import 2.32.0.
// Code analyzer's LWC configuration turns on default, export, named and
// namespace; the other rules run when a user configuration turns them on.
// They use the module resolution of eslint-module-utils 2.14.0 and
// eslint-import-resolver-node 0.3.10. Imported modules are parsed with the
// parser options of the file that imports them, as upstream parses them
// with the file's parser.
package importplugin

import (
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"import/consistent-type-specifier-style": importConsistentTypeSpecifierStyle,
	"import/default":                         importDefault,
	"import/dynamic-import-chunkname":        importDynamicImportChunkname,
	"import/enforce-node-protocol-usage":     importEnforceNodeProtocolUsage,
	"import/export":                          importExport,
	"import/exports-last":                    importExportsLast,
	"import/extensions":                      importExtensions,
	"import/first":                           importFirst,
	"import/group-exports":                   importGroupExports,
	"import/imports-first":                   importFirst,
	"import/max-dependencies":                importMaxDependencies,
	"import/named":                           importNamed,
	"import/namespace":                       importNamespace,
	"import/newline-after-import":            importNewlineAfterImport,
	"import/no-absolute-path":                importNoAbsolutePath,
	"import/no-amd":                          importNoAmd,
	"import/no-anonymous-default-export":     importNoAnonymousDefaultExport,
	"import/no-commonjs":                     importNoCommonjs,
	"import/no-cycle":                        importNoCycle,
	"import/no-default-export":               importNoDefaultExport,
	"import/no-deprecated":                   importNoDeprecated,
	"import/no-duplicates":                   importNoDuplicates,
	"import/no-dynamic-require":              importNoDynamicRequire,
	"import/no-empty-named-blocks":           importNoEmptyNamedBlocks,
	"import/no-extraneous-dependencies":      importNoExtraneousDependencies,
	"import/no-import-module-exports":        importNoImportModuleExports,
	"import/no-internal-modules":             importNoInternalModules,
	"import/no-mutable-exports":              importNoMutableExports,
	"import/no-named-as-default":             importNoNamedAsDefault,
	"import/no-named-as-default-member":      importNoNamedAsDefaultMember,
	"import/no-named-default":                importNoNamedDefault,
	"import/no-named-export":                 importNoNamedExport,
	"import/no-namespace":                    importNoNamespace,
	"import/no-nodejs-modules":               importNoNodejsModules,
	"import/no-relative-packages":            importNoRelativePackages,
	"import/no-relative-parent-imports":      importNoRelativeParentImports,
	"import/no-restricted-paths":             importNoRestrictedPaths,
	"import/no-self-import":                  importNoSelfImport,
	"import/no-unassigned-import":            importNoUnassignedImport,
	"import/no-unresolved":                   importNoUnresolved,
	"import/no-unused-modules":               importNoUnusedModules,
	"import/no-useless-path-segments":        importNoUselessPathSegments,
	"import/no-webpack-loader-syntax":        importNoWebpackLoaderSyntax,
	"import/order":                           importOrder,
	"import/prefer-default-export":           importPreferDefaultExport,
	"import/unambiguous":                     importUnambiguous,
}

// importDefault ports rules/default.js.
func importDefault(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			var defaultSpecifier ast.Node
			for _, s := range node.Specifiers {
				if s.Type() == "ImportDefaultSpecifier" {
					defaultSpecifier = s
					break
				}
			}
			if defaultSpecifier == nil {
				return
			}
			source, _ := literalValue(node.Source)
			imports := getExportMap(source, ctx)
			if imports == nil {
				return
			}
			if len(imports.errors) > 0 {
				imports.reportErrors(ctx, node.Source)
			} else if _, result := imports.get("default", nil); result == lookupUndefined {
				ctx.Report(linter.ReportDescriptor{Node: defaultSpecifier, Message: `No default export found in imported module "` + source + `".`})
			}
		},
	}
}

func physicalFilename(ctx *linter.RuleContext) string {
	if ctx.PhysicalFilename != "" {
		return ctx.PhysicalFilename
	}
	return ctx.Filename
}

// relativePath ports path.relative.
func relativePath(from, to string) string {
	absFrom, err1 := filepath.Abs(from)
	absTo, err2 := filepath.Abs(to)
	if err1 != nil || err2 != nil {
		return to
	}
	rel, err := filepath.Rel(absFrom, absTo)
	if err != nil {
		return to
	}
	if rel == "." {
		return ""
	}
	return rel
}

// importNamed ports rules/named.js.
func importNamed(ctx *linter.RuleContext) linter.Listeners {
	commonjs := false
	if option, ok := ctx.Option(0).(map[string]any); ok {
		commonjs, _ = option["commonjs"].(bool)
	}
	reportMissing := func(node linter.Locatable, name, source string, found bool, path []*exportMap) {
		if found {
			return
		}
		if len(path) > 1 {
			dir := filepath.Dir(physicalFilename(ctx))
			var parts []string
			for _, m := range path {
				parts = append(parts, relativePath(dir, m.path))
			}
			ctx.Report(linter.ReportDescriptor{Node: node, Message: name + " not found via " + strings.Join(parts, " -> ")})
		} else {
			ctx.Report(linter.ReportDescriptor{Node: node, Message: name + " not found in '" + source + "'"})
		}
	}
	checkSpecifiers := func(node ast.Node, source ast.Node, specifiers []ast.Node, specifierType string, nameOf func(ast.Node) ast.Node) {
		if source == nil {
			return
		}
		if kind, _ := node.Prop("importKind"); kind == "type" || kind == "typeof" {
			return
		}
		if kind, _ := node.Prop("exportKind"); kind == "type" {
			return
		}
		some := false
		for _, s := range specifiers {
			if s.Type() == specifierType {
				some = true
				break
			}
		}
		if !some {
			return
		}
		sourceValue, _ := literalValue(source)
		imports := getExportMap(sourceValue, ctx)
		if imports == nil || imports.parseGoal == "ambiguous" {
			return
		}
		if len(imports.errors) > 0 {
			imports.reportErrors(ctx, source)
			return
		}
		for _, s := range specifiers {
			if s.Type() != specifierType {
				continue
			}
			if kind, _ := s.Prop("importKind"); kind == "type" || kind == "typeof" {
				continue
			}
			nameNode := nameOf(s)
			name := moduleExportName(nameNode)
			found, path := imports.hasDeep(name, nil)
			reportMissing(nameNode, name, sourceValue, found, path)
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			checkSpecifiers(node, node.Source, node.Specifiers, "ImportSpecifier", func(s ast.Node) ast.Node { return s.(*ast.ImportSpecifier).Imported })
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			checkSpecifiers(node, node.Source, node.Specifiers, "ExportSpecifier", func(s ast.Node) ast.Node { return s.(*ast.ExportSpecifier).Local })
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if !commonjs {
				return
			}
			pattern, ok := node.ID.(*ast.ObjectPattern)
			if !ok || len(pattern.Properties) == 0 {
				return
			}
			call, ok := node.Init.(*ast.CallExpression)
			if !ok {
				return
			}
			// Upstream reads the first argument's value before it checks
			// that the call is require with one argument, and throws for
			// a call without arguments; such a call imports nothing.
			if len(call.Arguments) == 0 {
				return
			}
			source := call.Arguments[0]
			sourceValue, isString := literalValue(source)
			var exports *exportMap
			if isString {
				exports = getExportMap(sourceValue, ctx)
			}
			callee, ok := call.Callee.(*ast.Identifier)
			if !ok || callee.Name != "require" || len(call.Arguments) != 1 || source.Type() != "Literal" || exports == nil || exports.parseGoal == "ambiguous" {
				return
			}
			if len(exports.errors) > 0 {
				exports.reportErrors(ctx, source)
				return
			}
			for _, p := range pattern.Properties {
				property, ok := p.(*ast.Property)
				if !ok {
					continue
				}
				key, ok := property.Key.(*ast.Identifier)
				if !ok {
					continue
				}
				found, path := exports.hasDeep(key.Name, nil)
				reportMissing(key, key.Name, sourceValue, found, path)
			}
		},
	}
}

// propertyName returns node.name of an identifier or a private name, and
// "undefined" for other nodes.
func propertyName(n ast.Node) string {
	return idName(n)
}

// importNamespace ports rules/namespace.js.
func importNamespace(ctx *linter.RuleContext) linter.Listeners {
	allowComputed := false
	if option, ok := ctx.Option(0).(map[string]any); ok {
		allowComputed, _ = option["allowComputed"].(bool)
	}
	namespaces := map[string]*exportMap{}
	makeMessage := func(last string, namepath []string) string {
		deeply := ""
		if len(namepath) > 1 {
			deeply = "deeply "
		}
		return "'" + last + "' not found in " + deeply + "imported namespace '" + strings.Join(namepath, ".") + "'."
	}
	declaredScope := func(name string, node ast.Node) string {
		for _, r := range ctx.SourceCode.GetScope(node).References {
			if idName(r.Identifier) == name {
				if r.Resolved == nil {
					return ""
				}
				return r.Resolved.Scope.Type
			}
		}
		return ""
	}
	processBodyStatement := func(n ast.Node) {
		declaration, ok := n.(*ast.ImportDeclaration)
		if !ok || len(declaration.Specifiers) == 0 {
			return
		}
		source, _ := literalValue(declaration.Source)
		imports := getExportMap(source, ctx)
		if imports == nil {
			return
		}
		if len(imports.errors) > 0 {
			imports.reportErrors(ctx, declaration.Source)
			return
		}
		for _, specifier := range declaration.Specifiers {
			switch s := specifier.(type) {
			case *ast.ImportNamespaceSpecifier:
				if imports.size(nil) == 0 {
					ctx.Report(linter.ReportDescriptor{Node: s, Message: "No exported names found in module '" + source + "'."})
				}
				namespaces[idName(s.Local)] = imports
			case *ast.ImportDefaultSpecifier, *ast.ImportSpecifier:
				name := "default"
				if is, ok := s.(*ast.ImportSpecifier); ok {
					name = moduleExportName(is.Imported)
				}
				meta, result := imports.get(name, nil)
				if result != lookupFound || meta.namespace == nil {
					break
				}
				ns := meta.namespace()
				if ns == nil {
					break
				}
				namespaces[idName(nodeLocal(s))] = ns
			}
		}
	}
	var testKey func(pattern ast.Node, namespace *exportMap, path []string)
	testKey = func(pattern ast.Node, namespace *exportMap, path []string) {
		if namespace == nil {
			return
		}
		object, ok := pattern.(*ast.ObjectPattern)
		if !ok {
			return
		}
		for _, p := range object.Properties {
			property, ok := p.(*ast.Property)
			if !ok || property.Key == nil {
				continue
			}
			key, ok := property.Key.(*ast.Identifier)
			if !ok {
				ctx.Report(linter.ReportDescriptor{Node: property, Message: "Only destructure top-level names."})
				continue
			}
			if !namespace.has(key.Name, nil) {
				ctx.Report(linter.ReportDescriptor{Node: property, Message: makeMessage(key.Name, path)})
				continue
			}
			path = append(path, key.Name)
			// has() can find a name that get() does not resolve: a
			// re-export of a name that the other module does not export
			// (export { x } from './other'). Upstream then reads
			// .namespace of undefined and throws. The port stops at that
			// property without a report, as the rule's MemberExpression
			// listener does when get() gives no export: the namespace does
			// list the name, the missing export is a problem of the
			// re-exporting module (which import/named reports there), and
			// there is no namespace to check deeper.
			meta, result := namespace.get(key.Name, nil)
			switch result {
			case lookupFound:
				var inner *exportMap
				if meta.namespace != nil {
					inner = meta.namespace()
				}
				testKey(property.Value, inner, path)
			}
			path = path[:len(path)-1]
		}
	}
	return linter.Listeners{
		"Program": func(n ast.Node) {
			for _, statement := range n.(*ast.Program).Body {
				processBodyStatement(statement)
			}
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
			if declaredScope(object.Name, dereference) != "module" {
				return
			}
			if assignment, ok := dereference.GetParent().(*ast.AssignmentExpression); ok && assignment.Left == ast.Node(dereference) {
				ctx.Report(linter.ReportDescriptor{Node: assignment, Message: "Assignment to member of namespace '" + object.Name + "'."})
			}
			namepath := []string{object.Name}
			var current ast.Node = dereference
			for namespace != nil {
				member, ok := current.(*ast.MemberExpression)
				if !ok {
					return
				}
				if member.Computed {
					if !allowComputed {
						objectName, _ := identifierName(member.Object)
						ctx.Report(linter.ReportDescriptor{Node: member.Property, Message: "Unable to validate computed reference to imported namespace '" + objectName + "'."})
					}
					return
				}
				name := propertyName(member.Property)
				if !namespace.has(name, nil) {
					ctx.Report(linter.ReportDescriptor{Node: member.Property, Message: makeMessage(name, namepath)})
					return
				}
				meta, result := namespace.get(name, nil)
				if result != lookupFound {
					return
				}
				namepath = append(namepath, name)
				namespace = nil
				if meta.namespace != nil {
					namespace = meta.namespace()
				}
				current = member.GetParent()
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			init, ok := node.Init.(*ast.Identifier)
			if !ok {
				return
			}
			namespace, ok := namespaces[init.Name]
			if !ok {
				return
			}
			if declaredScope(init.Name, init) != "module" {
				return
			}
			testKey(node.ID, namespace, []string{init.Name})
		},
		"JSXMemberExpression": func(n ast.Node) {
			node := n.(*ast.JSXMemberExpression)
			objectName, ok := jsxName(node.Object)
			if !ok {
				return
			}
			namespace, ok := namespaces[objectName]
			if !ok {
				return
			}
			propertyName, _ := jsxName(node.Property)
			if !namespace.has(propertyName, nil) {
				ctx.Report(linter.ReportDescriptor{Node: node.Property, Message: makeMessage(propertyName, []string{objectName})})
			}
		},
	}
}

func identifierName(n ast.Node) (string, bool) {
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name, true
	}
	return "undefined", false
}

func jsxName(n ast.Node) (string, bool) {
	if id, ok := n.(*ast.JSXIdentifier); ok {
		return id.Name, true
	}
	return "undefined", false
}

func nodeLocal(n ast.Node) ast.Node {
	v, _ := n.Prop("local")
	local, _ := v.(ast.Node)
	return local
}

// exportNames is the namespace of the export rule: the nodes that export
// each name, in order.
type exportNames struct {
	names []string
	nodes map[string][]ast.Node
}

func (e *exportNames) add(name string, node ast.Node) {
	if e.nodes == nil {
		e.nodes = map[string][]ast.Node{}
	}
	nodes, ok := e.nodes[name]
	if !ok {
		e.names = append(e.names, name)
	}
	for _, existing := range nodes {
		if existing == node {
			return
		}
	}
	e.nodes[name] = append(nodes, node)
}

// importExport ports rules/export.js for JavaScript files, which have no
// TypeScript namespaces or overloads.
func importExport(ctx *linter.RuleContext) linter.Listeners {
	named := &exportNames{}
	return linter.Listeners{
		"ExportDefaultDeclaration": func(n ast.Node) {
			named.add("default", n)
		},
		"ExportSpecifier": func(n ast.Node) {
			node := n.(*ast.ExportSpecifier)
			named.add(moduleExportName(node.Exported), node.Exported)
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			if node.Declaration == nil {
				return
			}
			if v, _ := node.Declaration.Prop("id"); v != nil {
				if id, ok := v.(ast.Node); ok && id != nil {
					named.add(idName(id), id)
				}
			}
			if d, ok := node.Declaration.(*ast.VariableDeclaration); ok {
				for _, decl := range d.Declarations {
					recursivePatternCapture(decl.(*ast.VariableDeclarator).ID, func(v ast.Node) {
						named.add(idName(v), v)
					})
				}
			}
		},
		"ExportAllDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportAllDeclaration)
			if node.Source == nil {
				return
			}
			if node.Exported != nil {
				if _, ok := node.Exported.(*ast.Identifier); ok {
					return
				}
			}
			source, _ := literalValue(node.Source)
			remote := getExportMap(source, ctx)
			if remote == nil {
				return
			}
			if len(remote.errors) > 0 {
				remote.reportErrors(ctx, node.Source)
				return
			}
			any := false
			// The linted module counts as visited: through a cycle of
			// export * the remote module would list the linted module's own
			// exports, which are the same bindings and not a conflict.
			visited := visiting{}
			if self, err := filepath.Abs(physicalFilename(ctx)); err == nil {
				visited[self] = true
			}
			for _, name := range remote.names(visited) {
				if name != "default" {
					any = true
					named.add(name, node)
				}
			}
			if !any {
				ctx.Report(linter.ReportDescriptor{Node: node.Source, Message: "No named exports found in module '" + source + "'."})
			}
		},
		"Program:exit": func(ast.Node) {
			for _, name := range named.names {
				nodes := named.nodes[name]
				if len(nodes) <= 1 {
					continue
				}
				for _, node := range nodes {
					if name == "default" {
						ctx.Report(linter.ReportDescriptor{Node: node, Message: "Multiple default exports."})
					} else {
						ctx.Report(linter.ReportDescriptor{Node: node, Message: "Multiple exports of name '" + strings.Replace(name, "type:", "", 1) + "'."})
					}
				}
			}
		},
	}
}
