package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-empty-object-type", noEmptyObjectType) }

// noEmptyObjectType ports no-empty-object-type.
func noEmptyObjectType(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowInterfaces, _ := options["allowInterfaces"].(string)
	allowObjectTypes, _ := options["allowObjectTypes"].(string)
	var allowWithName *jsregex.RegExp
	if v, ok := options["allowWithName"]; ok && truthy(v) {
		allowWithName = optionJSRegExp(jsvalue.ToString(v), "u")
	}
	sc := ctx.SourceCode
	listeners := linter.Listeners{}
	if allowInterfaces != "always" {
		listeners["TSInterfaceDeclaration"] = func(n ast.Node) {
			node := n.(*ast.TSInterfaceDeclaration)
			id := node.ID.(*ast.Identifier)
			if allowWithName != nil && testJSRegExp(allowWithName, id.Name) {
				return
			}
			extend := node.Extends
			if len(node.Body.(*ast.TSInterfaceBody).Body) != 0 || (len(extend) == 1 && allowInterfaces == "with-single-extends") || len(extend) > 1 {
				return
			}
			merged := false
			if variable := sc.GetScope(node).Set[id.Name]; variable != nil {
				for _, def := range variable.Defs {
					if def.Node != node && def.Node != nil && (def.Node.Type() == "ClassDeclaration" || def.Node.Type() == "TSInterfaceDeclaration") {
						merged = true
						break
					}
				}
			}
			isDefaultExport := node.GetParent().Type() == "ExportDefaultDeclaration"
			shouldSuggest := !merged && !isDefaultExport
			typeParam := func() string {
				if node.TypeParameters != nil {
					return sc.GetText(node.TypeParameters)
				}
				return ""
			}
			if len(extend) == 0 {
				d := linter.ReportDescriptor{Node: node.ID, MessageID: "noEmptyInterface", Data: map[string]any{"option": "allowInterfaces"}}
				if shouldSuggest {
					for _, replacement := range []string{"object", "unknown"} {
						d.Suggest = append(d.Suggest, linter.SuggestionDescriptor{
							MessageID: "replaceEmptyInterface",
							Data:      map[string]any{"replacement": replacement},
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.ReplaceText(node, "type "+sc.GetText(node.ID)+typeParam()+" = "+replacement))
							},
						})
					}
				}
				ctx.Report(d)
				return
			}
			d := linter.ReportDescriptor{Node: node.ID, MessageID: "noEmptyInterfaceWithSuper"}
			if shouldSuggest {
				d.Suggest = []linter.SuggestionDescriptor{{
					MessageID: "replaceEmptyInterfaceWithSuper",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(node, "type "+sc.GetText(node.ID)+typeParam()+" = "+sc.GetText(extend[0])))
					},
				}}
			}
			ctx.Report(d)
		}
	}
	if allowObjectTypes != "always" {
		listeners["TSTypeLiteral"] = func(n ast.Node) {
			node := n.(*ast.TSTypeLiteral)
			parent := node.GetParent()
			if len(node.Members) > 0 || parent.Type() == "TSIntersectionType" {
				return
			}
			if alias, ok := parent.(*ast.TSTypeAliasDeclaration); ok && allowWithName != nil && testJSRegExp(allowWithName, alias.ID.(*ast.Identifier).Name) {
				return
			}
			d := linter.ReportDescriptor{Node: node, MessageID: "noEmptyObject", Data: map[string]any{"option": "allowObjectTypes"}}
			for _, replacement := range []string{"object", "unknown"} {
				d.Suggest = append(d.Suggest, linter.SuggestionDescriptor{
					MessageID: "replaceEmptyObjectType",
					Data:      map[string]any{"replacement": replacement},
					Fix:       func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(node, replacement)) },
				})
			}
			ctx.Report(d)
		}
	}
	return listeners
}
