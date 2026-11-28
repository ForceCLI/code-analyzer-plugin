package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-find-dom-node"] = noFindDOMNode
}

// noFindDOMNode ports no-find-dom-node.
func noFindDOMNode(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			callee := n.(*ast.CallExpression).Callee
			is := reactutil.NameIs(callee, "findDOMNode")
			if m, ok := callee.(*ast.MemberExpression); ok && reactutil.NameIs(m.Property, "findDOMNode") {
				is = true
			}
			if is {
				ctx.Report(linter.ReportDescriptor{Node: callee, MessageID: "noFindDOMNode"})
			}
		},
	}
}
