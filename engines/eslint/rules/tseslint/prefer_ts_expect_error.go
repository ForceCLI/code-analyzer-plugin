package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-ts-expect-error", preferTSExpectError) }

var (
	tsIgnoreRegExpSingleLine = optionJSRegExp(`^\s*\/?\s*@ts-ignore`, "")
	tsIgnoreRegExpMultiLine  = optionJSRegExp(`^\s*(?:\/|\*)*\s*@ts-ignore`, "")
)

// preferTSExpectError ports the deprecated prefer-ts-expect-error.
func preferTSExpectError(ctx *linter.RuleContext) linter.Listeners {
	isValidTsIgnorePresent := func(comment *linter.Token) bool {
		if comment.Type == "Line" {
			return testJSRegExp(tsIgnoreRegExpSingleLine, comment.Value)
		}
		// Of a block comment only the last line is checked.
		lines := linebreakMatcher.Split(comment.Value, -1)
		return testJSRegExp(tsIgnoreRegExpMultiLine, lines[len(lines)-1])
	}
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, comment := range ctx.SourceCode.GetAllComments() {
				if !isValidTsIgnorePresent(comment) {
					continue
				}
				comment := comment
				ctx.Report(linter.ReportDescriptor{
					Node:      comment,
					MessageID: "preferExpectErrorComment",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						text := strings.Replace(comment.Value, "@ts-ignore", "@ts-expect-error", 1)
						if comment.Type == "Line" {
							text = "//" + text
						} else {
							text = "/*" + text + "*/"
						}
						return linter.Fixes(f.ReplaceText(comment, text))
					},
				})
			}
		},
	}
}
