package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// newlineAfterVar ports newline-after-var.
func newlineAfterVar(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	mode := "always"
	if ctx.Option(0) == "never" {
		mode = "never"
	}

	// commentEndLine maps the line where a comment starts to the line where
	// it ends; for several comments on a line, the last one counts.
	commentEndLine := map[int]int{}
	for _, comment := range sc.GetAllComments() {
		commentEndLine[comment.Loc.Start.Line] = comment.Loc.End.Line
	}

	// getLastToken returns the last token on the line of the end of node:
	// the token before a semicolon on a later line, else the last token.
	getLastToken := func(node ast.Node) *linter.Token {
		lastToken := sc.GetLastToken(node)
		if lastToken.Type == "Punctuator" && lastToken.Value == ";" {
			prev := sc.GetTokenBefore(lastToken)
			if prev.Loc.End.Line != lastToken.Loc.Start.Line {
				return prev
			}
		}
		return lastToken
	}
	isLastNode := func(node ast.Node) bool {
		token := sc.GetTokenAfter(node)
		return token == nil || (token.Type == "Punctuator" && token.Value == "}")
	}
	var getLastCommentLineOfBlock func(commentStartLine int) (int, bool)
	getLastCommentLineOfBlock = func(commentStartLine int) (int, bool) {
		currentCommentEnd, ok := commentEndLine[commentStartLine]
		if !ok {
			return 0, false
		}
		if _, ok := commentEndLine[currentCommentEnd+1]; ok {
			return getLastCommentLineOfBlock(currentCommentEnd + 1)
		}
		return currentCommentEnd, true
	}
	hasBlankLineAfterComment := func(token *linter.Token, commentStartLine int) bool {
		end, _ := getLastCommentLineOfBlock(commentStartLine)
		return token.Loc.Start.Line > end+1
	}

	return linter.Listeners{
		"VariableDeclaration": func(node ast.Node) {
			lastToken := getLastToken(node)
			var nextToken *linter.Token
			if lastToken == sc.GetLastToken(node) {
				nextToken = sc.GetTokenAfter(node)
			} else {
				nextToken = sc.GetLastToken(node)
			}
			nextLineNum := lastToken.Loc.End.Line + 1
			if nextToken == nil {
				return
			}
			switch node.GetParent().Type() {
			case "ForStatement", "ForInStatement", "ForOfStatement",
				"ExportNamedDeclaration", "ExportSpecifier", "ExportDefaultDeclaration", "ExportAllDeclaration":
				return
			}
			// Some coding styles use several var statements in a row.
			if nextToken.Type == "Keyword" && (nextToken.Value == "var" || nextToken.Value == "let" || nextToken.Value == "const") {
				return
			}
			if isLastNode(node) {
				return
			}
			noNextLineToken := nextToken.Loc.Start.Line > nextLineNum
			_, hasNextLineComment := commentEndLine[nextLineNum]

			if mode == "never" && noNextLineToken && !hasNextLineComment {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "unexpected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						linesBetween := astutils.LineBreakPattern.Split(sc.Slice(lastToken.Range[1], nextToken.Range[0]), -1)
						text := strings.Join(linesBetween[:len(linesBetween)-1], "") + "\n" + linesBetween[len(linesBetween)-1]
						return linter.Fixes(f.ReplaceTextRange(ast.Range{lastToken.Range[1], nextToken.Range[0]}, text))
					},
				})
			}
			if mode == "always" && (!noNextLineToken || (hasNextLineComment && !hasBlankLineAfterComment(nextToken, nextLineNum))) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "expected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						line, ok := lastToken.Loc.End.Line, true
						if noNextLineToken {
							line, ok = getLastCommentLineOfBlock(nextLineNum)
						}
						if ok && line == nextToken.Loc.Start.Line {
							return linter.Fixes(f.InsertTextBefore(nextToken, "\n\n"))
						}
						return linter.Fixes(f.InsertTextBeforeRange(ast.Range{nextToken.Range[0] - nextToken.Loc.Start.Column, nextToken.Range[1]}, "\n"))
					},
				})
			}
		},
	}
}
