package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// linebreakStyle ports linebreak-style.
func linebreakStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program": func(node ast.Node) {
			style, _ := ctx.Option(0).(string)
			if style == "" {
				style = "unix"
			}
			expectedLF := style == "unix"
			expectedLFChars := "\r\n"
			messageID := "expectedCRLF"
			if expectedLF {
				expectedLFChars = "\n"
				messageID = "expectedLF"
			}
			source := sc.Text
			for i, m := range astutils.CreateGlobalLinebreakMatcher().FindAllStringIndex(source, -1) {
				line := i + 1
				if source[m[0]:m[1]] == expectedLFChars {
					continue
				}
				index := utf16Index(source, m[0])
				r := ast.Range{index, index + jsvalue.UTF16Len(source[m[0]:m[1]])}
				end := ast.Position{Line: line + 1, Column: 0}
				ctx.Report(linter.ReportDescriptor{
					Node: node,
					Loc: &linter.ReportLoc{
						Start: ast.Position{Line: line, Column: jsvalue.UTF16Len(sc.Lines[line-1])},
						End:   &end,
					},
					MessageID: messageID,
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(r, expectedLFChars))
					},
				})
			}
		},
	}
}
