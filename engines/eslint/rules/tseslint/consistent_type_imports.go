package tseslint

import (
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-type-imports", consistentTypeImports) }

type consistentTypeImportsOptions struct {
	DisallowTypeAnnotations *bool  `json:"disallowTypeAnnotations"`
	FixStyle                string `json:"fixStyle"`
	Prefer                  string `json:"prefer"`
}

// sourceImports collects the imports of one module source.
type sourceImports struct {
	reportValueImports   []*reportValueImport
	source               string
	typeOnlyNamedImport  *ast.ImportDeclaration
	valueImport          *ast.ImportDeclaration
	valueOnlyNamedImport *ast.ImportDeclaration
}

type reportValueImport struct {
	node                 *ast.ImportDeclaration
	inlineTypeSpecifiers []ast.Node
	typeSpecifiers       []ast.Node
	unusedSpecifiers     []ast.Node
	valueSpecifiers      []ast.Node
}

// decoratorMetadataOptions returns emitDecoratorMetadata and
// experimentalDecorators as typescript-eslint's parser services give them:
// from the compiler options of the file's project when the project
// service builds a program for it, otherwise from the parser options.
func decoratorMetadataOptions(ctx *linter.RuleContext) (emitDecoratorMetadata, experimentalDecorators bool) {
	if ctx.ParserOptions["projectService"] == true {
		if ctx.SourceCode != nil {
			if config, ok := ctx.SourceCode.ParserServices[typeinfo.ConfigKey].(string); ok {
				if options := typeinfo.ConfigOptions(config); options != nil {
					return options.EmitDecoratorMetadata.IsTrue(), options.ExperimentalDecorators.IsTrue()
				}
				return false, false
			}
		}
		// The rule tests give no project; RuleTester's default project is
		// the nearest tsconfig.json.
		file := ctx.PhysicalFilename
		if file == "" {
			file = ctx.Filename
		}
		if !filepath.IsAbs(file) && ctx.Cwd != "" {
			file = filepath.Join(ctx.Cwd, file)
		}
		options := projectCompilerOptions(file)
		return options["emitDecoratorMetadata"] == true, options["experimentalDecorators"] == true
	}
	return ctx.ParserOptions["emitDecoratorMetadata"] == true, ctx.ParserOptions["experimentalDecorators"] == true
}

// consistentTypeImports ports consistent-type-imports.
func consistentTypeImports(ctx *linter.RuleContext) linter.Listeners {
	var option consistentTypeImportsOptions
	if err := ctx.DecodeOption(0, &option); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	sc := ctx.SourceCode
	prefer := option.Prefer
	if prefer == "" {
		prefer = "type-imports"
	}
	disallowTypeAnnotations := option.DisallowTypeAnnotations == nil || *option.DisallowTypeAnnotations
	listeners := linter.Listeners{}
	if disallowTypeAnnotations {
		listeners["TSImportType"] = func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noImportTypeAnnotations"})
		}
	}

	// fixRemoveTypeSpecifierFromImportDeclaration removes the type keyword
	// of `import type Foo from 'foo'`.
	fixRemoveTypeSpecifierFromImportDeclaration := func(f *linter.RuleFixer, node *ast.ImportDeclaration) []linter.Fix {
		importToken := sc.GetFirstToken(node, linter.Filter(tsutil.IsImportKeyword))
		var end ast.Node = node.Source
		if len(node.Specifiers) > 0 {
			end = nodeProp(node.Specifiers[0], "local")
		}
		typeToken := sc.GetFirstTokenBetween(importToken, end, linter.Filter(tsutil.IsTypeKeyword))
		afterToken := sc.GetTokenAfter(typeToken, linter.IncludeComments())
		return linter.Fixes(f.RemoveRange(ast.Range{typeToken.Range[0], afterToken.Range[0]}))
	}
	// fixRemoveTypeSpecifierFromImportSpecifier removes the type keyword of
	// `import { type Foo } from 'foo'`.
	fixRemoveTypeSpecifierFromImportSpecifier := func(f *linter.RuleFixer, node ast.Node) []linter.Fix {
		typeToken := sc.GetFirstToken(node, linter.Filter(tsutil.IsTypeKeyword))
		afterToken := sc.GetTokenAfter(typeToken, linter.IncludeComments())
		return linter.Fixes(f.RemoveRange(ast.Range{typeToken.Range[0], afterToken.Range[0]}))
	}

	if prefer == "no-type-imports" {
		listeners[`ImportDeclaration[importKind = "type"]`] = func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "avoidImportType",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return fixRemoveTypeSpecifierFromImportDeclaration(f, node)
				},
			})
		}
		listeners[`ImportSpecifier[importKind = "type"]`] = func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "avoidImportType",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return fixRemoveTypeSpecifierFromImportSpecifier(f, node)
				},
			})
		}
		return listeners
	}

	fixStyle := option.FixStyle
	if fixStyle == "" {
		fixStyle = "separate-type-imports"
	}
	hasDecoratorMetadata := false
	// Upstream keeps the imports of each source in a plain object, which
	// throws for sources named like Object.prototype properties
	// ("toString", "__proto__"); this map treats them as other sources.
	sourceImportsMap := map[string]*sourceImports{}
	var sourceOrder []string
	emitDecoratorMetadata, experimentalDecorators := decoratorMetadataOptions(ctx)
	if experimentalDecorators && emitDecoratorMetadata {
		listeners["Decorator"] = func(ast.Node) {
			hasDecoratorMetadata = true
		}
	}

	type classified struct {
		defaultSpecifier   ast.Node
		namedSpecifiers    []ast.Node
		namespaceSpecifier ast.Node
	}
	classifySpecifier := func(node *ast.ImportDeclaration) classified {
		var c classified
		if node.Specifiers[0].Type() == "ImportDefaultSpecifier" {
			c.defaultSpecifier = node.Specifiers[0]
		}
		for _, s := range node.Specifiers {
			switch s.Type() {
			case "ImportNamespaceSpecifier":
				if c.namespaceSpecifier == nil {
					c.namespaceSpecifier = s
				}
			case "ImportSpecifier":
				c.namedSpecifiers = append(c.namedSpecifiers, s)
			}
		}
		return c
	}
	textOf := func(r ast.Range) string { return sc.Slice(r[0], r[1]) }

	getNamedSpecifierRanges := func(group, allNamedSpecifiers []ast.Node) (removeRange, textRange ast.Range) {
		first, last := group[0], group[len(group)-1]
		removeRange = ast.Range{first.GetRange()[0], last.GetRange()[1]}
		textRange = removeRange
		before := sc.GetTokenBefore(first)
		textRange[0] = before.Range[1]
		if astutils.IsCommaToken(before) {
			removeRange[0] = before.Range[0]
		} else {
			removeRange[0] = before.Range[1]
		}
		isFirst := allNamedSpecifiers[0] == first
		isLast := allNamedSpecifiers[len(allNamedSpecifiers)-1] == last
		after := sc.GetTokenAfter(last)
		textRange[1] = after.Range[0]
		if (isFirst || isLast) && astutils.IsCommaToken(after) {
			removeRange[1] = after.Range[1]
		}
		return removeRange, textRange
	}
	getFixesNamedSpecifiers := func(f *linter.RuleFixer, node *ast.ImportDeclaration, subset, all []ast.Node) ([]linter.Fix, string) {
		if len(all) == 0 {
			return nil, ""
		}
		var texts []string
		var removes []linter.Fix
		if len(subset) == len(all) {
			openingBrace := sc.GetTokenBefore(subset[0], linter.Filter(astutils.IsOpeningBraceToken))
			comma := sc.GetTokenBefore(openingBrace, linter.Filter(astutils.IsCommaToken))
			closingBrace := sc.GetFirstTokenBetween(openingBrace, node.Source, linter.Filter(astutils.IsClosingBraceToken))
			removes = append(removes, f.RemoveRange(ast.Range{comma.Range[0], closingBrace.Range[1]}))
			texts = append(texts, sc.Slice(openingBrace.Range[1], closingBrace.Range[0]))
		} else {
			var groups [][]ast.Node
			var group []ast.Node
			for _, s := range all {
				if slices.Contains(subset, s) {
					group = append(group, s)
				} else if len(group) > 0 {
					groups = append(groups, group)
					group = nil
				}
			}
			if len(group) > 0 {
				groups = append(groups, group)
			}
			for _, g := range groups {
				removeRange, textRange := getNamedSpecifierRanges(g, all)
				removes = append(removes, f.RemoveRange(removeRange))
				texts = append(texts, textOf(textRange))
			}
		}
		return removes, strings.Join(texts, ",")
	}
	fixInsertNamedSpecifiersInNamedSpecifierList := func(f *linter.RuleFixer, target *ast.ImportDeclaration, insertText string) linter.Fix {
		closingBrace := sc.GetFirstTokenBetween(sc.GetFirstToken(target), target.Source, linter.Filter(astutils.IsClosingBraceToken))
		before := sc.GetTokenBefore(closingBrace)
		if !astutils.IsCommaToken(before) && !astutils.IsOpeningBraceToken(before) {
			insertText = "," + insertText
		}
		return f.InsertTextBefore(closingBrace, insertText)
	}
	fixInsertTypeKeywordInNamedSpecifierList := func(f *linter.RuleFixer, typeSpecifiers []ast.Node) []linter.Fix {
		var fixes []linter.Fix
		for _, spec := range typeSpecifiers {
			fixes = append(fixes, f.ReplaceTextRange(spec.GetRange(), "type "+textOf(spec.GetRange())))
		}
		return fixes
	}
	fixInlineTypeImportDeclaration := func(f *linter.RuleFixer, report *reportValueImport, imports *sourceImports) []linter.Fix {
		var typeNamedSpecifiers []ast.Node
		for _, s := range classifySpecifier(report.node).namedSpecifiers {
			if slices.Contains(report.typeSpecifiers, s) {
				typeNamedSpecifiers = append(typeNamedSpecifiers, s)
			}
		}
		if imports.valueImport != nil {
			valueImportNamedSpecifiers := classifySpecifier(imports.valueImport).namedSpecifiers
			if imports.valueOnlyNamedImport != nil || len(valueImportNamedSpecifiers) > 0 {
				return fixInsertTypeKeywordInNamedSpecifierList(f, typeNamedSpecifiers)
			}
		}
		return nil
	}
	fixInsertTypeSpecifierForImportDeclaration := func(f *linter.RuleFixer, node *ast.ImportDeclaration, isDefaultImport bool) []linter.Fix {
		importToken := sc.GetFirstToken(node, linter.Filter(tsutil.IsImportKeyword))
		fixes := []linter.Fix{f.InsertTextAfter(importToken, " type")}
		if isDefaultImport {
			openingBrace := sc.GetFirstTokenBetween(importToken, node.Source, linter.Filter(astutils.IsOpeningBraceToken))
			if openingBrace != nil {
				comma := sc.GetTokenBefore(openingBrace, linter.Filter(astutils.IsCommaToken))
				closingBrace := sc.GetFirstTokenBetween(openingBrace, node.Source, linter.Filter(astutils.IsClosingBraceToken))
				fixes = append(fixes, f.RemoveRange(ast.Range{comma.Range[0], closingBrace.Range[1]}))
				specifiersText := sc.Slice(comma.Range[1], closingBrace.Range[1])
				if len(node.Specifiers) > 1 {
					fixes = append(fixes, f.InsertTextAfter(node, "\nimport type"+specifiersText+" from "+sc.GetText(node.Source)+";"))
				}
			}
		}
		for _, s := range node.Specifiers {
			if spec, ok := s.(*ast.ImportSpecifier); ok && spec.ImportKind == "type" {
				fixes = append(fixes, fixRemoveTypeSpecifierFromImportSpecifier(f, spec)...)
			}
		}
		return fixes
	}
	fixToTypeImportDeclaration := func(f *linter.RuleFixer, report *reportValueImport, imports *sourceImports) []linter.Fix {
		node := report.node
		c := classifySpecifier(node)
		isTypeSpecifier := func(s ast.Node) bool { return slices.Contains(report.typeSpecifiers, s) }
		if c.namespaceSpecifier != nil && c.defaultSpecifier == nil {
			if len(node.Attributes) == 0 {
				return fixInsertTypeSpecifierForImportDeclaration(f, node, false)
			}
			return nil
		}
		if c.defaultSpecifier != nil {
			if isTypeSpecifier(c.defaultSpecifier) && len(c.namedSpecifiers) == 0 && c.namespaceSpecifier == nil {
				return fixInsertTypeSpecifierForImportDeclaration(f, node, true)
			}
			if fixStyle == "inline-type-imports" && !isTypeSpecifier(c.defaultSpecifier) && len(c.namedSpecifiers) > 0 && c.namespaceSpecifier == nil {
				return fixInlineTypeImportDeclaration(f, report, imports)
			}
		} else if c.namespaceSpecifier == nil {
			if fixStyle == "inline-type-imports" && slices.ContainsFunc(c.namedSpecifiers, isTypeSpecifier) {
				return fixInlineTypeImportDeclaration(f, report, imports)
			}
			allTypes := true
			for _, s := range c.namedSpecifiers {
				if !isTypeSpecifier(s) {
					allTypes = false
				}
			}
			if allTypes {
				return fixInsertTypeSpecifierForImportDeclaration(f, node, false)
			}
		}
		var typeNamedSpecifiers []ast.Node
		for _, s := range c.namedSpecifiers {
			if isTypeSpecifier(s) {
				typeNamedSpecifiers = append(typeNamedSpecifiers, s)
			}
		}
		removeTypeNamedSpecifiers, typeNamedSpecifiersText := getFixesNamedSpecifiers(f, node, typeNamedSpecifiers, c.namedSpecifiers)
		var fixes, afterFixes []linter.Fix
		if len(typeNamedSpecifiers) > 0 {
			if imports.typeOnlyNamedImport != nil {
				insert := fixInsertNamedSpecifiersInNamedSpecifierList(f, imports.typeOnlyNamedImport, typeNamedSpecifiersText)
				if imports.typeOnlyNamedImport.Range[1] <= node.Range[0] {
					fixes = append(fixes, insert)
				} else {
					afterFixes = append(afterFixes, insert)
				}
			} else if fixStyle == "inline-type-imports" {
				var parts []string
				for _, spec := range typeNamedSpecifiers {
					parts = append(parts, "type "+textOf(spec.GetRange()))
				}
				fixes = append(fixes, f.InsertTextBefore(node, "import {"+strings.Join(parts, ", ")+"} from "+sc.GetText(node.Source)+";\n"))
			} else {
				fixes = append(fixes, f.InsertTextBefore(node, "import type {"+typeNamedSpecifiersText+"} from "+sc.GetText(node.Source)+";\n"))
			}
		}
		var removeTypeNamespaceSpecifier []linter.Fix
		if c.namespaceSpecifier != nil && isTypeSpecifier(c.namespaceSpecifier) {
			comma := sc.GetTokenBefore(c.namespaceSpecifier, linter.Filter(astutils.IsCommaToken))
			removeTypeNamespaceSpecifier = append(removeTypeNamespaceSpecifier, f.RemoveRange(ast.Range{comma.Range[0], c.namespaceSpecifier.GetRange()[1]}))
			fixes = append(fixes, f.InsertTextBefore(node, "import type "+sc.GetText(c.namespaceSpecifier)+" from "+sc.GetText(node.Source)+";\n"))
		}
		if c.defaultSpecifier != nil && isTypeSpecifier(c.defaultSpecifier) {
			if len(report.typeSpecifiers) == len(node.Specifiers) {
				importToken := sc.GetFirstToken(node, linter.Filter(tsutil.IsImportKeyword))
				fixes = append(fixes, f.InsertTextAfter(importToken, " type"))
			} else {
				comma := sc.GetTokenAfter(c.defaultSpecifier, linter.Filter(astutils.IsCommaToken))
				defaultText := strings.TrimSpace(sc.Slice(c.defaultSpecifier.GetRange()[0], comma.Range[0]))
				fixes = append(fixes, f.InsertTextBefore(node, "import type "+defaultText+" from "+sc.GetText(node.Source)+";\n"))
				afterToken := sc.GetTokenAfter(comma, linter.IncludeComments())
				fixes = append(fixes, f.RemoveRange(ast.Range{c.defaultSpecifier.GetRange()[0], afterToken.Range[0]}))
			}
		}
		fixes = append(fixes, removeTypeNamedSpecifiers...)
		fixes = append(fixes, removeTypeNamespaceSpecifier...)
		return append(fixes, afterFixes...)
	}

	listeners["ImportDeclaration"] = func(n ast.Node) {
		node := n.(*ast.ImportDeclaration)
		source := ""
		if lit, ok := node.Source.(*ast.Literal); ok {
			source = tsutil.LiteralString(lit)
		}
		imports, ok := sourceImportsMap[source]
		if !ok {
			imports = &sourceImports{source: source}
			sourceImportsMap[source] = imports
			sourceOrder = append(sourceOrder, source)
		}
		allNamed := true
		for _, s := range node.Specifiers {
			if s.Type() != "ImportSpecifier" {
				allNamed = false
			}
		}
		if node.ImportKind == "type" {
			if imports.typeOnlyNamedImport == nil && allNamed {
				imports.typeOnlyNamedImport = node
			}
		} else if imports.valueOnlyNamedImport == nil && len(node.Specifiers) > 0 && allNamed {
			imports.valueOnlyNamedImport = node
			imports.valueImport = node
		} else if imports.valueImport == nil && slices.ContainsFunc(node.Specifiers, func(s ast.Node) bool { return s.Type() == "ImportDefaultSpecifier" }) {
			imports.valueImport = node
		}
		var typeSpecifiers, inlineTypeSpecifiers, valueSpecifiers, unusedSpecifiers []ast.Node
		for _, specifier := range node.Specifiers {
			if s, ok := specifier.(*ast.ImportSpecifier); ok && s.ImportKind == "type" {
				inlineTypeSpecifiers = append(inlineTypeSpecifiers, specifier)
				continue
			}
			variable := sc.GetDeclaredVariables(specifier)[0]
			if len(variable.References) == 0 {
				unusedSpecifiers = append(unusedSpecifiers, specifier)
				continue
			}
			onlyHasTypeReferences := true
			for _, ref := range variable.References {
				if !onlyTypeReference(ref.Identifier, ref.IsValueReference, ref.IsTypeReference, node.ImportKind) {
					onlyHasTypeReferences = false
					break
				}
			}
			if onlyHasTypeReferences {
				typeSpecifiers = append(typeSpecifiers, specifier)
			} else {
				valueSpecifiers = append(valueSpecifiers, specifier)
			}
		}
		if node.ImportKind == "value" && len(typeSpecifiers) > 0 {
			imports.reportValueImports = append(imports.reportValueImports, &reportValueImport{
				node:                 node,
				inlineTypeSpecifiers: inlineTypeSpecifiers,
				typeSpecifiers:       typeSpecifiers,
				unusedSpecifiers:     unusedSpecifiers,
				valueSpecifiers:      valueSpecifiers,
			})
		}
	}
	listeners["Program:exit"] = func(ast.Node) {
		if hasDecoratorMetadata {
			// Upstream reports nothing in a file with decorators when
			// emitDecoratorMetadata and experimentalDecorators are on.
			return
		}
		for _, source := range objectKeyOrder(sourceOrder) {
			imports := sourceImportsMap[source]
			for _, report := range imports.reportValueImports {
				if len(report.valueSpecifiers) == 0 && len(report.unusedSpecifiers) == 0 && report.node.ImportKind != "type" {
					if len(report.node.Attributes) == 0 {
						ctx.Report(linter.ReportDescriptor{
							Node:      report.node,
							MessageID: "typeOverValue",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return fixToTypeImportDeclaration(f, report, imports)
							},
						})
					}
					continue
				}
				var importNames []string
				for _, s := range report.typeSpecifiers {
					if local, ok := nodeProp(s, "local").(*ast.Identifier); ok {
						importNames = append(importNames, `"`+local.Name+`"`)
					}
				}
				// The report covers the type specifiers when they are
				// adjacent, and otherwise the declaration.
				first := report.typeSpecifiers[0]
				last := report.typeSpecifiers[len(report.typeSpecifiers)-1]
				specifiers := report.node.Specifiers
				loc := report.node.GetLoc()
				if slices.Index(specifiers, last)-slices.Index(specifiers, first) == len(report.typeSpecifiers)-1 {
					loc = ast.SourceLocation{Start: first.GetLoc().Start, End: last.GetLoc().End}
				}
				ctx.Report(linter.ReportDescriptor{
					Loc:       &linter.ReportLoc{Start: loc.Start, End: &loc.End},
					MessageID: "someImportsAreOnlyTypes",
					Data:      map[string]any{"typeImports": tsutil.FormatWordList(importNames)},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return fixToTypeImportDeclaration(f, report, imports)
					},
				})
			}
		}
	}
	return listeners
}

// onlyTypeReference is the test of each reference of an imported variable
// in upstream's onlyHasTypeReferences.
func onlyTypeReference(identifier ast.Node, isValueReference, isTypeReference bool, importKind string) bool {
	switch identifier.GetParent().Type() {
	case "ExportSpecifier", "ExportDefaultDeclaration", "TSExportAssignment":
		if isValueReference && isTypeReference {
			return importKind == "type"
		}
	}
	if isValueReference {
		child := identifier
		parent := identifier.GetParent()
		for parent != nil {
			switch p := parent.(type) {
			case *ast.TSTypeQuery:
				return true
			case *ast.TSQualifiedName:
				if p.Left != child {
					return false
				}
			case *ast.TSPropertySignature:
				return p.Key == child
			case *ast.MemberExpression:
				if p.Object != child {
					return false
				}
			default:
				return false
			}
			child = parent
			parent = parent.GetParent()
		}
	}
	return isTypeReference
}

// objectKeyOrder orders keys as Object.values orders the properties of a
// plain object: array indices in ascending numeric order, then the other
// keys in insertion order.
func objectKeyOrder(keys []string) []string {
	var indices, others []string
	for _, k := range keys {
		if isArrayIndex(k) {
			indices = append(indices, k)
		} else {
			others = append(others, k)
		}
	}
	sort.Slice(indices, func(i, j int) bool {
		a, _ := strconv.ParseUint(indices[i], 10, 64)
		b, _ := strconv.ParseUint(indices[j], 10, 64)
		return a < b
	})
	return append(indices, others...)
}

func isArrayIndex(k string) bool {
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 1<<32-1 && strconv.FormatUint(n, 10) == k
}
