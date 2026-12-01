package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-restricted-imports", noRestrictedImports) }

// noRestrictedImports ports the deprecated no-restricted-imports, which
// runs ESLint's rule on all imports and exports except the type-only ones
// whose source a path or pattern with allowTypeImports allows; those it
// does not check at all, even against the other paths and patterns.
func noRestrictedImports(ctx *linter.RuleContext) linter.Listeners {
	rules := js.Rules["no-restricted-imports"](ctx)
	options := ctx.Options
	first, _ := ctx.Option(0).(map[string]any)
	_, hasPaths := first["paths"]
	_, hasPatterns := first["patterns"]
	isArrayOfStringOrObject := !hasPaths && !hasPatterns
	if len(rules) == 0 || len(options) == 0 {
		return linter.Listeners{}
	}
	if !isArrayOfStringOrObject {
		paths, _ := first["paths"].([]any)
		patterns, _ := first["patterns"].([]any)
		if len(paths) == 0 && len(patterns) == 0 {
			return linter.Listeners{}
		}
	}
	var restrictedPaths []any
	if isArrayOfStringOrObject {
		restrictedPaths = options
	} else if hasPaths {
		restrictedPaths, _ = first["paths"].([]any)
	}
	allowedTypeImportPathNameSet := map[string]bool{}
	for _, p := range restrictedPaths {
		if entry, ok := p.(map[string]any); ok && truthy(entry["allowTypeImports"]) {
			allowedTypeImportPathNameSet[jsvalue.ToString(entry["name"])] = true
		}
	}
	var restrictedPatterns []any
	if hasPatterns {
		restrictedPatterns, _ = first["patterns"].([]any)
	}
	var allowedImportTypeMatchers []func(string) bool
	var allowedImportTypeRegexMatchers []*jsregex.RegExp
	for _, p := range restrictedPatterns {
		pattern, ok := p.(map[string]any)
		if !ok || !truthy(pattern["allowTypeImports"]) {
			continue
		}
		caseSensitive := truthy(pattern["caseSensitive"])
		if truthy(pattern["group"]) {
			allowedImportTypeMatchers = append(allowedImportTypeMatchers, groupMatcher(ctx, pattern["group"], caseSensitive))
		}
		if truthy(pattern["regex"]) {
			flags := "iu"
			if caseSensitive {
				flags = "u"
			}
			allowedImportTypeRegexMatchers = append(allowedImportTypeRegexMatchers, optionJSRegExp(jsvalue.ToString(pattern["regex"]), flags))
		}
	}
	isAllowedTypeImport := func(source ast.Node) bool {
		value, _ := source.(*ast.Literal).Value.(string)
		importSource := jsvalue.Trim(value)
		if allowedTypeImportPathNameSet[importSource] {
			return true
		}
		for _, matches := range allowedImportTypeMatchers {
			if matches(importSource) {
				return true
			}
		}
		for _, re := range allowedImportTypeRegexMatchers {
			if testJSRegExp(re, importSource) {
				return true
			}
		}
		return false
	}
	baseListener := func(name string) func(ast.Node) {
		listener, _ := rules[name].(func(ast.Node))
		if listener == nil {
			return func(ast.Node) {}
		}
		return listener
	}
	baseImportDeclaration := baseListener("ImportDeclaration")
	baseExportNamedDeclaration := baseListener("ExportNamedDeclaration")
	checkImportNode := func(node *ast.ImportDeclaration) {
		typeOnly := node.ImportKind == "type"
		if !typeOnly && len(node.Specifiers) > 0 {
			typeOnly = true
			for _, s := range node.Specifiers {
				if specifier, ok := s.(*ast.ImportSpecifier); !ok || specifier.ImportKind != "type" {
					typeOnly = false
					break
				}
			}
		}
		if typeOnly && isAllowedTypeImport(node.Source) {
			return
		}
		baseImportDeclaration(node)
	}
	return linter.Listeners{
		"ExportAllDeclaration": baseListener("ExportAllDeclaration"),
		"ExportNamedDeclaration[source]": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			typeOnly := node.ExportKind == "type"
			if !typeOnly && len(node.Specifiers) > 0 {
				typeOnly = true
				for _, s := range node.Specifiers {
					if specifier, ok := s.(*ast.ExportSpecifier); !ok || specifier.ExportKind != "type" {
						typeOnly = false
						break
					}
				}
			}
			if typeOnly && isAllowedTypeImport(node.Source) {
				return
			}
			baseExportNamedDeclaration(node)
		},
		"ImportDeclaration": func(n ast.Node) { checkImportNode(n.(*ast.ImportDeclaration)) },
		"TSImportEqualsDeclaration": func(n ast.Node) {
			node := n.(*ast.TSImportEqualsDeclaration)
			ref, ok := node.ModuleReference.(*ast.TSExternalModuleReference)
			if !ok {
				return
			}
			// Upstream checks `import x = require("y")` as the import
			// declaration `import x from "y"` at the same location.
			id := node.ID
			synthesizedImport := &ast.ImportDeclaration{
				Base:       ast.Base{Range: node.Range, Loc: node.Loc, Parent: node.Parent},
				Attributes: []ast.Node{},
				ImportKind: node.ImportKind,
				Source:     ref.Expression,
				Specifiers: []ast.Node{&ast.ImportDefaultSpecifier{
					Base:  ast.Base{Range: id.GetRange(), Loc: id.GetLoc(), Parent: id.GetParent()},
					Local: id,
				}},
			}
			checkImportNode(synthesizedImport)
		},
	}
}

// groupMatcher returns whether an import source matches a group of
// gitignore patterns, as the ignore package matches it with
// allowRelativePaths and ignoreCase. It asks ESLint's rule, which holds
// the port of the ignore package, whether it restricts the source with
// only that group as a pattern.
func groupMatcher(ctx *linter.RuleContext, group any, caseSensitive bool) func(string) bool {
	matched := false
	matcherContext := ctx.WithReport(func(linter.ReportDescriptor) { matched = true })
	matcherContext.Options = []any{map[string]any{"patterns": []any{map[string]any{"group": group, "caseSensitive": caseSensitive}}}}
	listener, _ := js.Rules["no-restricted-imports"](matcherContext)["ImportDeclaration"].(func(ast.Node))
	return func(importSource string) bool {
		if listener == nil {
			return false
		}
		matched = false
		listener(&ast.ImportDeclaration{Source: &ast.Literal{Value: importSource}, Specifiers: []ast.Node{}})
		return matched
	}
}
