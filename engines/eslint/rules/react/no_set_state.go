package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-set-state"] = detect(noSetState)
}

// nodeList is a JavaScript array of nodes that rules keep on a component
// and push to.
type nodeList struct {
	nodes []ast.Node
}

// noSetState ports no-set-state: every this.setState call of a component.
func noSetState(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			callee, ok := n.(*ast.CallExpression).Callee.(*ast.MemberExpression)
			if !ok || callee.Object.Type() != "ThisExpression" || nameOf(callee.Property) != "setState" {
				return
			}
			c := comps.get(d.getParentComponent(n))
			usages := &nodeList{}
			if c != nil {
				if existing, ok := c.extra["setStateUsages"].(*nodeList); ok {
					usages = existing
				}
			}
			usages.nodes = append(usages.nodes, callee)
			comps.set(n, nil, func(c *component) {
				c.setExtra("useSetState", true)
				c.setExtra("setStateUsages", usages)
			})
		},
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if !c.flag("useSetState") {
					continue
				}
				usages, _ := c.extra["setStateUsages"].(*nodeList)
				if usages == nil {
					continue
				}
				for _, u := range usages.nodes {
					ctx.Report(linter.ReportDescriptor{Node: u, MessageID: "noSetState"})
				}
			}
		},
	}
}
