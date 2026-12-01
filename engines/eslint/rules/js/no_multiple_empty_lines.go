package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noMultipleEmptyLines ports no-multiple-empty-lines.
func noMultipleEmptyLines(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	maxBlank, maxEOF, maxBOF := 2, 2, 2
	if len(ctx.Options) > 0 {
		options := ctx.ObjectOption(0)
		maxBlank = noMultipleEmptyLinesInt(options["max"])
		maxEOF, maxBOF = maxBlank, maxBlank
		if v, ok := options["maxEOF"]; ok {
			maxEOF = noMultipleEmptyLinesInt(v)
		}
		if v, ok := options["maxBOF"]; ok {
			maxBOF = noMultipleEmptyLinesInt(v)
		}
	}

	// A final empty line is left out, since editors add a final line
	// break.
	allLines := sc.Lines
	if allLines[len(allLines)-1] == "" {
		allLines = allLines[:len(allLines)-1]
	}
	templateLiteralLines := map[int]bool{}

	return linter.Listeners{
		"TemplateLiteral": func(n ast.Node) {
			for _, quasi := range n.(*ast.TemplateLiteral).Quasis {
				for line := quasi.GetLoc().Start.Line; line < quasi.GetLoc().End.Line; line++ {
					templateLiteralLines[line] = true
				}
			}
		},
		"Program:exit": func(node ast.Node) {
			var lineNumbers []int
			for index, line := range allLines {
				if jsvalue.Trim(line) != "" || templateLiteralLines[index+1] {
					lineNumbers = append(lineNumbers, index+1)
				}
			}
			lineNumbers = append(lineNumbers, len(allLines)+1)
			lastLineNumber := 0
			for _, lineNumber := range lineNumbers {
				var messageID string
				var maxAllowed int
				switch {
				case lastLineNumber == 0:
					messageID, maxAllowed = "blankBeginningOfFile", maxBOF
				case lineNumber == len(allLines)+1:
					messageID, maxAllowed = "blankEndOfFile", maxEOF
				default:
					messageID, maxAllowed = "consecutiveBlank", maxBlank
				}
				if lineNumber-lastLineNumber-1 > maxAllowed {
					pluralizedLines := "lines"
					if maxAllowed == 1 {
						pluralizedLines = "line"
					}
					end := ast.Position{Line: lineNumber, Column: 0}
					last := lastLineNumber
					current := lineNumber
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						Loc:       &linter.ReportLoc{Start: ast.Position{Line: lastLineNumber + maxAllowed + 1, Column: 0}, End: &end},
						MessageID: messageID,
						Data:      map[string]any{"max": maxAllowed, "pluralizedLines": pluralizedLines},
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							rangeStart := sc.GetIndexFromLoc(ast.Position{Line: last + 1, Column: 0})
							// At the end of the file there is no next line,
							// so the removal ends at the end of the text.
							lineNumberAfterRemovedLines := current - maxAllowed
							rangeEnd := sc.Length()
							if lineNumberAfterRemovedLines <= len(allLines) {
								rangeEnd = sc.GetIndexFromLoc(ast.Position{Line: lineNumberAfterRemovedLines, Column: 0})
							}
							return linter.Fixes(f.RemoveRange(ast.Range{rangeStart, rangeEnd}))
						},
					})
				}
				lastLineNumber = lineNumber
			}
		},
	}
}

// noMultipleEmptyLinesInt returns a numeric option as an int.
func noMultipleEmptyLinesInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}
