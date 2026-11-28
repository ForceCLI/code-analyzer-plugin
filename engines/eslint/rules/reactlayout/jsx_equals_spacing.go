package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-equals-spacing"] = jsxEqualsSpacing
}

// jsxEqualsSpacing ports jsx-equals-spacing: spaces around the = of JSX
// attributes ("never" by default, or "always").
func jsxEqualsSpacing(ctx *linter.RuleContext) linter.Listeners {
	config, _ := ctx.Option(0).(string)
	if config == "" {
		config = "never"
	}
	sc := ctx.SourceCode
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			for _, a := range n.(*ast.JSXOpeningElement).Attributes {
				attr, ok := a.(*ast.JSXAttribute)
				if !ok || attr.Value == nil {
					continue
				}
				equalToken := sc.GetTokenAfter(attr.Name)
				spacedBefore := sc.IsSpaceBetweenTokens(attr.Name, equalToken)
				spacedAfter := sc.IsSpaceBetweenTokens(equalToken, attr.Value)
				loc := linter.LocAt(equalToken.Loc.Start)
				switch config {
				case "never":
					if spacedBefore {
						ctx.Report(linter.ReportDescriptor{Node: attr, Loc: loc, MessageID: "noSpaceBefore", Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.RemoveRange(ast.Range{attr.Name.GetRange()[1], equalToken.Range[0]}))
						}})
					}
					if spacedAfter {
						ctx.Report(linter.ReportDescriptor{Node: attr, Loc: loc, MessageID: "noSpaceAfter", Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.RemoveRange(ast.Range{equalToken.Range[1], attr.Value.GetRange()[0]}))
						}})
					}
				case "always":
					if !spacedBefore {
						ctx.Report(linter.ReportDescriptor{Node: attr, Loc: loc, MessageID: "needSpaceBefore", Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.InsertTextBefore(equalToken, " "))
						}})
					}
					if !spacedAfter {
						ctx.Report(linter.ReportDescriptor{Node: attr, Loc: loc, MessageID: "needSpaceAfter", Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.InsertTextAfter(equalToken, " "))
						}})
					}
				}
			}
		},
	}
}
