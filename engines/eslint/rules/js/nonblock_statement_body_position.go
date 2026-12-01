package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// nonblockStatementBodyPosition ports nonblock-statement-body-position.
func nonblockStatementBodyPosition(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	getOption := func(keywordName string) string {
		if overrides, ok := ctx.ObjectOption(1)["overrides"].(map[string]any); ok {
			if s, ok := overrides[keywordName].(string); ok && s != "" {
				return s
			}
		}
		if s, ok := ctx.Option(0).(string); ok && s != "" {
			return s
		}
		return "beside"
	}
	validateStatement := func(node ast.Node, keywordName string) {
		option := getOption(keywordName)
		if _, ok := node.(*ast.BlockStatement); ok || option == "any" {
			return
		}
		tokenBefore := sc.GetTokenBefore(node)
		sameLine := tokenBefore.Loc.End.Line == node.GetLoc().Start.Line
		if sameLine && option == "below" {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "expectLinebreak",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(node, "\n"))
				},
			})
		} else if !sameLine && option == "beside" {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "expectNoLinebreak",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// Only whitespace and comments separate the two, so the
					// text between them is blank unless it holds a comment.
					if sc.CommentsExistBetween(tokenBefore, node) {
						return nil
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[1], node.GetRange()[0]}, " "))
				},
			})
		}
	}
	return linter.Listeners{
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			validateStatement(node.Consequent, "if")
			// else if is not checked.
			if node.Alternate != nil {
				if _, ok := node.Alternate.(*ast.IfStatement); !ok {
					validateStatement(node.Alternate, "else")
				}
			}
		},
		"WhileStatement":   func(n ast.Node) { validateStatement(n.(*ast.WhileStatement).Body, "while") },
		"DoWhileStatement": func(n ast.Node) { validateStatement(n.(*ast.DoWhileStatement).Body, "do") },
		"ForStatement":     func(n ast.Node) { validateStatement(n.(*ast.ForStatement).Body, "for") },
		"ForInStatement":   func(n ast.Node) { validateStatement(n.(*ast.ForInStatement).Body, "for") },
		"ForOfStatement":   func(n ast.Node) { validateStatement(n.(*ast.ForOfStatement).Body, "for") },
	}
}
