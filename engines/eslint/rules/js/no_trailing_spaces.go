package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noTrailingSpacesBlank are the characters of upstream's BLANK_CLASS.
const noTrailingSpacesBlank = " \t            ​　"

// noTrailingSpaces ports no-trailing-spaces.
func noTrailingSpaces(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	skipBlankLines := optionBool(options, "skipBlankLines", false)
	ignoreComments := optionBool(options, "ignoreComments", false)

	getCommentLineNumbers := func() map[int]bool {
		lines := map[int]bool{}
		for _, comment := range sc.GetAllComments() {
			endLine := comment.Loc.End.Line
			if comment.Type == "Block" {
				endLine--
			}
			for i := comment.Loc.Start.Line; i <= endLine; i++ {
				lines[i] = true
			}
		}
		return lines
	}

	return linter.Listeners{
		"Program": func(node ast.Node) {
			linebreaks := astutils.CreateGlobalLinebreakMatcher().FindAllString(sc.Text, -1)
			commentLineNumbers := getCommentLineNumbers()
			totalLength := 0
			for i, line := range sc.Lines {
				lineNumber := i + 1
				linebreakLength := 1
				if i < len(linebreaks) {
					linebreakLength = len(linebreaks[i])
				}
				lineLength := jsvalue.UTF16Len(line) + linebreakLength
				trimmed := strings.TrimRight(line, noTrailingSpacesBlank)
				if len(trimmed) < len(line) {
					startColumn := jsvalue.UTF16Len(trimmed)
					endColumn := lineLength - linebreakLength
					rangeStart := totalLength + startColumn
					rangeEnd := totalLength + endColumn
					containing := sc.GetNodeByRangeIndex(rangeStart)
					if el, ok := containing.(*ast.TemplateElement); ok && containing != nil {
						parent := el.GetParent().GetRange()
						if rangeStart > parent[0] && rangeEnd < parent[1] {
							totalLength += lineLength
							continue
						}
					}
					if skipBlankLines && trimmed == "" {
						totalLength += lineLength
						continue
					}
					if !ignoreComments || !commentLineNumbers[lineNumber] {
						end := ast.Position{Line: lineNumber, Column: endColumn}
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							Loc:       &linter.ReportLoc{Start: ast.Position{Line: lineNumber, Column: startColumn}, End: &end},
							MessageID: "trailingSpace",
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(f.RemoveRange(ast.Range{rangeStart, rangeEnd}))
							},
						})
					}
				}
				totalLength += lineLength
			}
		},
	}
}
