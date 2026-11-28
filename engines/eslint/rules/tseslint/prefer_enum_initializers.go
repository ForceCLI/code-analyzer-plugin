package tseslint

import (
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-enum-initializers", preferEnumInitializers) }

// preferEnumInitializers ports prefer-enum-initializers.
func preferEnumInitializers(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"TSEnumDeclaration": func(n ast.Node) {
			body, ok := n.(*ast.TSEnumDeclaration).Body.(*ast.TSEnumBody)
			if !ok {
				return
			}
			for index, m := range body.Members {
				member := m.(*ast.TSEnumMember)
				if member.Initializer != nil {
					continue
				}
				name := ctx.SourceCode.GetText(member)
				suggestion := func(suggested string) linter.SuggestionDescriptor {
					return linter.SuggestionDescriptor{
						MessageID: "defineInitializerSuggestion",
						Data:      map[string]any{"name": name, "suggested": suggested},
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.ReplaceText(member, name+" = "+suggested))
						},
					}
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      member,
					MessageID: "defineInitializer",
					Data:      map[string]any{"name": name},
					Suggest: []linter.SuggestionDescriptor{
						suggestion(strconv.Itoa(index)),
						suggestion(strconv.Itoa(index + 1)),
						suggestion("'" + name + "'"),
					},
				})
			}
		},
	}
}
