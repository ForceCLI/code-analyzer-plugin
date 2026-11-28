package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-props-no-spread-multi"] = jsxPropsNoSpreadMulti
}

// jsxPropsNoSpreadMulti ports jsx-props-no-spread-multi: an identifier
// spread more than once into the props of an element.
func jsxPropsNoSpreadMulti(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			var spreads []*ast.JSXSpreadAttribute
			for _, attr := range n.(*ast.JSXOpeningElement).Attributes {
				if s, ok := attr.(*ast.JSXSpreadAttribute); ok {
					if _, ok := s.Argument.(*ast.Identifier); ok {
						spreads = append(spreads, s)
					}
				}
			}
			if len(spreads) < 2 {
				return
			}
			names := map[string]bool{}
			for _, s := range spreads {
				name := s.Argument.(*ast.Identifier).Name
				if names[name] {
					ctx.Report(linter.ReportDescriptor{Node: s, MessageID: "noMultiSpreading"})
				}
				names[name] = true
			}
		},
	}
}
