package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isPromiseExecutor(node ast.Node, sc *linter.SourceCode) bool {
	parent, ok := node.GetParent().(*ast.NewExpression)
	return ok && len(parent.Arguments) > 0 && parent.Arguments[0] == node &&
		astutils.IsSpecificID(parent.Callee, "Promise") && sc.IsGlobalReference(parent.Callee)
}

// noPromiseExecutorReturn ports no-promise-executor-return.
func noPromiseExecutorReturn(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	allowVoid, _ := ctx.ObjectOption(0)["allowVoid"].(bool)
	type funcInfo struct {
		upper       *funcInfo
		shouldCheck bool
	}
	var info *funcInfo
	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) {
			info = &funcInfo{
				upper:       info,
				shouldCheck: (node.Type() == "ArrowFunctionExpression" || node.Type() == "FunctionExpression") && isPromiseExecutor(node, sc),
			}
			arrow, ok := node.(*ast.ArrowFunctionExpression)
			if !info.shouldCheck || !ok || !arrow.Expression || (allowVoid && isVoidExpression(arrow.Body)) {
				return
			}
			var suggest []linter.SuggestionDescriptor
			if allowVoid {
				suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "prependVoid", Fix: voidPrependFixer(sc, arrow.Body)})
			}
			if fn, ok := arrow.Body.(*ast.FunctionExpression); !ok || fn.ID != nil {
				suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "wrapBraces", Fix: curlyWrapFixer(sc, arrow)})
			}
			ctx.Report(linter.ReportDescriptor{Node: arrow.Body, MessageID: "returnsValue", Suggest: suggest})
		},
		"onCodePathEnd": func() { info = info.upper },
		"ReturnStatement": func(n ast.Node) {
			node := n.(*ast.ReturnStatement)
			if !info.shouldCheck || node.Argument == nil {
				return
			}
			if !allowVoid {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "returnsValue"})
				return
			}
			if isVoidExpression(node.Argument) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "returnsValue", Suggest: []linter.SuggestionDescriptor{
				{MessageID: "prependVoid", Fix: voidPrependFixer(sc, node.Argument)},
			}})
		},
	}
}
