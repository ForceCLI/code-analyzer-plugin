package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-type-definitions", consistentTypeDefinitions) }

// consistentTypeDefinitions ports consistent-type-definitions.
func consistentTypeDefinitions(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option, _ := ctx.Option(0).(string)
	withinGlobalModuleDeclaration := func(node ast.Node) bool {
		for _, a := range sc.GetAncestors(node) {
			if m, ok := a.(*ast.TSModuleDeclaration); ok && m.Declare && m.Kind == "global" {
				return true
			}
		}
		return false
	}
	listeners := linter.Listeners{}
	if option == "interface" {
		listeners["TSTypeAliasDeclaration[typeAnnotation.type='TSTypeLiteral']"] = func(n ast.Node) {
			node := n.(*ast.TSTypeAliasDeclaration)
			ctx.Report(linter.ReportDescriptor{
				Node:      node.ID,
				MessageID: "interfaceOverType",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					typeToken := sc.GetTokenBefore(node.ID, linter.Filter(func(t *linter.Token) bool { return t.Value == "type" }))
					equalsToken := sc.GetTokenBefore(node.TypeAnnotation, linter.Filter(func(t *linter.Token) bool { return t.Value == "=" }))
					beforeEquals := sc.GetTokenBefore(equalsToken, linter.IncludeComments())
					typeRange := node.TypeAnnotation.GetRange()
					return linter.Fixes(
						f.ReplaceText(typeToken, "interface"),
						f.ReplaceTextRange(ast.Range{beforeEquals.Range[1], typeRange[0]}, " "),
						f.RemoveRange(ast.Range{typeRange[1], node.Range[1]}),
					)
				},
			})
		}
	}
	if option == "type" {
		listeners["TSInterfaceDeclaration"] = func(n ast.Node) {
			node := n.(*ast.TSInterfaceDeclaration)
			var fix func(*linter.RuleFixer) []linter.Fix
			if !withinGlobalModuleDeclaration(node) {
				fix = func(f *linter.RuleFixer) []linter.Fix {
					typeNode := node.ID
					if node.TypeParameters != nil {
						typeNode = node.TypeParameters
					}
					var fixes []linter.Fix
					if first := sc.GetTokenBefore(node.ID); first != nil {
						fixes = append(fixes, f.ReplaceText(first, "type"), f.ReplaceTextRange(ast.Range{typeNode.GetRange()[1], node.Body.GetRange()[0]}, " = "))
					}
					for _, heritage := range node.Extends {
						fixes = append(fixes, f.InsertTextAfter(node.Body, " & "+sc.GetText(heritage)))
					}
					if node.Parent.Type() == "ExportDefaultDeclaration" {
						fixes = append(fixes,
							f.RemoveRange(ast.Range{node.Parent.GetRange()[0], node.Range[0]}),
							f.InsertTextAfter(node.Body, "\nexport default "+node.ID.(*ast.Identifier).Name))
					}
					return fixes
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node.ID, MessageID: "typeOverInterface", Fix: fix})
		}
	}
	return listeners
}
