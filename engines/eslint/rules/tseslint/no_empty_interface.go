package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-empty-interface", noEmptyInterface) }

// noEmptyInterface ports the deprecated no-empty-interface.
func noEmptyInterface(ctx *linter.RuleContext) linter.Listeners {
	allowSingleExtends := truthy(ctx.ObjectOption(0)["allowSingleExtends"])
	sc := ctx.SourceCode
	return linter.Listeners{
		"TSInterfaceDeclaration": func(n ast.Node) {
			node := n.(*ast.TSInterfaceDeclaration)
			if len(node.Body.(*ast.TSInterfaceBody).Body) != 0 {
				return
			}
			extend := node.Extends
			if len(extend) == 0 {
				ctx.Report(linter.ReportDescriptor{Node: node.ID, MessageID: "noEmpty"})
				return
			}
			if len(extend) != 1 || allowSingleExtends {
				return
			}
			fix := func(f *linter.RuleFixer) []linter.Fix {
				typeParam := ""
				if node.TypeParameters != nil {
					typeParam = sc.GetText(node.TypeParameters)
				}
				return linter.Fixes(f.ReplaceText(node, "type "+sc.GetText(node.ID)+typeParam+" = "+sc.GetText(extend[0])))
			}
			s := sc.GetScope(node)
			mergedWithClassDeclaration := false
			if variable := s.Set[node.ID.(*ast.Identifier).Name]; variable != nil {
				for _, def := range variable.Defs {
					if def.Node != nil && def.Node.Type() == "ClassDeclaration" {
						mergedWithClassDeclaration = true
						break
					}
				}
			}
			isInAmbientDeclaration := false
			if tsutil.IsDefinitionFile(ctx.Filename) && s.Type == scope.TypeTSModule {
				if module, ok := s.Block.(*ast.TSModuleDeclaration); ok && module.Declare {
					isInAmbientDeclaration = true
				}
			}
			d := linter.ReportDescriptor{Node: node.ID, MessageID: "noEmptyWithSuper"}
			switch {
			case !isInAmbientDeclaration && !mergedWithClassDeclaration:
				d.Fix = fix
			case !mergedWithClassDeclaration:
				d.Suggest = []linter.SuggestionDescriptor{{MessageID: "noEmptyWithSuper", Fix: fix}}
			}
			ctx.Report(d)
		},
	}
}
