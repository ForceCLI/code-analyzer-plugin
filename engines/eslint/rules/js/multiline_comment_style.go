package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	multilineCommentStyleLinebreak     = jsregex.MustNew("\r\n|[\r\n  ]", "gu")
	multilineCommentStyleStarredLine   = jsregex.MustNew(`^\s*\*`, "u")
	multilineCommentStyleBlankLine     = jsregex.MustNew(`^\s*$`, "u")
	multilineCommentStyleJSDocStart    = jsregex.MustNew(`^\*\s*$`, "u")
	multilineCommentStyleJSDocLine     = jsregex.MustNew(`^\s* `, "u")
	multilineCommentStyleLeadingSpace  = jsregex.MustNew(`^ `, "u")
	multilineCommentStyleStar          = jsregex.MustNew(`\s*\*`, "u")
	multilineCommentStyleStarAndSpace  = jsregex.MustNew(`\s*\* ?`, "u")
	multilineCommentStyleLineOffset    = jsregex.MustNew(`^(\s*\*?\s*)`, "u")
	multilineCommentStyleOffsetContent = jsregex.MustNew(`^(\s*\*?\s*)(.*)`, "u")
	multilineCommentStyleFirstLine     = jsregex.MustNew(`^\*?\s*$`, "u")
	multilineCommentStyleStarPrefix    = jsregex.MustNew(`^(\s*\*)`, "u")
	multilineCommentStyleSpacePrefix   = jsregex.MustNew(`^(\s*)`, "u")
	multilineCommentStyleNonSpace      = jsregex.MustNew(`\S+`, "u")
	multilineCommentStyleAlignPrefix   = jsregex.MustNew(`^(\s*(?:\/?\*)?(\s*))`, "u")
	multilineCommentStyleSlashStart    = jsregex.MustNew(`^\s*\/`, "u")
	multilineCommentStyleIgnorePattern = jsregex.MustNew(`^\s*(?:eslint|jshint\s+|jslint\s+|istanbul\s+|globals?\s+|exported\s+|jscs)`, "u")
)

// multilineCommentStyleSlice is String.prototype.slice: indices are in
// UTF-16 code units and a negative index counts from the end.
func multilineCommentStyleSlice(s string, start int, end ...int) string {
	units := jsregex.TextFromString(s).Units()
	n := len(units)
	clamp := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	from, to := clamp(start), n
	if len(end) > 0 {
		to = clamp(end[0])
	}
	if from >= to {
		return ""
	}
	return jsregex.NewText(units[from:to]).String()
}

// multilineCommentStyleGroup returns a group of a match, or "" when the
// match or the group is missing.
func multilineCommentStyleGroup(m *jsregex.Match, i int) string {
	if m == nil {
		return ""
	}
	s, _ := m.GroupString(i)
	return s
}

// multilineCommentStyleReplace replaces the first match of re in s.
func multilineCommentStyleReplace(re *jsregex.RegExp, s, replacement string) string {
	return jsReplaceFunc(re, s, func([]string, []bool, int) string { return replacement })
}

// multilineCommentStyle ports multiline-comment-style.
func multilineCommentStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option, _ := ctx.Option(0).(string)
	if option == "" {
		option = "starred-block"
	}
	checkJSDoc := jsTruthy(ctx.ObjectOption(1)["checkJSDoc"])
	length := jsvalue.UTF16Len

	splitLines := func(value string) []string {
		return splitJS(multilineCommentStyleLinebreak, value)
	}
	isStarredBlockComment := func(commentGroup []*linter.Token) bool {
		firstComment := commentGroup[0]
		if firstComment.Type != "Block" {
			return false
		}
		lines := splitLines(firstComment.Value)
		// The first and last lines can only contain whitespace.
		for i, line := range lines {
			re := multilineCommentStyleStarredLine
			if i == 0 || i == len(lines)-1 {
				re = multilineCommentStyleBlankLine
			}
			if !jsTest(re, line) {
				return false
			}
		}
		return len(lines) > 0
	}
	isJSDocComment := func(commentGroup []*linter.Token) bool {
		firstComment := commentGroup[0]
		if firstComment.Type != "Block" {
			return false
		}
		lines := splitLines(firstComment.Value)
		if !jsTest(multilineCommentStyleJSDocStart, lines[0]) {
			return false
		}
		for i := 1; i < len(lines)-1; i++ {
			if !jsTest(multilineCommentStyleJSDocLine, lines[i]) {
				return false
			}
		}
		return jsTest(multilineCommentStyleBlankLine, lines[len(lines)-1])
	}
	processSeparateLineComments := func(commentGroup []*linter.Token) []string {
		allLinesHaveLeadingSpace := true
		for _, comment := range commentGroup {
			if length(jsvalue.Trim(comment.Value)) > 0 && !strings.HasPrefix(comment.Value, " ") {
				allLinesHaveLeadingSpace = false
			}
		}
		var lines []string
		for _, comment := range commentGroup {
			if allLinesHaveLeadingSpace {
				lines = append(lines, multilineCommentStyleReplace(multilineCommentStyleLeadingSpace, comment.Value, ""))
			} else {
				lines = append(lines, comment.Value)
			}
		}
		return lines
	}
	processStarredBlockComment := func(comment *linter.Token) []string {
		all := splitLines(comment.Value)
		var lines []string
		for i, line := range all {
			if i == 0 || i == len(all)-1 {
				continue
			}
			lines = append(lines, multilineCommentStyleReplace(multilineCommentStyleBlankLine, line, ""))
		}
		allLinesHaveLeadingSpace := true
		for _, line := range lines {
			line = multilineCommentStyleReplace(multilineCommentStyleStar, line, "")
			if length(jsvalue.Trim(line)) > 0 && !strings.HasPrefix(line, " ") {
				allLinesHaveLeadingSpace = false
			}
		}
		re := multilineCommentStyleStar
		if allLinesHaveLeadingSpace {
			re = multilineCommentStyleStarAndSpace
		}
		result := make([]string, len(lines))
		for i, line := range lines {
			result[i] = multilineCommentStyleReplace(re, line, "")
		}
		return result
	}
	getInitialOffset := func(comment *linter.Token) string {
		return sc.Slice(comment.Range[0]-comment.Loc.Start.Column, comment.Range[0])
	}
	processBareBlockComment := func(comment *linter.Token) []string {
		lines := splitLines(comment.Value)
		for i, line := range lines {
			lines[i] = multilineCommentStyleReplace(multilineCommentStyleBlankLine, line, "")
		}
		leadingWhitespace := getInitialOffset(comment) + "   "
		offset := ""
		// The least indented line gives the offset of all the lines. The
		// first line is on the line of the opening /* and is not checked.
		for i, line := range lines {
			if length(jsvalue.Trim(line)) == 0 || i == 0 {
				continue
			}
			lineOffset := multilineCommentStyleGroup(jsExec(multilineCommentStyleLineOffset, line), 1)
			if length(lineOffset) < length(leadingWhitespace) {
				newOffset := multilineCommentStyleSlice(leadingWhitespace, length(lineOffset)-length(leadingWhitespace))
				if length(newOffset) > length(offset) {
					offset = newOffset
				}
			}
		}
		result := make([]string, len(lines))
		for i, line := range lines {
			match := jsExec(multilineCommentStyleOffsetContent, line)
			lineOffset := multilineCommentStyleGroup(match, 1)
			lineContents := multilineCommentStyleGroup(match, 2)
			switch {
			case length(lineOffset) > length(leadingWhitespace):
				result[i] = multilineCommentStyleSlice(lineOffset, length(leadingWhitespace)-(length(offset)+length(lineOffset))) + lineContents
			case length(lineOffset) < length(leadingWhitespace):
				result[i] = multilineCommentStyleSlice(lineOffset, length(leadingWhitespace)) + lineContents
			default:
				result[i] = lineContents
			}
		}
		return result
	}
	getCommentLines := func(commentGroup []*linter.Token) []string {
		firstComment := commentGroup[0]
		if firstComment.Type == "Line" {
			return processSeparateLineComments(commentGroup)
		}
		if isStarredBlockComment(commentGroup) {
			return processStarredBlockComment(firstComment)
		}
		return processBareBlockComment(firstComment)
	}
	convertToStarredBlock := func(firstComment *linter.Token, commentLinesList []string) string {
		initialOffset := getInitialOffset(firstComment)
		lines := make([]string, len(commentLinesList))
		for i, line := range commentLinesList {
			lines[i] = initialOffset + " * " + line
		}
		return "/*\n" + strings.Join(lines, "\n") + "\n" + initialOffset + " */"
	}
	convertToSeparateLines := func(firstComment *linter.Token, commentLinesList []string) string {
		lines := make([]string, len(commentLinesList))
		for i, line := range commentLinesList {
			lines[i] = "// " + line
		}
		return strings.Join(lines, "\n"+getInitialOffset(firstComment))
	}
	convertToBlock := func(firstComment *linter.Token, commentLinesList []string) string {
		return "/* " + strings.Join(commentLinesList, "\n"+getInitialOffset(firstComment)+"   ") + " */"
	}
	anyLine := func(lines []string, test func(string) bool) bool {
		for _, line := range lines {
			if test(line) {
				return true
			}
		}
		return false
	}
	containsEnd := func(line string) bool { return strings.Contains(line, "*/") }
	headLoc := func(firstComment *linter.Token) *linter.ReportLoc {
		end := ast.Position{Line: firstComment.Loc.Start.Line, Column: firstComment.Loc.Start.Column + 2}
		return &linter.ReportLoc{Start: firstComment.Loc.Start, End: &end}
	}
	groupLoc := func(commentGroup []*linter.Token) *linter.ReportLoc {
		end := commentGroup[len(commentGroup)-1].Loc.End
		return &linter.ReportLoc{Start: commentGroup[0].Loc.Start, End: &end}
	}

	checkStarredBlock := func(commentGroup []*linter.Token) {
		firstComment := commentGroup[0]
		commentLines := getCommentLines(commentGroup)
		if anyLine(commentLines, containsEnd) {
			return
		}
		if len(commentGroup) > 1 {
			ctx.Report(linter.ReportDescriptor{
				Loc:       groupLoc(commentGroup),
				MessageID: "expectedBlock",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if anyLine(commentLines, func(line string) bool { return strings.HasPrefix(line, "/") }) {
						return nil
					}
					r := ast.Range{firstComment.Range[0], commentGroup[len(commentGroup)-1].Range[1]}
					return linter.Fixes(f.ReplaceTextRange(r, convertToStarredBlock(firstComment, commentLines)))
				},
			})
			return
		}
		lines := splitLines(firstComment.Value)
		expectedLinePrefix := getInitialOffset(firstComment) + " *"
		if !jsTest(multilineCommentStyleFirstLine, lines[0]) {
			start := firstComment.Range[0]
			if strings.HasPrefix(firstComment.Value, "*") {
				start++
			}
			ctx.Report(linter.ReportDescriptor{
				Loc:       headLoc(firstComment),
				MessageID: "startNewline",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfterRange(ast.Range{start, start + 2}, "\n"+expectedLinePrefix))
				},
			})
		}
		if !jsTest(multilineCommentStyleBlankLine, lines[len(lines)-1]) {
			start := ast.Position{Line: firstComment.Loc.End.Line, Column: firstComment.Loc.End.Column - 2}
			end := firstComment.Loc.End
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: start, End: &end},
				MessageID: "endNewline",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{firstComment.Range[1] - 2, firstComment.Range[1]}, "\n"+expectedLinePrefix+"/"))
				},
			})
		}
		for lineNumber := firstComment.Loc.Start.Line + 1; lineNumber <= firstComment.Loc.End.Line; lineNumber++ {
			lineText := sc.Lines[lineNumber-1]
			errorType := "missingStar"
			if jsTest(multilineCommentStyleStarredLine, lineText) {
				errorType = "alignment"
			}
			if strings.HasPrefix(lineText, expectedLinePrefix) {
				continue
			}
			end := ast.Position{Line: lineNumber, Column: length(lineText)}
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: ast.Position{Line: lineNumber, Column: 0}, End: &end},
				MessageID: errorType,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					lineStartIndex := sc.GetIndexFromLoc(ast.Position{Line: lineNumber, Column: 0})
					if errorType == "alignment" {
						commentTextPrefix := multilineCommentStyleGroup(jsExec(multilineCommentStyleStarPrefix, lineText), 1)
						commentTextStartIndex := lineStartIndex + length(commentTextPrefix)
						return linter.Fixes(f.ReplaceTextRange(ast.Range{lineStartIndex, commentTextStartIndex}, expectedLinePrefix))
					}
					commentTextPrefix := multilineCommentStyleGroup(jsExec(multilineCommentStyleSpacePrefix, lineText), 1)
					commentTextStartIndex := lineStartIndex + length(commentTextPrefix)
					offset := ""
					for idx, line := range lines {
						if !jsTest(multilineCommentStyleNonSpace, line) {
							continue
						}
						lineTextToAlignWith := sc.Lines[firstComment.Loc.Start.Line-1+idx]
						match := jsExec(multilineCommentStyleAlignPrefix, lineTextToAlignWith)
						prefix := multilineCommentStyleGroup(match, 1)
						initialOffset := multilineCommentStyleGroup(match, 2)
						offset = multilineCommentStyleSlice(commentTextPrefix, length(prefix)) + initialOffset
						if jsTest(multilineCommentStyleSlashStart, lineText) && offset == "" {
							offset += " "
						}
						break
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{lineStartIndex, commentTextStartIndex}, expectedLinePrefix+offset))
				},
			})
		}
	}
	checkSeparateLines := func(commentGroup []*linter.Token) {
		firstComment := commentGroup[0]
		isJSDoc := isJSDocComment(commentGroup)
		if firstComment.Type != "Block" || (!checkJSDoc && isJSDoc) {
			return
		}
		commentLines := getCommentLines(commentGroup)
		if isJSDoc {
			commentLines = commentLines[1 : len(commentLines)-1]
		}
		tokenAfter := sc.GetTokenAfter(firstComment, linter.IncludeComments())
		if tokenAfter != nil && firstComment.Loc.End.Line == tokenAfter.Loc.Start.Line {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Loc:       headLoc(firstComment),
			MessageID: "expectedLines",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(firstComment, convertToSeparateLines(firstComment, commentLines)))
			},
		})
	}
	checkBareBlock := func(commentGroup []*linter.Token) {
		if isJSDocComment(commentGroup) {
			return
		}
		firstComment := commentGroup[0]
		commentLines := getCommentLines(commentGroup)
		// Consecutive line comments should be a block comment.
		if firstComment.Type == "Line" && len(commentLines) > 1 && !anyLine(commentLines, containsEnd) {
			ctx.Report(linter.ReportDescriptor{
				Loc:       groupLoc(commentGroup),
				MessageID: "expectedBlock",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					r := ast.Range{firstComment.Range[0], commentGroup[len(commentGroup)-1].Range[1]}
					return linter.Fixes(f.ReplaceTextRange(r, convertToBlock(firstComment, commentLines)))
				},
			})
		}
		// Block comments should not have a * at the start of each line.
		if isStarredBlockComment(commentGroup) {
			ctx.Report(linter.ReportDescriptor{
				Loc:       headLoc(firstComment),
				MessageID: "expectedBareBlock",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(firstComment, convertToBlock(firstComment, commentLines)))
				},
			})
		}
	}
	checkers := map[string]func([]*linter.Token){
		"starred-block":  checkStarredBlock,
		"separate-lines": checkSeparateLines,
		"bare-block":     checkBareBlock,
	}

	return linter.Listeners{
		"Program": func(ast.Node) {
			var commentList []*linter.Token
			for _, comment := range sc.GetAllComments() {
				if comment.Type == "Shebang" || jsTest(multilineCommentStyleIgnorePattern, comment.Value) {
					continue
				}
				tokenBefore := sc.GetTokenBefore(comment, linter.IncludeComments())
				if tokenBefore == nil || tokenBefore.Loc.End.Line < comment.Loc.Start.Line {
					commentList = append(commentList, comment)
				}
			}
			var commentGroups [][]*linter.Token
			for index, comment := range commentList {
				tokenBefore := sc.GetTokenBefore(comment, linter.IncludeComments())
				if comment.Type == "Line" && index > 0 && commentList[index-1].Type == "Line" &&
					tokenBefore != nil && tokenBefore.Loc.End.Line == comment.Loc.Start.Line-1 && tokenBefore == commentList[index-1] {
					commentGroups[len(commentGroups)-1] = append(commentGroups[len(commentGroups)-1], comment)
				} else {
					commentGroups = append(commentGroups, []*linter.Token{comment})
				}
			}
			check := checkers[option]
			for _, commentGroup := range commentGroups {
				if len(commentGroup) == 1 && commentGroup[0].Loc.Start.Line == commentGroup[0].Loc.End.Line {
					continue
				}
				check(commentGroup)
			}
		},
	}
}
