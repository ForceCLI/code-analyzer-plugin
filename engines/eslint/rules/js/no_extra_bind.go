package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noExtraBind ports no-extra-bind.
func noExtraBind(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type scopeInfo struct {
		isBound, thisFound bool
		upper              *scopeInfo
	}
	var info *scopeInfo
	isSideEffectFree := func(node ast.Node) bool {
		switch node.Type() {
		case "Literal", "Identifier", "ThisExpression", "FunctionExpression":
			return true
		}
		return false
	}
	report := func(node ast.Node) {
		memberNode := node.GetParent().(*ast.MemberExpression)
		callNode := memberNode.GetParent()
		if callNode.Type() == "ChainExpression" {
			callNode = callNode.GetParent()
		}
		call := callNode.(*ast.CallExpression)
		ctx.Report(linter.ReportDescriptor{
			Node:      call,
			Loc:       linter.LocOf(memberNode.Property.GetLoc()),
			MessageID: "unexpected",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if !isSideEffectFree(call.Arguments[0]) {
					return nil
				}
				// Remove ".bind" (or "?.bind") and the arguments of the
				// call, keeping the parentheses around the function.
				notClosingParen := linter.Filter(astutils.Not(astutils.IsClosingParenToken))
				firstStart := sc.GetTokenAfter(memberNode.Object, notClosingParen)
				firstEnd := sc.GetLastToken(memberNode)
				secondStart := sc.GetTokenAfter(memberNode, notClosingParen)
				secondEnd := sc.GetLastToken(call)
				if sc.CommentsExistBetween(firstStart, secondEnd) {
					return nil
				}
				return linter.Fixes(
					f.RemoveRange(ast.Range{firstStart.Range[0], firstEnd.Range[1]}),
					f.RemoveRange(ast.Range{secondStart.Range[0], secondEnd.Range[1]}),
				)
			},
		})
	}
	isCalleeOfBindMethod := func(node ast.Node) bool {
		if !astutils.IsSpecificMemberAccess(node.GetParent(), "", "bind") {
			return false
		}
		bindNode := node.GetParent()
		if bindNode.GetParent().Type() == "ChainExpression" {
			bindNode = bindNode.GetParent()
		}
		call, ok := bindNode.GetParent().(*ast.CallExpression)
		return ok && call.Callee == bindNode && len(call.Arguments) == 1 && call.Arguments[0].Type() != "SpreadElement"
	}
	enterFunction := func(node ast.Node) {
		info = &scopeInfo{isBound: isCalleeOfBindMethod(node), upper: info}
	}
	exitFunction := func(node ast.Node) {
		if info.isBound && !info.thisFound {
			report(node)
		}
		info = info.upper
	}
	return linter.Listeners{
		"ArrowFunctionExpression:exit": func(node ast.Node) {
			if isCalleeOfBindMethod(node) {
				report(node)
			}
		},
		"FunctionDeclaration":      enterFunction,
		"FunctionDeclaration:exit": exitFunction,
		"FunctionExpression":       enterFunction,
		"FunctionExpression:exit":  exitFunction,
		"ThisExpression": func(ast.Node) {
			if info != nil {
				info.thisFound = true
			}
		},
	}
}
