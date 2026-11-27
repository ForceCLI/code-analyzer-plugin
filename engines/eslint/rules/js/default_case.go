package js

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var defaultCaseCommentPattern = jsregex.MustNew(`^no default$`, "iu")

// defaultCase ports default-case.
func defaultCase(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	pattern := defaultCaseCommentPattern
	if p, _ := ctx.ObjectOption(0)["commentPattern"].(string); p != "" {
		re, err := jsregex.New(p, "u")
		if err != nil {
			panic(linter.SyntaxError(fmt.Sprintf("Invalid regular expression: /%s/u: %v", p, err)))
		}
		pattern = re
	}
	return linter.Listeners{
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			// An empty switch is reported by no-empty.
			if len(node.Cases) == 0 {
				return
			}
			for _, c := range node.Cases {
				if c.(*ast.SwitchCase).Test == nil {
					return
				}
			}
			comments := sc.GetCommentsAfter(node.Cases[len(node.Cases)-1])
			if len(comments) == 0 || !jsRegexTest(pattern, jsvalue.Trim(comments[len(comments)-1].Value)) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingDefaultCase"})
			}
		},
	}
}
