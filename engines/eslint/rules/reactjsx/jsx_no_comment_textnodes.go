package reactjsx

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-comment-textnodes"] = jsxNoCommentTextnodes
}

// startsLineWithComment reports whether a line of text, after white
// space, starts with // or /*: the regular expression /^\s*\/(\/|\*)/m.
func startsLineWithComment(text string) bool {
	runes := []rune(text)
	for start := 0; start <= len(runes); start++ {
		if start > 0 && !isLineTerminator(runes[start-1]) {
			continue
		}
		i := start
		for i < len(runes) && jsvalue.IsWhiteSpaceOrLineTerminator(runes[i]) {
			i++
		}
		if i+1 < len(runes) && runes[i] == '/' && (runes[i+1] == '/' || runes[i+1] == '*') {
			return true
		}
	}
	return false
}

func isLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

// jsxNoCommentTextnodes ports jsx-no-comment-textnodes: text children of
// JSX that look like comments.
func jsxNoCommentTextnodes(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node) {
		if !startsLineWithComment(ctx.SourceCode.GetText(node)) {
			return
		}
		parentType := node.GetParent().Type()
		if parentType != "JSXAttribute" && parentType != "JSXExpressionContainer" && strings.Contains(parentType, "JSX") {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "putCommentInBraces"})
		}
	}
	return linter.Listeners{
		"Literal": check,
		"JSXText": check,
	}
}
