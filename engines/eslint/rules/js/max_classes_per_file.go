package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxClassesPerFile ports max-classes-per-file.
func maxClassesPerFile(ctx *linter.RuleContext) linter.Listeners {
	var ignoreExpressions bool
	var limit any = float64(1)
	switch o := ctx.Option(0).(type) {
	case float64:
		if o != 0 {
			limit = o
		}
	case map[string]any:
		ignoreExpressions = jsTruthy(optionProperty(o, "ignoreExpressions"))
		if v := optionProperty(o, "max"); jsTruthy(v) {
			limit = v
		}
	}
	classCount := 0
	return linter.Listeners{
		"Program": func(ast.Node) { classCount = 0 },
		"Program:exit": func(node ast.Node) {
			if jsvalue.GreaterThan(float64(classCount), limit) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "maximumExceeded", Data: map[string]any{"classCount": classCount, "max": limit}})
			}
		},
		"ClassDeclaration": func(ast.Node) { classCount++ },
		"ClassExpression": func(ast.Node) {
			if !ignoreExpressions {
				classCount++
			}
		},
	}
}
