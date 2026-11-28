package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-this-in-sfc"] = detect(noThisInSFC)
}

// noThisInSFC ports no-this-in-sfc: this in a function component that is
// not the value of an object property.
func noThisInSFC(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			if n.(*ast.MemberExpression).Object.Type() != "ThisExpression" {
				return
			}
			c := comps.get(d.getParentStatelessComponent(n))
			if c == nil || (c.node != nil && c.node.GetParent() != nil && c.node.GetParent().Type() == "Property") {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noThisInSFC"})
		},
	}
}
