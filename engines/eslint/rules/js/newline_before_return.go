package js

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// newlineBeforeReturn ports newline-before-return.
func newlineBeforeReturn(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode

	isPrecededByTokens := func(node ast.Node, testTokens ...string) bool {
		return slices.Contains(testTokens, sc.GetTokenBefore(node).Value)
	}
	// isFirstNode reports whether node is the first statement of its
	// parent's body, or follows the head of its parent statement.
	isFirstNode := func(node ast.Node) bool {
		parent := node.GetParent()
		switch p := parent.(type) {
		case *ast.Program:
			return len(p.Body) > 0 && p.Body[0] == node
		case *ast.BlockStatement:
			return len(p.Body) > 0 && p.Body[0] == node
		case *ast.StaticBlock:
			return len(p.Body) > 0 && p.Body[0] == node
		case *ast.ForStatement:
			return p.Body == node
		case *ast.ForInStatement:
			return p.Body == node
		case *ast.ForOfStatement:
			return p.Body == node
		case *ast.WhileStatement:
			return p.Body == node
		case *ast.DoWhileStatement:
			return p.Body == node
		case *ast.LabeledStatement:
			return p.Body == node
		case *ast.WithStatement:
			return p.Body == node
		case *ast.IfStatement:
			return isPrecededByTokens(node, "else", ")")
		case *ast.SwitchCase:
			return isPrecededByTokens(node, ":")
		}
		return isPrecededByTokens(node, ")")
	}
	calcCommentLines := func(node ast.Node, lineNumTokenBefore int) int {
		numLinesComments := 0
		for _, comment := range sc.GetCommentsBefore(node) {
			numLinesComments++
			if comment.Type == "Block" {
				numLinesComments += comment.Loc.End.Line - comment.Loc.Start.Line
			}
			if comment.Loc.Start.Line == lineNumTokenBefore {
				numLinesComments--
			}
			if comment.Loc.End.Line == node.GetLoc().Start.Line {
				numLinesComments--
			}
		}
		return numLinesComments
	}
	hasNewlineBefore := func(node ast.Node) bool {
		lineNumTokenBefore := 0 // a global return at the start of a script
		if before := sc.GetTokenBefore(node); before != nil {
			lineNumTokenBefore = before.Loc.End.Line
		}
		commentLines := calcCommentLines(node, lineNumTokenBefore)
		return node.GetLoc().Start.Line-lineNumTokenBefore-commentLines > 1
	}
	// canFix reports whether a blank line can be inserted before node
	// without moving comments: there are no comments before it, or the
	// last one is on the line of the token before it and not on the line
	// of node.
	canFix := func(node ast.Node) bool {
		leadingComments := sc.GetCommentsBefore(node)
		if len(leadingComments) == 0 {
			return true
		}
		last := leadingComments[len(leadingComments)-1]
		tokenBefore := sc.GetTokenBefore(node)
		return last.Loc.End.Line == tokenBefore.Loc.End.Line && last.Loc.End.Line != node.GetLoc().Start.Line
	}

	return linter.Listeners{
		"ReturnStatement": func(node ast.Node) {
			if isFirstNode(node) || hasNewlineBefore(node) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "expected",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if !canFix(node) {
						return nil
					}
					tokenBefore := sc.GetTokenBefore(node)
					newlines := "\n"
					if node.GetLoc().Start.Line == tokenBefore.Loc.End.Line {
						newlines = "\n\n"
					}
					return linter.Fixes(f.InsertTextBefore(node, newlines))
				},
			})
		},
	}
}
