package importplugin

import (
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func shapeIsExportStatement(n ast.Node) bool {
	switch n.Type() {
	case "ExportDefaultDeclaration", "ExportNamedDeclaration", "ExportAllDeclaration":
		return true
	}
	return false
}

// importExportsLast ports rules/exports-last.js.
func importExportsLast(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Program": func(n ast.Node) {
			body := n.(*ast.Program).Body
			last := -1
			for i := len(body) - 1; i >= 0; i-- {
				if !shapeIsExportStatement(body[i]) {
					last = i
					break
				}
			}
			for _, node := range body[:max(last, 0)] {
				if shapeIsExportStatement(node) {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: "Export statements should appear at the end of the file"})
				}
			}
		},
	}
}

// importUnambiguous ports rules/unambiguous.js.
func importUnambiguous(ctx *linter.RuleContext) linter.Listeners {
	if sourceType(ctx) != "module" {
		return linter.Listeners{}
	}
	return linter.Listeners{
		"Program": func(n ast.Node) {
			for _, statement := range n.(*ast.Program).Body {
				if unambiguousNodeType.MatchString(statement.Type()) {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "This module could be parsed as a valid script."})
		},
	}
}

// importPreferDefaultExport ports rules/prefer-default-export.js.
func importPreferDefaultExport(ctx *linter.RuleContext) linter.Listeners {
	target := "single"
	if t, ok := ctx.ObjectOption(0)["target"].(string); ok {
		target = t
	}
	specifierExportCount := 0
	hasDefaultExport, hasStarExport, hasTypeExport := false, false, false
	var namedExportNode ast.Node
	var captureDeclaration func(n ast.Node)
	captureDeclaration = func(n ast.Node) {
		switch p := n.(type) {
		case *ast.ObjectPattern:
			for _, property := range p.Properties {
				if prop, ok := property.(*ast.Property); ok {
					captureDeclaration(prop.Value)
				} else {
					// A rest element has no value: upstream counts the
					// undefined value as one export.
					captureDeclaration(nil)
				}
			}
		case *ast.ArrayPattern:
			for _, element := range p.Elements {
				captureDeclaration(element)
			}
		default:
			specifierExportCount++
		}
	}
	return linter.Listeners{
		"ExportDefaultSpecifier": func(ast.Node) { hasDefaultExport = true },
		"ExportSpecifier": func(n ast.Node) {
			if moduleExportName(n.(*ast.ExportSpecifier).Exported) == "default" {
				hasDefaultExport = true
				return
			}
			specifierExportCount++
			namedExportNode = n
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			declaration := n.(*ast.ExportNamedDeclaration).Declaration
			if declaration == nil {
				return
			}
			switch declaration.Type() {
			case "TSTypeAliasDeclaration", "TypeAlias", "TSInterfaceDeclaration", "InterfaceDeclaration":
				specifierExportCount++
				hasTypeExport = true
				return
			}
			if variables, ok := declaration.(*ast.VariableDeclaration); ok {
				for _, d := range variables.Declarations {
					captureDeclaration(d.(*ast.VariableDeclarator).ID)
				}
			} else {
				specifierExportCount++
			}
			namedExportNode = n
		},
		"ExportDefaultDeclaration": func(ast.Node) { hasDefaultExport = true },
		"ExportAllDeclaration":     func(ast.Node) { hasStarExport = true },
		"Program:exit": func(ast.Node) {
			if hasDefaultExport || hasStarExport || hasTypeExport || namedExportNode == nil {
				return
			}
			if target == "single" && specifierExportCount == 1 {
				ctx.Report(linter.ReportDescriptor{Node: namedExportNode, Message: "Prefer default export on a file with single export."})
			} else if target == "any" && specifierExportCount > 0 {
				ctx.Report(linter.ReportDescriptor{Node: namedExportNode, Message: "Prefer default export to be present on every file that has export."})
			}
		},
	}
}

// moduleExportsEntryPoint ports getEntryPoint of
// rules/no-import-module-exports.js: require.resolve of the folder of
// the package.json closest to the file, which Node.js resolves to the
// package's "main" file or its index file and then to its real path. It
// returns "" (null) when there is no package.json or nothing resolves.
func moduleExportsEntryPoint(file string) string {
	pkgPath := pkgUp(file)
	if pkgPath == "" {
		return ""
	}
	r := &resolver{config: nodeResolverConfig{extensions: []string{".js", ".json", ".node"}}}
	resolved, err := r.resolve(filepath.Dir(pkgPath), "/")
	if err != nil || resolved == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(resolved); err == nil {
		resolved = real
	}
	return resolved
}

var moduleExportsKeyword = regexp.MustCompile(`^(module|exports)$`)

// importNoImportModuleExports ports rules/no-import-module-exports.js.
func importNoImportModuleExports(ctx *linter.RuleContext) linter.Listeners {
	var importDeclarations []ast.Node
	entryPoint := moduleExportsEntryPoint(physicalFilename(ctx))
	options := ctx.ObjectOption(0)
	exceptions, hasExceptions := options["exceptions"].([]any)
	alreadyReported := false
	findScope := func(name string) *scope.Scope {
		scopes := ctx.SourceCode.ScopeManager().Scopes
		for i := len(scopes) - 1; i >= 0; i-- {
			for _, v := range scopes[i].Variables {
				for _, id := range v.Identifiers {
					if idName(id) == name {
						return scopes[i]
					}
				}
			}
		}
		return nil
	}
	report := func(node *ast.MemberExpression) {
		fileName := physicalFilename(ctx)
		isEntryPoint := entryPoint != "" && entryPoint == fileName
		objectName, isIdentifier := identifierName(node.Object)
		hasKeywords := isIdentifier && moduleExportsKeyword.MatchString(objectName)
		var objectScope *scope.Scope
		if hasKeywords {
			objectScope = findScope(objectName)
		}
		isImportBinding := false
		if objectScope != nil {
			for _, v := range objectScope.Variables {
				if v.Name != objectName {
					continue
				}
				for _, def := range v.Defs {
					if idName(def.Name) == objectName {
						isImportBinding = def.Type == "ImportBinding"
						break
					}
				}
				break
			}
		}
		hasCJSExportReference := hasKeywords && (objectScope == nil || objectScope.Type == "module")
		isException := false
		if hasExceptions {
			for _, glob := range exceptions {
				if importMinimatch(fileName, jsString(glob), nil) {
					isException = true
					break
				}
			}
		}
		if isIdentifier && hasCJSExportReference && !isEntryPoint && !isException && !isImportBinding {
			for _, declaration := range importDeclarations {
				ctx.Report(linter.ReportDescriptor{Node: declaration, Message: "Cannot use import declarations in modules that export using CommonJS (module.exports = 'foo' or exports.bar = 'hi')"})
			}
			alreadyReported = true
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			importDeclarations = append(importDeclarations, n)
		},
		"MemberExpression": func(n ast.Node) {
			if !alreadyReported {
				report(n.(*ast.MemberExpression))
			}
		},
	}
}

// groupExportsAccessorChain ports accessorChain: the names of a member
// expression's chain, "undefined" for a property without a name.
func groupExportsAccessorChain(n *ast.MemberExpression) []string {
	var chain []string
	var node ast.Node = n
	for {
		member := node.(*ast.MemberExpression)
		chain = append([]string{idName(member.Property)}, chain...)
		if id, ok := member.Object.(*ast.Identifier); ok {
			chain = append([]string{id.Name}, chain...)
			break
		}
		node = member.Object
		if _, ok := node.(*ast.MemberExpression); !ok {
			break
		}
	}
	return chain
}

// groupExportsSources holds the export declarations of each source in
// the order Object.values gives them.
type groupExportsSources struct {
	keys  []string
	nodes map[string][]ast.Node
}

func (s *groupExportsSources) add(source string, n ast.Node) {
	if s.nodes == nil {
		s.nodes = map[string][]ast.Node{}
	}
	if _, ok := s.nodes[source]; !ok {
		s.keys = append(s.keys, source)
	}
	s.nodes[source] = append(s.nodes[source], n)
}

// orderedKeys orders the keys as Object.keys does: array indexes first,
// in ascending order, then the other keys in insertion order.
func (s *groupExportsSources) orderedKeys() []string {
	var indexes []uint64
	var others []string
	for _, k := range s.keys {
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
	var out []string
	for _, i := range indexes {
		out = append(out, strconv.FormatUint(i, 10))
	}
	return append(out, others...)
}

// importGroupExports ports rules/group-exports.js.
func importGroupExports(ctx *linter.RuleContext) linter.Listeners {
	messages := map[string]string{
		"ExportNamedDeclaration": "Multiple named export declarations; consolidate all named exports into a single export declaration",
		"AssignmentExpression":   "Multiple CommonJS exports; consolidate all exports into a single assignment to `module.exports`",
	}
	var modules, types, commonjs []ast.Node
	var moduleSources, typeSources groupExportsSources
	reportAll := func(nodes []ast.Node) {
		for _, n := range nodes {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: messages[n.Type()]})
		}
	}
	reportSources := func(s *groupExportsSources) {
		for _, key := range s.orderedKeys() {
			if nodes := s.nodes[key]; len(nodes) > 1 {
				reportAll(nodes)
			}
		}
	}
	return linter.Listeners{
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			isType := false
			if kind, _ := node.Prop("exportKind"); kind == "type" {
				isType = true
			}
			if node.Source == nil {
				if isType {
					types = append(types, n)
				} else {
					modules = append(modules, n)
				}
				return
			}
			source, _ := literalValue(node.Source)
			if isType {
				typeSources.add(source, n)
			} else {
				moduleSources.add(source, n)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			left, ok := n.(*ast.AssignmentExpression).Left.(*ast.MemberExpression)
			if !ok {
				return
			}
			chain := groupExportsAccessorChain(left)
			if len(chain) >= 2 && chain[0] == "module" && chain[1] == "exports" && len(chain) <= 3 {
				commonjs = append(commonjs, n)
				return
			}
			if len(chain) == 2 && chain[0] == "exports" {
				commonjs = append(commonjs, n)
			}
		},
		"Program:exit": func(ast.Node) {
			if len(modules) > 1 {
				reportAll(modules)
			}
			reportSources(&moduleSources)
			if len(types) > 1 {
				reportAll(types)
			}
			reportSources(&typeSources)
			if len(commonjs) > 1 {
				reportAll(commonjs)
			}
		},
	}
}
