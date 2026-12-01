package importplugin

import (
	"math"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// cycleStep is an entry of the breadth-first search of no-cycle: the
// module to read and the import declarations on the way to it.
type cycleStep struct {
	get   func() *exportMap
	route []*exportImportDeclaration
}

func cycleRouteString(route []*exportImportDeclaration) string {
	parts := make([]string, len(route))
	for i, s := range route {
		parts[i] = s.value + ":" + strconv.Itoa(s.line)
	}
	return strings.Join(parts, "=>")
}

// importNoCycle ports rules/no-cycle.js: an import of a module from which
// a chain of imports leads back to the linted file.
//
// Upstream leaves out an import declaration whose specifiers are all type
// imports, and [].every gives true for a declaration without specifiers,
// so that it also leaves out side effect imports (import './a'), which
// ExportMap counts as value imports. The port checks side effect imports.
//
// When the linted file does not resolve (it is not on disk), upstream's
// component map is null and it throws when it reads it; the port then
// compares no components, as with disableScc.
func importNoCycle(ctx *linter.RuleContext) linter.Listeners {
	myPath := physicalFilename(ctx)
	if myPath == "<text>" {
		return linter.Listeners{}
	}
	options := ctx.ObjectOption(0)
	maxDepth := math.Inf(1)
	if v, ok := options["maxDepth"].(float64); ok {
		maxDepth = v
	}
	ignoreExternal := jsTruthy(options["ignoreExternal"])
	allowDynamic := jsTruthy(options["allowUnsafeDynamicCyclicDependency"])
	disableScc := jsTruthy(options["disableScc"])
	ignoreModule := func(name string) bool {
		if !ignoreExternal {
			return false
		}
		path, _ := resolveForContext(name, ctx)
		return isExternalModule(name, path, ctx)
	}
	var scc sccComponents
	if !disableScc {
		scc = sccFor(ctx, myPath)
		if scc == nil {
			disableScc = true
		}
	}
	traversed := map[string]bool{}

	checkSourceValue := func(source ast.Node, value string, importer ast.Node) {
		if ignoreModule(value) {
			return
		}
		if allowDynamic {
			if importer.Type() == "ImportExpression" {
				return
			}
			if call, ok := importer.(*ast.CallExpression); ok {
				if callee, ok := call.Callee.(*ast.Identifier); !ok || callee.Name != "require" {
					return
				}
			}
		}
		if declaration, ok := importer.(*ast.ImportDeclaration); ok {
			if kind, _ := declaration.Prop("importKind"); kind == "type" {
				return
			}
			allTypes := len(declaration.Specifiers) > 0
			for _, s := range declaration.Specifiers {
				if kind, _ := s.Prop("importKind"); kind != "type" {
					allTypes = false
					break
				}
			}
			if allTypes {
				return
			}
		}
		imported := getExportMap(value, ctx)
		if imported == nil || imported.path == myPath {
			return
		}
		if !disableScc && !scc.sccSame(myPath, imported.path) {
			return
		}
		untraversed := []cycleStep{{get: func() *exportMap { return imported }}}
		detectCycle := func(step cycleStep) bool {
			m := step.get()
			if m == nil || traversed[m.path] {
				return false
			}
			traversed[m.path] = true
			for _, path := range m.imports.keys {
				entry := m.imports.values[path]
				if !disableScc && !scc.sccSame(myPath, path) {
					continue
				}
				if traversed[path] {
					continue
				}
				var toTraverse []*exportImportDeclaration
				for _, d := range entry.declarations {
					if !ignoreModule(d.value) && !d.isOnlyImportingTypes {
						toTraverse = append(toTraverse, d)
					}
				}
				if allowDynamic {
					for _, d := range toTraverse {
						if d.dynamic {
							return false
						}
					}
				}
				if path == myPath && len(toTraverse) > 0 {
					return true
				}
				if float64(len(step.route)+1) < maxDepth {
					for _, d := range toTraverse {
						route := append(append([]*exportImportDeclaration{}, step.route...), d)
						untraversed = append(untraversed, cycleStep{get: entry.getter, route: route})
					}
				}
			}
			return false
		}
		for len(untraversed) > 0 {
			next := untraversed[0]
			untraversed = untraversed[1:]
			if detectCycle(next) {
				message := "Dependency cycle detected."
				if len(next.route) > 0 {
					message = "Dependency cycle via " + cycleRouteString(next.route)
				}
				ctx.Report(linter.ReportDescriptor{Node: importer, Message: message})
				return
			}
		}
	}
	listeners := moduleVisitor(checkSourceValue, options)
	listeners["Program:exit"] = func(ast.Node) {
		clear(traversed)
	}
	return listeners
}
