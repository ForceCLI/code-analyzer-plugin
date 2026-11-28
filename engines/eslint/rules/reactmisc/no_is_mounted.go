package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-is-mounted"] = noIsMounted
}

// noIsMounted ports no-is-mounted: this.isMounted() inside a property or
// method.
func noIsMounted(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			callee, ok := n.(*ast.CallExpression).Callee.(*ast.MemberExpression)
			if !ok || !reactutil.Is(callee.Object, "ThisExpression") || !reactutil.NameIs(callee.Property, "isMounted") {
				return
			}
			for _, ancestor := range ctx.SourceCode.GetAncestors(n) {
				if reactutil.Is(ancestor, "Property") || reactutil.Is(ancestor, "MethodDefinition") {
					ctx.Report(linter.ReportDescriptor{Node: callee, MessageID: "noIsMounted"})
					break
				}
			}
		},
	}
}
