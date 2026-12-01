package importplugin

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoNamespace ports rules/no-namespace.js.
func importNoNamespace(ctx *linter.RuleContext) linter.Listeners {
	var ignoreGlobs []string
	if list, ok := ctx.ObjectOption(0)["ignore"].([]any); ok {
		for _, g := range list {
			ignoreGlobs = append(ignoreGlobs, jsString(g))
		}
	}
	memberPropertyName := func(member *ast.MemberExpression) string {
		if id, ok := member.Property.(*ast.Identifier); ok {
			return id.Name
		}
		if lit, ok := member.Property.(*ast.Literal); ok {
			return jsString(lit.Value)
		}
		return "undefined"
	}
	variableNamesInScope := func(n ast.Node) map[string]bool {
		manager := ctx.SourceCode.ScopeManager()
		current := n
		s := manager.Acquire(current, false)
		for s == nil {
			current = current.GetParent()
			s = manager.Acquire(current, true)
		}
		names := map[string]bool{}
		variables := append([]*scope.Variable{}, s.Variables...)
		if s.Upper != nil {
			variables = append(variables, s.Upper.Variables...)
		}
		for _, v := range variables {
			names[v.Name] = true
		}
		return names
	}
	return linter.Listeners{
		"ImportNamespaceSpecifier": func(n ast.Node) {
			declaration := n.GetParent().(*ast.ImportDeclaration)
			source, _ := literalValue(declaration.Source)
			for _, glob := range ignoreGlobs {
				if importMinimatch(source, glob, map[string]any{"matchBase": true}) {
					return
				}
			}
			var namespaceVariable *scope.Variable
			for _, v := range ctx.SourceCode.GetScope(n).Variables {
				if len(v.Defs) > 0 && v.Defs[0].Node == n {
					namespaceVariable = v
					break
				}
			}
			if namespaceVariable == nil {
				return
			}
			var identifiers []ast.Node
			for _, r := range namespaceVariable.References {
				identifiers = append(identifiers, r.Identifier)
			}
			// Upstream also treats a computed member with an identifier
			// (ns[name]) as a reference to the export with that
			// identifier's name, and its fix replaces ns[name] with the
			// import of an export called name. The port treats it as a use
			// of the namespace as an object, which has no fix.
			usesAsObject := false
			for _, identifier := range identifiers {
				member, ok := identifier.GetParent().(*ast.MemberExpression)
				if !ok || (member.Property.Type() != "Identifier" && member.Property.Type() != "Literal") || (member.Computed && member.Property.Type() == "Identifier") {
					usesAsObject = true
					break
				}
			}
			report := linter.ReportDescriptor{Node: n, Message: "Unexpected namespace import."}
			if len(identifiers) > 0 && !usesAsObject {
				report.Fix = func(fixer *linter.RuleFixer) []linter.Fix {
					// The conflicts of each imported name, in the order
					// Object.keys gives the names.
					var importNames []string
					conflicts := map[string]map[string]bool{}
					for _, identifier := range identifiers {
						member, ok := identifier.GetParent().(*ast.MemberExpression)
						if !ok {
							continue
						}
						name := memberPropertyName(member)
						local := variableNamesInScope(member)
						if existing, ok := conflicts[name]; ok {
							for c := range local {
								existing[c] = true
							}
						} else {
							conflicts[name] = local
							importNames = append(importNames, name)
						}
					}
					importNames = objectKeysOrder(importNames)
					localNames := map[string]string{}
					for _, name := range importNames {
						switch {
						case !conflicts[name][name]:
							localNames[name] = name
						case !conflicts[name][namespaceVariable.Name+"_"+name]:
							localNames[name] = namespaceVariable.Name + "_" + name
						default:
							for i := 1; ; i++ {
								candidate := namespaceVariable.Name + "_" + name + "_" + strconv.Itoa(i)
								if !conflicts[name][candidate] {
									localNames[name] = candidate
									break
								}
							}
						}
					}
					var specifiers []string
					for _, name := range importNames {
						if localNames[name] == name {
							specifiers = append(specifiers, name)
						} else {
							specifiers = append(specifiers, name+" as "+localNames[name])
						}
					}
					fixes := []linter.Fix{fixer.ReplaceText(n, "{ "+strings.Join(specifiers, ", ")+" }")}
					for _, identifier := range identifiers {
						if member, ok := identifier.GetParent().(*ast.MemberExpression); ok {
							fixes = append(fixes, fixer.ReplaceText(member, localNames[memberPropertyName(member)]))
						}
					}
					return fixes
				}
			}
			ctx.Report(report)
		},
	}
}

// objectKeysOrder orders property names as Object.keys does: integer
// keys (canonical array indexes) first in ascending order, then the other
// keys in insertion order.
func objectKeysOrder(keys []string) []string {
	var indexes []uint64
	var others []string
	for _, k := range keys {
		if i, err := strconv.ParseUint(k, 10, 32); err == nil && strconv.FormatUint(i, 10) == k && i < 1<<32-1 {
			indexes = append(indexes, i)
			continue
		}
		others = append(others, k)
	}
	for i := 1; i < len(indexes); i++ {
		for j := i; j > 0 && indexes[j] < indexes[j-1]; j-- {
			indexes[j], indexes[j-1] = indexes[j-1], indexes[j]
		}
	}
	out := make([]string, 0, len(keys))
	for _, i := range indexes {
		out = append(out, strconv.FormatUint(i, 10))
	}
	return append(out, others...)
}

// importNoUnassignedImport ports rules/no-unassigned-import.js.
func importNoUnassignedImport(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	filename := physicalFilename(ctx)
	globs, hasGlobs := options["allow"].([]any)
	isAllow := func(source string) bool {
		if !hasGlobs {
			return false
		}
		filePath := source
		if !strings.HasPrefix(source, ".") && !strings.HasPrefix(source, "/") {
			filePath = source
		} else {
			dir, _ := filepath.Abs(filepath.Dir(filename))
			filePath = jsResolve(dir, source)
		}
		cwd, _ := os.Getwd()
		for _, g := range globs {
			glob := jsString(g)
			if importMinimatch(filePath, glob, nil) || importMinimatch(filePath, filepath.Join(cwd, glob), nil) {
				return true
			}
		}
		return false
	}
	report := func(n ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: n, Message: "Imported module should be assigned"})
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			source, _ := literalValue(node.Source)
			if len(node.Specifiers) == 0 && !isAllow(source) {
				report(n)
			}
		},
		"ExpressionStatement": func(n ast.Node) {
			call, ok := n.(*ast.ExpressionStatement).Expression.(*ast.CallExpression)
			if !ok || !isStaticRequire(call) {
				return
			}
			source, _ := literalValue(call.Arguments[0])
			if !isAllow(source) {
				report(call)
			}
		},
	}
}
