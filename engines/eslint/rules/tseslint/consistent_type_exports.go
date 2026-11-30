package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-type-exports", consistentTypeExports) }

type consistentTypeExportsOptions struct {
	FixMixedExportsWithInlineTypeSpecifier bool `json:"fixMixedExportsWithInlineTypeSpecifier"`
}

type reportValueExport struct {
	node                 *ast.ExportNamedDeclaration
	inlineTypeSpecifiers []*ast.ExportSpecifier
	typeBasedSpecifiers  []*ast.ExportSpecifier
	valueSpecifiers      []*ast.ExportSpecifier
}

type sourceExports struct {
	reportValueExports []reportValueExport
}

// consistentTypeExports ports consistent-type-exports.
func consistentTypeExports(ctx *linter.RuleContext) linter.Listeners {
	var options consistentTypeExportsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	sourceExportsMap := map[string]*sourceExports{}
	var sourceOrder []string

	// isSymbolTypeBased gives 1 for a type, 0 for a value and -1 for a
	// symbol that cannot be resolved.
	var isSymbolTypeBased func(symbol *tsapi.Symbol) int
	isSymbolTypeBased = func(symbol *tsapi.Symbol) int {
		checker := services.Checker()
		if symbol == nil || checker.IsUnknownSymbol(symbol) {
			return -1
		}
		for _, decl := range symbol.Declarations {
			if tu.IsTypeOnlyImportOrExportDeclaration(decl) {
				return 1
			}
		}
		if symbol.Flags&tsapi.SymbolFlagsValue != 0 {
			return 0
		}
		if symbol.Flags&tsapi.SymbolFlagsAlias != 0 {
			return isSymbolTypeBased(checker.GetImmediateAliasedSymbol(symbol))
		}
		return 1
	}

	fixExportInsertType := func(f *linter.RuleFixer, node *ast.ExportNamedDeclaration) []linter.Fix {
		exportToken := sc.GetFirstToken(node)
		fixes := []linter.Fix{f.InsertTextAfter(exportToken, " type")}
		for _, s := range node.Specifiers {
			specifier := s.(*ast.ExportSpecifier)
			if specifier.ExportKind == "type" {
				kindToken := sc.GetFirstToken(specifier)
				firstTokenAfter := sc.GetTokenAfter(kindToken, linter.IncludeComments())
				fixes = append(fixes, f.RemoveRange(ast.Range{kindToken.Range[0], firstTokenAfter.Range[0]}))
			}
		}
		return fixes
	}
	fixSeparateNamedExports := func(f *linter.RuleFixer, report reportValueExport) []linter.Fix {
		node := report.node
		typeSpecifiers := append(append([]*ast.ExportSpecifier{}, report.typeBasedSpecifiers...), report.inlineTypeSpecifiers...)
		source, hasSource := exportSource(node)
		specifierNames := specifierTexts(typeSpecifiers)
		exportToken := sc.GetFirstToken(node)
		filteredSpecifierNames := specifierTexts(report.valueSpecifiers)
		openToken := sc.GetFirstToken(node, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == "{" }))
		closeToken := sc.GetLastToken(node, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == "}" }))
		from := ""
		if hasSource && source != "" {
			from = " from '" + source + "'"
		}
		return linter.Fixes(
			f.ReplaceTextRange(ast.Range{openToken.Range[1], closeToken.Range[0]}, " "+filteredSpecifierNames+" "),
			f.InsertTextBefore(exportToken, "export type { "+specifierNames+" }"+from+";\n"),
		)
	}
	fixAddTypeSpecifierToNamedExports := func(f *linter.RuleFixer, report reportValueExport) []linter.Fix {
		if report.node.ExportKind == "type" {
			return nil
		}
		var fixes []linter.Fix
		for _, specifier := range report.typeBasedSpecifiers {
			fixes = append(fixes, f.InsertTextBefore(specifier, "type "))
		}
		return fixes
	}

	return linter.Listeners{
		"ExportAllDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportAllDeclaration)
			if node.ExportKind == "type" {
				return
			}
			checker := services.Checker()
			moduleSymbol := sourceFileSymbolOfExport(checker, services.ESTreeNodeToTSNode(node))
			if moduleSymbol == nil {
				return
			}
			sourceFileType := checker.GetTypeOfSymbol(moduleSymbol)
			for _, property := range checker.GetPropertiesOfType(sourceFileType) {
				if checker.GetPropertyOfType(sourceFileType, property.Name) != nil {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "typeOverValue",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					asteriskToken := sc.GetFirstToken(node, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == "*" }))
					return linter.Fixes(f.InsertTextBefore(asteriskToken, "type "))
				},
			})
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			source, ok := exportSource(node)
			if !ok {
				source = "undefined"
			}
			exports := sourceExportsMap[source]
			if exports == nil {
				exports = &sourceExports{}
				sourceExportsMap[source] = exports
				sourceOrder = append(sourceOrder, source)
			}
			var typeBasedSpecifiers, inlineTypeSpecifiers, valueSpecifiers []*ast.ExportSpecifier
			if node.ExportKind != "type" {
				for _, s := range node.Specifiers {
					specifier := s.(*ast.ExportSpecifier)
					if specifier.ExportKind == "type" {
						inlineTypeSpecifiers = append(inlineTypeSpecifiers, specifier)
						continue
					}
					switch isSymbolTypeBased(services.GetSymbolAtLocation(specifier.Exported)) {
					case 1:
						typeBasedSpecifiers = append(typeBasedSpecifiers, specifier)
					case 0:
						valueSpecifiers = append(valueSpecifiers, specifier)
					}
				}
			}
			if node.ExportKind == "value" && len(typeBasedSpecifiers) > 0 || node.ExportKind == "type" && len(valueSpecifiers) > 0 {
				exports.reportValueExports = append(exports.reportValueExports, reportValueExport{node, inlineTypeSpecifiers, typeBasedSpecifiers, valueSpecifiers})
			}
		},
		"Program:exit": func(ast.Node) {
			for _, source := range objectKeyOrder(sourceOrder) {
				for _, report := range sourceExportsMap[source].reportValueExports {
					if len(report.valueSpecifiers) == 0 {
						ctx.Report(linter.ReportDescriptor{
							Node:      report.node,
							MessageID: "typeOverValue",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return fixExportInsertType(f, report.node)
							},
						})
						continue
					}
					var allExportNames []string
					for _, specifier := range report.typeBasedSpecifiers {
						if id, ok := specifier.Local.(*ast.Identifier); ok {
							allExportNames = append(allExportNames, id.Name)
						} else if lit, ok := specifier.Local.(*ast.Literal); ok {
							allExportNames = append(allExportNames, tsutil.LiteralString(lit))
						}
					}
					fix := func(f *linter.RuleFixer) []linter.Fix {
						if options.FixMixedExportsWithInlineTypeSpecifier {
							return fixAddTypeSpecifierToNamedExports(f, report)
						}
						return fixSeparateNamedExports(f, report)
					}
					if len(allExportNames) == 1 {
						ctx.Report(linter.ReportDescriptor{Node: report.node, MessageID: "singleExportIsType", Data: map[string]any{"exportNames": allExportNames[0]}, Fix: fix})
					} else {
						ctx.Report(linter.ReportDescriptor{Node: report.node, MessageID: "multipleExportsAreTypes", Data: map[string]any{"exportNames": tsutil.FormatWordList(allExportNames)}, Fix: fix})
					}
				}
			}
		},
	}
}

// sourceFileSymbolOfExport returns the symbol of the source file that the
// module specifier of an `export *` declaration resolves to, or nil when
// it resolves to no source file of the program. Upstream resolves the
// specifier with ts.resolveModuleName and the program's compiler options,
// as the program resolved it; an ambient module (declare module 'x') is
// not a source file.
func sourceFileSymbolOfExport(checker *tsapi.Checker, decl *tsapi.Node) *tsapi.Symbol {
	if decl == nil || decl.Kind != tsapi.KindExportDeclaration {
		return nil
	}
	specifier := decl.AsExportDeclaration().ModuleSpecifier
	if specifier == nil {
		return nil
	}
	symbol := checker.ResolveExternalModuleName(specifier)
	if symbol == nil || symbol.ValueDeclaration == nil || symbol.ValueDeclaration.Kind != tsapi.KindSourceFile {
		return nil
	}
	return checker.GetSymbolAtLocation(symbol.ValueDeclaration)
}

// exportSource is getSourceFromExport: the string value of the export's
// source.
func exportSource(node *ast.ExportNamedDeclaration) (string, bool) {
	if lit, ok := node.Source.(*ast.Literal); ok {
		if s, ok := lit.Value.(string); ok {
			return s, true
		}
	}
	return "", false
}

func specifierTexts(specifiers []*ast.ExportSpecifier) string {
	names := make([]string, len(specifiers))
	for i, s := range specifiers {
		names[i] = specifierText(s)
	}
	return strings.Join(names, ", ")
}

// specifierText is getSpecifierText.
func specifierText(specifier *ast.ExportSpecifier) string {
	name := func(n ast.Node) string {
		switch n := n.(type) {
		case *ast.Literal:
			return n.Raw
		case *ast.Identifier:
			return n.Name
		}
		return ""
	}
	exportedName, localName := name(specifier.Exported), name(specifier.Local)
	if exportedName != localName {
		return localName + " as " + exportedName
	}
	return localName
}
