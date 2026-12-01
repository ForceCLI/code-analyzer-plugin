package jest

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("require-top-level-describe", requireTopLevelDescribe) }

// requireTopLevelDescribe ports require-top-level-describe.
func requireTopLevelDescribe(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	maxOption, ok := ctx.ObjectOption(0)["maxNumberOfTopLevelDescribes"]
	max := math.Inf(1)
	if ok {
		max, _ = maxOption.(float64)
	} else {
		maxOption = max
	}
	numberOfTopLevelDescribeBlocks := 0
	numberOfDescribeBlocks := 0
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil {
				return
			}
			if call.kind == "describe" {
				numberOfDescribeBlocks++
				if numberOfDescribeBlocks == 1 {
					numberOfTopLevelDescribeBlocks++
					if float64(numberOfTopLevelDescribeBlocks) > max {
						s := "s"
						if max == 1 {
							s = ""
						}
						ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "tooManyDescribes", Data: map[string]any{"max": maxOption, "s": s}})
					}
				}
				return
			}
			if numberOfDescribeBlocks == 0 {
				switch call.kind {
				case "test":
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpectedTestCase"})
				case "hook":
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpectedHook"})
				}
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "describe") {
				numberOfDescribeBlocks--
			}
		},
	}
}
