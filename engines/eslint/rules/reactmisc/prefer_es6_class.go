package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/prefer-es6-class"] = preferES6Class
}

// preferES6Class ports prefer-es6-class.
func preferES6Class(ctx *linter.RuleContext) linter.Listeners {
	configuration := "always"
	if s, ok := ctx.Option(0).(string); ok && s != "" {
		configuration = s
	}
	return linter.Listeners{
		"ObjectExpression": func(n ast.Node) {
			if reactutil.IsES5Component(ctx, n) && configuration == "always" {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "shouldUseES6Class"})
			}
		},
		"ClassDeclaration": func(n ast.Node) {
			if reactutil.IsES6Component(ctx, n) && configuration == "never" {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "shouldUseCreateClass"})
			}
		},
	}
}
