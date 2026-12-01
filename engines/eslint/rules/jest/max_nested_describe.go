package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("max-nested-describe", maxNestedDescribe) }

// maxNestedDescribe ports max-nested-describe.
func maxNestedDescribe(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	maxOption := structure1MaxOption(ctx)
	max, _ := maxOption.(float64)
	var describes []ast.Node
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if !p.isType(n, "describe") {
				return
			}
			describes = append([]ast.Node{n}, describes...)
			if float64(len(describes)) > max {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "exceededMaxDepth", Data: map[string]any{"depth": len(describes), "max": maxOption}})
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if len(describes) > 0 && describes[0] == n {
				describes = describes[1:]
			}
		},
	}
}
