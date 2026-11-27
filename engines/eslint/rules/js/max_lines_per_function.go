package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var blankLinePattern = regexp.MustCompile(`^[\s\x{feff}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]*$`)

// maxLinesPerFunction ports max-lines-per-function.
func maxLinesPerFunction(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	lines := sc.Lines
	var limit any = float64(50)
	var skipComments, skipBlankLines, iifes bool
	switch o := ctx.Option(0).(type) {
	case map[string]any:
		if v, ok := o["max"].(float64); ok {
			limit = v
		}
		skipComments = jsTruthy(optionProperty(o, "skipComments"))
		skipBlankLines = jsTruthy(optionProperty(o, "skipBlankLines"))
		iifes = jsTruthy(optionProperty(o, "IIFEs"))
	case float64:
		limit = o
	}
	commentLineNumbers := map[int]*linter.Token{}
	for _, c := range sc.GetAllComments() {
		for i := c.Loc.Start.Line; i <= c.Loc.End.Line; i++ {
			commentLineNumbers[i] = c
		}
	}
	isFullLineComment := func(line string, lineNumber int, comment *linter.Token) bool {
		start, end := comment.Loc.Start, comment.Loc.End
		isFirstTokenOnLine := start.Line == lineNumber && jsvalue.Trim(utf16Slice(line, 0, start.Column)) == ""
		isLastTokenOnLine := end.Line == lineNumber && jsvalue.Trim(utf16Slice(line, end.Column, -1)) == ""
		return (start.Line < lineNumber || isFirstTokenOnLine) && (end.Line > lineNumber || isLastTokenOnLine)
	}
	isIIFE := func(node ast.Node) bool {
		if node.Type() != "FunctionExpression" && node.Type() != "ArrowFunctionExpression" {
			return false
		}
		call, ok := node.GetParent().(*ast.CallExpression)
		return ok && call.Callee == node
	}
	isEmbedded := func(node ast.Node) bool {
		switch p := node.GetParent().(type) {
		case *ast.MethodDefinition:
			return p.Value == node
		case *ast.Property:
			return p.Value == node && (p.Method || p.Kind == "get" || p.Kind == "set")
		}
		return false
	}
	process := func(funcNode ast.Node) {
		node := funcNode
		if isEmbedded(funcNode) {
			node = funcNode.GetParent()
		}
		if !iifes && isIIFE(node) {
			return
		}
		lineCount := 0
		for i := node.GetLoc().Start.Line - 1; i < node.GetLoc().End.Line; i++ {
			line := lines[i]
			if skipComments {
				if c := commentLineNumbers[i+1]; c != nil && isFullLineComment(line, i+1, c) {
					continue
				}
			}
			if skipBlankLines && blankLinePattern.MatchString(line) {
				continue
			}
			lineCount++
		}
		if jsvalue.GreaterThan(float64(lineCount), limit) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "exceed", Data: map[string]any{
				"name": upperCaseFirst(astutils.GetFunctionNameWithKind(funcNode)), "lineCount": lineCount, "maxLines": limit,
			}})
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":     process,
		"FunctionExpression":      process,
		"ArrowFunctionExpression": process,
	}
}
