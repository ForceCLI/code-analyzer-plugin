package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-redundant-should-component-update"] = noRedundantShouldComponentUpdate
}

// noRedundantShouldComponentUpdate ports
// no-redundant-should-component-update.
func noRedundantShouldComponentUpdate(ctx *linter.RuleContext) linter.Listeners {
	getNodeName := func(n ast.Node) string {
		if id := reactutil.Child(n, "id"); id != nil {
			name, _ := reactutil.Name(id)
			return name
		}
		if parent := n.GetParent(); parent != nil {
			if id := reactutil.Child(parent, "id"); id != nil {
				name, _ := reactutil.Name(id)
				return name
			}
		}
		return ""
	}
	check := func(n ast.Node) {
		if !reactutil.IsPureComponent(ctx, n) {
			return
		}
		for _, property := range reactutil.GetComponentProperties(n) {
			if reactutil.GetPropertyName(property) == "shouldComponentUpdate" {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noShouldCompUpdate", Data: map[string]any{"component": getNodeName(n)}})
				return
			}
		}
	}
	return linter.Listeners{"ClassDeclaration": check, "ClassExpression": check}
}
