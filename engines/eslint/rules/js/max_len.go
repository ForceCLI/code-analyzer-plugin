package js

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var maxLenURL = regexp.MustCompile(`[^:/?#]://[^?#]`)

// maxLenComputeLineLength returns the length of a line in code points, with
// each tab counted as the number of spaces to the next tab stop.
func maxLenComputeLineLength(line string, tabWidth int) int {
	extraCharacterCount := 0
	offset := 0
	for _, r := range line {
		if r == '\t' {
			totalOffset := offset + extraCharacterCount
			previousTabStopOffset := 0
			if tabWidth != 0 {
				previousTabStopOffset = totalOffset % tabWidth
			}
			extraCharacterCount += tabWidth - previousTabStopOffset - 1
		}
		if r >= 0x10000 {
			offset += 2
		} else {
			offset++
		}
	}
	return utf8.RuneCountInString(line) + extraCharacterCount
}

// maxLen ports max-len.
func maxLen(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := map[string]any{}
	if len(ctx.Options) > 0 {
		if last, ok := ctx.Options[len(ctx.Options)-1].(map[string]any); ok {
			for k, v := range last {
				options[k] = v
			}
		}
	}
	if code, ok := ctx.Option(0).(float64); ok {
		options["code"] = code
	}
	if tabWidth, ok := ctx.Option(1).(float64); ok {
		options["tabWidth"] = tabWidth
	}
	maxLength := 80
	if code, ok := options["code"].(float64); ok {
		maxLength = int(code)
	}
	tabWidth := 4
	if w, ok := options["tabWidth"].(float64); ok {
		tabWidth = int(w)
	}
	ignoreComments := optionBool(options, "ignoreComments", false)
	ignoreStrings := optionBool(options, "ignoreStrings", false)
	ignoreTemplateLiterals := optionBool(options, "ignoreTemplateLiterals", false)
	ignoreRegExpLiterals := optionBool(options, "ignoreRegExpLiterals", false)
	ignoreTrailingComments := optionBool(options, "ignoreTrailingComments", false) || ignoreComments
	ignoreUrls := optionBool(options, "ignoreUrls", false)
	maxCommentLength := 0
	if c, ok := options["comments"].(float64); ok {
		maxCommentLength = int(c)
	}
	var ignorePattern *jsregex.RegExp
	if p, ok := options["ignorePattern"].(string); ok && p != "" {
		ignorePattern = optionRegExp(p, "u")
	}

	isTrailingComment := func(line string, lineNumber int, comment ast.SourceLocation) bool {
		return comment.Start.Line == lineNumber && lineNumber <= comment.End.Line &&
			(comment.End.Line > lineNumber || comment.End.Column == jsvalue.UTF16Len(line))
	}
	isFullLineComment := func(line string, lineNumber int, comment ast.SourceLocation) bool {
		start, end := comment.Start, comment.End
		isFirstTokenOnLine := jsvalue.Trim(utf16Slice(line, 0, start.Column)) == ""
		return (start.Line < lineNumber || (start.Line == lineNumber && isFirstTokenOnLine)) &&
			(end.Line > lineNumber || (end.Line == lineNumber && end.Column == jsvalue.UTF16Len(line)))
	}
	isJSXEmptyExpressionInSingleLineContainer := func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if _, ok := node.(*ast.JSXEmptyExpression); !ok {
			return false
		}
		parent, ok := node.GetParent().(*ast.JSXExpressionContainer)
		return ok && parent.Loc.Start.Line == parent.Loc.End.Line
	}
	stripTrailingComment := func(line string, comment ast.SourceLocation) string {
		return strings.TrimRightFunc(utf16Slice(line, 0, comment.Start.Column), jsvalue.IsWhiteSpaceOrLineTerminator)
	}
	groupByLineNumber := func(tokens []*linter.Token) map[int]bool {
		lines := map[int]bool{}
		for _, t := range tokens {
			for j := t.Loc.Start.Line; j <= t.Loc.End.Line; j++ {
				lines[j] = true
			}
		}
		return lines
	}
	// getAllComments returns the locations of the comments, with a comment
	// in a JSXExpressionContainer on a single line replaced by the
	// container.
	getAllComments := func() []ast.SourceLocation {
		var comments []ast.SourceLocation
		var lastContainer ast.Node
		for _, comment := range sc.GetAllComments() {
			containing := sc.GetNodeByRangeIndex(comment.Range[0])
			if isJSXEmptyExpressionInSingleLineContainer(containing) {
				parent := containing.GetParent()
				if len(comments) == 0 || lastContainer != parent {
					comments = append(comments, parent.GetLoc())
					lastContainer = parent
				}
			} else {
				comments = append(comments, comment.Loc)
				lastContainer = nil
			}
		}
		return comments
	}

	return linter.Listeners{
		"Program": func(node ast.Node) {
			var comments []ast.SourceLocation
			if ignoreComments || maxCommentLength != 0 || ignoreTrailingComments {
				comments = getAllComments()
			}
			commentsIndex := 0
			var strs, templates, regexps []*linter.Token
			for _, t := range sc.Tokens() {
				switch t.Type {
				case "String":
					strs = append(strs, t)
				case "JSXText":
					if n := sc.GetNodeByRangeIndex(t.Range[0] - 1); n != nil && n.Type() == "JSXAttribute" {
						strs = append(strs, t)
					}
				case "Template":
					templates = append(templates, t)
				case "RegularExpression":
					regexps = append(regexps, t)
				}
			}
			stringsByLine := groupByLineNumber(strs)
			templateLiteralsByLine := groupByLineNumber(templates)
			regExpLiteralsByLine := groupByLineNumber(regexps)

			for i, line := range sc.Lines {
				lineNumber := i + 1
				lineIsComment := false
				textToMeasure := line
				if commentsIndex < len(comments) {
					// Upstream advances past the comments that start on or
					// before this line, then steps back by one.
					for {
						commentsIndex++
						if commentsIndex >= len(comments) || comments[commentsIndex].Start.Line > lineNumber {
							break
						}
					}
					commentsIndex--
					comment := comments[commentsIndex]
					if isFullLineComment(line, lineNumber, comment) {
						lineIsComment = true
					} else if ignoreTrailingComments && isTrailingComment(line, lineNumber, comment) {
						textToMeasure = stripTrailingComment(line, comment)
						for lastIndex := commentsIndex - 1; lastIndex >= 0 && isTrailingComment(textToMeasure, lineNumber, comments[lastIndex]); lastIndex-- {
							textToMeasure = stripTrailingComment(textToMeasure, comments[lastIndex])
						}
					}
				}
				if (ignorePattern != nil && jsTest(ignorePattern, textToMeasure)) ||
					(ignoreUrls && maxLenURL.MatchString(textToMeasure)) ||
					(ignoreStrings && stringsByLine[lineNumber]) ||
					(ignoreTemplateLiterals && templateLiteralsByLine[lineNumber]) ||
					(ignoreRegExpLiterals && regExpLiteralsByLine[lineNumber]) {
					continue
				}
				lineLength := maxLenComputeLineLength(textToMeasure, tabWidth)
				commentLengthApplies := lineIsComment && maxCommentLength != 0
				if lineIsComment && ignoreComments {
					continue
				}
				end := ast.Position{Line: lineNumber, Column: jsvalue.UTF16Len(textToMeasure)}
				loc := &linter.ReportLoc{Start: ast.Position{Line: lineNumber, Column: 0}, End: &end}
				if commentLengthApplies {
					if lineLength > maxCommentLength {
						ctx.Report(linter.ReportDescriptor{
							Node:      node,
							Loc:       loc,
							MessageID: "maxComment",
							Data:      map[string]any{"lineLength": lineLength, "maxCommentLength": maxCommentLength},
						})
					}
				} else if lineLength > maxLength {
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						Loc:       loc,
						MessageID: "max",
						Data:      map[string]any{"lineLength": lineLength, "maxLength": maxLength},
					})
				}
			}
		},
	}
}
