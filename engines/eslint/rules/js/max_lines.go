package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxLines ports max-lines.
func maxLines(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option := ctx.Option(0)
	var limit any = float64(300)
	var skipComments, skipBlankLines bool
	switch o := option.(type) {
	case map[string]any:
		if v, ok := o["max"]; ok {
			limit = v
		}
		skipComments = jsTruthy(optionProperty(o, "skipComments"))
		skipBlankLines = jsTruthy(optionProperty(o, "skipBlankLines"))
	case float64:
		limit = o
	}
	isComment := func(t *linter.Token) bool { return t != nil && (t.Type == "Block" || t.Type == "Line") }
	// getLinesWithoutCode returns the lines of a comment that hold no code.
	getLinesWithoutCode := func(comment *linter.Token) []int {
		start, end := comment.Loc.Start.Line, comment.Loc.End.Line
		token := comment
		for {
			token = sc.GetTokenBefore(token, linter.IncludeComments())
			if !isComment(token) {
				break
			}
		}
		if token != nil && astutils.IsTokenOnSameLine(token, comment) {
			start++
		}
		token = comment
		for {
			token = sc.GetTokenAfter(token, linter.IncludeComments())
			if !isComment(token) {
				break
			}
		}
		if token != nil && astutils.IsTokenOnSameLine(comment, token) {
			end--
		}
		var lines []int
		for l := start; l <= end; l++ {
			lines = append(lines, l)
		}
		return lines
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			type line struct {
				number int
				text   string
			}
			var lines []line
			for i, text := range sc.Lines {
				lines = append(lines, line{i + 1, text})
			}
			// A final line break does not start a counted line.
			if len(lines) > 1 && lines[len(lines)-1].text == "" {
				lines = lines[:len(lines)-1]
			}
			if skipBlankLines {
				var kept []line
				for _, l := range lines {
					if jsvalue.Trim(l.text) != "" {
						kept = append(kept, l)
					}
				}
				lines = kept
			}
			if skipComments {
				commentLines := map[int]bool{}
				for _, c := range sc.GetAllComments() {
					for _, l := range getLinesWithoutCode(c) {
						commentLines[l] = true
					}
				}
				var kept []line
				for _, l := range lines {
					if !commentLines[l.number] {
						kept = append(kept, l)
					}
				}
				lines = kept
			}
			if !jsvalue.GreaterThan(float64(len(lines)), limit) {
				return
			}
			first := int(jsvalue.ToNumber(limit))
			last := sc.Lines[len(sc.Lines)-1]
			endPos := ast.Position{Line: len(sc.Lines), Column: jsvalue.UTF16Len(last)}
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: ast.Position{Line: lines[first].number, Column: 0}, End: &endPos},
				MessageID: "exceed",
				Data:      map[string]any{"max": limit, "actual": len(lines)},
			})
		},
	}
}
