package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// linesAroundDirective ports lines-around-directive.
func linesAroundDirective(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	expectLineBefore, expectLineAfter := "always", "always"
	switch config := ctx.Option(0).(type) {
	case string:
		expectLineBefore, expectLineAfter = config, config
	case map[string]any:
		expectLineBefore, _ = config["before"].(string)
		expectLineAfter, _ = config["after"].(string)
	}

	hasNewlineBefore := func(node ast.Node) bool {
		tokenLineBefore := 0
		if before := sc.GetTokenBefore(node, linter.IncludeComments()); before != nil {
			tokenLineBefore = before.Loc.End.Line
		}
		return node.GetLoc().Start.Line-tokenLineBefore >= 2
	}
	getLastTokenOnLine := func(node ast.Node) *linter.Token {
		lastToken := sc.GetLastToken(node)
		secondToLast := sc.GetTokenBefore(lastToken)
		if astutils.IsSemicolonToken(lastToken) && lastToken.Loc.Start.Line > secondToLast.Loc.End.Line {
			return secondToLast
		}
		return lastToken
	}
	hasNewlineAfter := func(node ast.Node) bool {
		lastToken := getLastTokenOnLine(node)
		tokenAfter := sc.GetTokenAfter(lastToken, linter.IncludeComments())
		return tokenAfter.Loc.Start.Line-lastToken.Loc.End.Line >= 2
	}
	reportError := func(node ast.Node, location string, expected bool) {
		messageID := "unexpected"
		if expected {
			messageID = "expected"
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: messageID,
			Data: map[string]any{
				"value":    node.(*ast.ExpressionStatement).Expression.(*ast.Literal).Value,
				"location": location,
			},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				lastToken := getLastTokenOnLine(node)
				if expected {
					if location == "before" {
						return linter.Fixes(f.InsertTextBefore(node, "\n"))
					}
					return linter.Fixes(f.InsertTextAfter(lastToken, "\n"))
				}
				if location == "before" {
					return linter.Fixes(f.RemoveRange(ast.Range{node.GetRange()[0] - 1, node.GetRange()[0]}))
				}
				return linter.Fixes(f.RemoveRange(ast.Range{lastToken.Range[1], lastToken.Range[1] + 1}))
			},
		})
	}
	checkDirectives := func(node ast.Node) {
		directives := astutils.GetDirectivePrologue(node)
		if len(directives) == 0 {
			return
		}
		firstDirective := directives[0]
		leadingComments := sc.GetCommentsBefore(firstDirective)

		// Only check before the first directive when a comment precedes
		// it, or when it is at the top of the file and the option is
		// "never", so that no line is required at the top of a file without
		// comments, as padded-blocks expects.
		if len(leadingComments) > 0 {
			if expectLineBefore == "always" && !hasNewlineBefore(firstDirective) {
				reportError(firstDirective, "before", true)
			}
			if expectLineBefore == "never" && hasNewlineBefore(firstDirective) {
				reportError(firstDirective, "before", false)
			}
		} else if node.Type() == "Program" && expectLineBefore == "never" && hasNewlineBefore(firstDirective) {
			reportError(firstDirective, "before", false)
		}

		lastDirective := directives[len(directives)-1]
		var statements []ast.Node
		if program, ok := node.(*ast.Program); ok {
			statements = program.Body
		} else {
			statements = astutils.FunctionBody(node).(*ast.BlockStatement).Body
		}
		// A directive that is the last statement of its body is not checked
		// after it. Upstream also checks lastDirective.trailingComments,
		// which espree does not set.
		if lastDirective == statements[len(statements)-1] {
			return
		}
		if expectLineAfter == "always" && !hasNewlineAfter(lastDirective) {
			reportError(lastDirective, "after", true)
		}
		if expectLineAfter == "never" && hasNewlineAfter(lastDirective) {
			reportError(lastDirective, "after", false)
		}
	}

	return linter.Listeners{
		"Program":                 checkDirectives,
		"FunctionDeclaration":     checkDirectives,
		"FunctionExpression":      checkDirectives,
		"ArrowFunctionExpression": checkDirectives,
	}
}
