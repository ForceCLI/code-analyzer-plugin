package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var noTabsTabs = regexp.MustCompile("\t+")

// noTabs ports no-tabs.
func noTabs(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	allowIndentationTabs := optionBool(ctx.ObjectOption(0), "allowIndentationTabs", false)
	return linter.Listeners{
		"Program": func(node ast.Node) {
			for index, line := range sc.Lines {
				for _, m := range noTabsTabs.FindAllStringIndex(line, -1) {
					if allowIndentationTabs && jsvalue.Trim(line[:m[0]]) == "" {
						continue
					}
					start := utf16Index(line, m[0])
					end := ast.Position{Line: index + 1, Column: start + m[1] - m[0]}
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						Loc:       &linter.ReportLoc{Start: ast.Position{Line: index + 1, Column: start}, End: &end},
						MessageID: "unexpectedTab",
					})
				}
			}
		},
	}
}
