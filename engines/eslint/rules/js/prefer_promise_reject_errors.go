package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// preferPromiseRejectErrors ports prefer-promise-reject-errors.
func preferPromiseRejectErrors(ctx *linter.RuleContext) linter.Listeners {
	allowEmptyReject, _ := ctx.ObjectOption(0)["allowEmptyReject"].(bool)
	sc := ctx.SourceCode
	checkRejectCall := func(call *ast.CallExpression) {
		if len(call.Arguments) == 0 && allowEmptyReject {
			return
		}
		if len(call.Arguments) == 0 || !astutils.CouldBeError(call.Arguments[0]) || astutils.IsSpecificID(call.Arguments[0], "undefined") {
			ctx.Report(linter.ReportDescriptor{Node: call, MessageID: "rejectAnError"})
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if astutils.IsSpecificMemberAccess(node.Callee, "Promise", "reject") {
				checkRejectCall(node)
			}
		},
		// The reject parameter of a Promise executor.
		"NewExpression:exit": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			if !astutils.IsSpecificID(node.Callee, "Promise") || len(node.Arguments) == 0 || !astutils.IsFunction(node.Arguments[0]) {
				return
			}
			params := astutils.FunctionParams(node.Arguments[0])
			if len(params) <= 1 {
				return
			}
			rejectParam, ok := params[1].(*ast.Identifier)
			if !ok {
				return
			}
			for _, variable := range sc.GetDeclaredVariables(node.Arguments[0]) {
				if variable.Name != rejectParam.Name {
					continue
				}
				for _, ref := range variable.References {
					if !ref.IsRead() {
						continue
					}
					if call, ok := ref.Identifier.GetParent().(*ast.CallExpression); ok && call.Callee == ref.Identifier {
						checkRejectCall(call)
					}
				}
				break
			}
		},
	}
}
