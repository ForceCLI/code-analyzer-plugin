package reactjsx

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-duplicate-props"] = jsxNoDuplicateProps
}

// jsxNoDuplicateProps ports jsx-no-duplicate-props: an attribute name
// (not a namespaced one) given twice on an element.
func jsxNoDuplicateProps(ctx *linter.RuleContext) linter.Listeners {
	ignoreCase, _ := ctx.ObjectOption(0)["ignoreCase"].(bool)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			props := map[string]bool{}
			for _, decl := range n.(*ast.JSXOpeningElement).Attributes {
				attr, ok := decl.(*ast.JSXAttribute)
				if !ok {
					continue
				}
				id, ok := attr.Name.(*ast.JSXIdentifier)
				if !ok {
					continue
				}
				name := id.Name
				if ignoreCase {
					name = strings.ToLower(name)
				}
				if props[name] {
					ctx.Report(linter.ReportDescriptor{Node: decl, MessageID: "noDuplicateProps"})
				} else {
					props[name] = true
				}
			}
		},
	}
}
