package importplugin

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func typeSpecifierIsComma(t *linter.Token) bool {
	return t != nil && t.Type == "Punctuator" && t.Value == ","
}

// typeSpecifierKind returns the importKind of a node, "" when it has none.
func typeSpecifierKind(n ast.Node) string {
	v, _ := n.Prop("importKind")
	s, _ := v.(string)
	return s
}

// typeSpecifierImportText ports getImportText: a top-level import of the
// specifiers with the kind, or "" without specifiers.
func typeSpecifierImportText(node *ast.ImportDeclaration, sc *linter.SourceCode, specifiers []ast.Node, kind string) string {
	source := sc.GetText(node.Source)
	if len(specifiers) == 0 {
		return ""
	}
	var names []string
	for _, s := range specifiers {
		specifier := s.(*ast.ImportSpecifier)
		imported, local := idName(specifier.Imported), idName(specifier.Local)
		if imported == local {
			names = append(names, imported)
		} else {
			names = append(names, imported+" as "+local)
		}
	}
	return "import " + kind + " {" + strings.Join(names, ", ") + "} from " + source + ";"
}

// typeSpecifierOnlyDefaultOrNamespace reports whether the declaration has
// no specifiers or one default or namespace specifier, which are both
// inline and top-level.
func typeSpecifierOnlyDefaultOrNamespace(node *ast.ImportDeclaration) bool {
	if len(node.Specifiers) == 0 {
		return true
	}
	if len(node.Specifiers) != 1 {
		return false
	}
	t := node.Specifiers[0].Type()
	return t == "ImportDefaultSpecifier" || t == "ImportNamespaceSpecifier"
}

// importConsistentTypeSpecifierStyle ports
// rules/consistent-type-specifier-style.js.
func importConsistentTypeSpecifierStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	if ctx.Option(0) == "prefer-inline" {
		return linter.Listeners{
			"ImportDeclaration": func(n ast.Node) {
				node := n.(*ast.ImportDeclaration)
				kind := typeSpecifierKind(node)
				if kind == "value" || kind == "" || typeSpecifierOnlyDefaultOrNamespace(node) {
					return
				}
				ctx.Report(linter.ReportDescriptor{
					Node:    node,
					Message: "Prefer using inline {{kind}} specifiers instead of a top-level {{kind}}-only import.",
					Data:    map[string]any{"kind": kind},
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						var fixes []linter.Fix
						if kindToken := sc.GetFirstToken(node, linter.Skip(1)); kindToken != nil {
							fixes = append(fixes, fixer.Remove(kindToken))
						}
						for _, s := range node.Specifiers {
							fixes = append(fixes, fixer.InsertTextBefore(s, kind+" "))
						}
						return fixes
					},
				})
			},
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if kind := typeSpecifierKind(node); kind == "type" || kind == "typeof" || typeSpecifierOnlyDefaultOrNamespace(node) {
				return
			}
			var typeSpecifiers, typeofSpecifiers, valueSpecifiers []ast.Node
			var defaultSpecifier ast.Node
			for _, s := range node.Specifiers {
				if s.Type() == "ImportDefaultSpecifier" {
					defaultSpecifier = s
					continue
				}
				switch typeSpecifierKind(s) {
				case "type":
					typeSpecifiers = append(typeSpecifiers, s)
				case "typeof":
					typeofSpecifiers = append(typeofSpecifiers, s)
				case "value", "":
					valueSpecifiers = append(valueSpecifiers, s)
				}
			}
			typeImport := typeSpecifierImportText(node, sc, typeSpecifiers, "type")
			typeofImport := typeSpecifierImportText(node, sc, typeofSpecifiers, "typeof")
			newImports := jsTrim(typeImport + "\n" + typeofImport)
			const message = "Prefer using a top-level {{kind}}-only import instead of inline {{kind}} specifiers."
			if len(typeSpecifiers)+len(typeofSpecifiers) == len(node.Specifiers) {
				var kinds []string
				if len(typeSpecifiers) > 0 {
					kinds = append(kinds, "type")
				}
				if len(typeofSpecifiers) > 0 {
					kinds = append(kinds, "typeof")
				}
				ctx.Report(linter.ReportDescriptor{
					Node:    node,
					Message: message,
					Data:    map[string]any{"kind": strings.Join(kinds, "/")},
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(fixer.ReplaceText(node, newImports))
					},
				})
				return
			}
			removeSpecifiers := func(fixes []linter.Fix, fixer *linter.RuleFixer, specifiers []ast.Node) []linter.Fix {
				for _, s := range specifiers {
					if token := sc.GetTokenAfter(s); typeSpecifierIsComma(token) {
						fixes = append(fixes, fixer.Remove(token))
					}
					fixes = append(fixes, fixer.Remove(s))
				}
				return fixes
			}
			for _, specifier := range append(append([]ast.Node{}, typeSpecifiers...), typeofSpecifiers...) {
				ctx.Report(linter.ReportDescriptor{
					Node:    specifier,
					Message: message,
					Data:    map[string]any{"kind": typeSpecifierKind(specifier)},
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						var fixes []linter.Fix
						if len(valueSpecifiers) > 0 {
							fixes = removeSpecifiers(fixes, fixer, typeSpecifiers)
							fixes = removeSpecifiers(fixes, fixer, typeofSpecifiers)
							if maybeComma := sc.GetTokenAfter(valueSpecifiers[len(valueSpecifiers)-1]); typeSpecifierIsComma(maybeComma) {
								fixes = append(fixes, fixer.Remove(maybeComma))
							}
						} else if defaultSpecifier != nil {
							comma := sc.GetTokenAfter(defaultSpecifier, linter.Filter(typeSpecifierIsComma))
							closingBrace := sc.GetTokenAfter(node.Specifiers[len(node.Specifiers)-1], linter.Filter(func(t *linter.Token) bool {
								return t.Type == "Punctuator" && t.Value == "}"
							}))
							fixes = append(fixes, fixer.RemoveRange(ast.Range{comma.Range[0], closingBrace.Range[1]}))
						}
						return append(fixes, fixer.InsertTextAfter(node, "\n"+newImports))
					},
				})
			}
		},
	}
}
