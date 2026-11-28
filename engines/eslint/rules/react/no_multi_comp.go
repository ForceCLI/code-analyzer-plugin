package react

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-multi-comp"] = detect(noMultiComp)
}

// noMultiComp ports no-multi-comp: every component after the first of a
// file (function components and wrapped components are left out with
// ignoreStateless).
func noMultiComp(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	ignoreStateless := boolOption(ctx, "ignoreStateless")
	isIgnored := func(c *component) bool {
		return ignoreStateless && (strings.Contains(c.node.Type(), "Function") || d.isPragmaComponentWrapper(c.node))
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			if comps.length() <= 1 {
				return
			}
			var kept []*component
			for _, c := range comps.list() {
				if !isIgnored(c) {
					kept = append(kept, c)
				}
			}
			for i := 1; i < len(kept); i++ {
				ctx.Report(linter.ReportDescriptor{Node: kept[i].node, MessageID: "onlyOneComponent"})
			}
		},
	}
}
