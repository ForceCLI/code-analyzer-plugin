package reactmisc

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-namespace"] = noNamespace
}

// noNamespace ports no-namespace: namespaced element names in JSX and in
// createElement calls.
func noNamespace(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, n) || len(call.Arguments) == 0 {
				return
			}
			lit, ok := call.Arguments[0].(*ast.Literal)
			if !ok {
				return
			}
			name, ok := stringValue(lit)
			if !ok || !strings.Contains(name, ":") {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noNamespace", Data: map[string]any{"name": name}})
		},
		"JSXOpeningElement": func(n ast.Node) {
			name := jsxastutils.ElementType(n)
			if !strings.Contains(name, ":") {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noNamespace", Data: map[string]any{"name": name}})
		},
	}
}
