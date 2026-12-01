package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noReturnAwait ports no-return-await.
func noReturnAwait(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	reportUnnecessaryAwait := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{
			Node:      sc.GetFirstToken(node),
			Loc:       linter.LocOf(node.GetLoc()),
			MessageID: "redundantUseOfAwait",
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "removeAwait",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					tokens := sc.GetFirstTokens(node, linter.Count(2))
					awaitToken, tokenAfterAwait := tokens[0], tokens[1]
					if awaitToken.Loc.Start.Line != tokenAfterAwait.Loc.Start.Line {
						return nil
					}
					startOfAwait, endOfAwait := awaitToken.Range[0], awaitToken.Range[1]
					trimLength := 0
					if sc.Slice(endOfAwait, endOfAwait+1) == " " {
						trimLength = 1
					}
					return linter.Fixes(f.RemoveRange(ast.Range{startOfAwait, endOfAwait + trimLength}))
				},
			}},
		})
	}
	hasErrorHandler := func(node ast.Node) bool {
		ancestor := node
		for !astutils.IsFunction(ancestor) && ancestor.Type() != "Program" {
			if try, ok := ancestor.GetParent().(*ast.TryStatement); ok {
				if ancestor == try.Block || (ancestor == try.Handler && try.Finalizer != nil) {
					return true
				}
			}
			ancestor = ancestor.GetParent()
		}
		return false
	}
	var isInTailCallPosition func(node ast.Node) bool
	isInTailCallPosition = func(node ast.Node) bool {
		switch parent := node.GetParent().(type) {
		case *ast.ArrowFunctionExpression:
			return true
		case *ast.ReturnStatement:
			return !hasErrorHandler(parent)
		case *ast.ConditionalExpression:
			if node == parent.Consequent || node == parent.Alternate {
				return isInTailCallPosition(parent)
			}
		case *ast.LogicalExpression:
			if node == parent.Right {
				return isInTailCallPosition(parent)
			}
		case *ast.SequenceExpression:
			if node == parent.Expressions[len(parent.Expressions)-1] {
				return isInTailCallPosition(parent)
			}
		}
		return false
	}
	return linter.Listeners{
		"AwaitExpression": func(node ast.Node) {
			if isInTailCallPosition(node) && !hasErrorHandler(node) {
				reportUnnecessaryAwait(node)
			}
		},
	}
}
