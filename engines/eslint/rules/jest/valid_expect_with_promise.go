package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("valid-expect-with-promise", validExpectWithPromise) }

// validExpectWithPromise ports valid-expect-with-promise, which requires
// type information.
func validExpectWithPromise(ctx *linter.RuleContext) linter.Listeners {
	checkThenables, _ := ctx.ObjectOption(0)["checkThenables"].(bool)
	services := tu.GetParserServices(ctx)
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			head, ok := call.head.node.GetParent().(*ast.CallExpression)
			if !ok {
				return
			}
			// Without an argument upstream gets TypeScript's error type,
			// which is neither a promise nor a thenable.
			isPromiseLike := false
			if len(head.Arguments) > 0 {
				argument := head.Arguments[0]
				argumentType := services.GetTypeAtLocation(argument)
				checker := services.Checker()
				isPromiseLike = tu.IsBuiltinSymbolLike(services.Program, checker, argumentType, "Promise") ||
					checkThenables && typedIsThenableType(checker, services.ESTreeNodeToTSNode(argument), argumentType)
			}
			var promiseModifier ast.Node
			for _, modifier := range call.modifiers {
				if getAccessorValue(modifier) != "not" {
					promiseModifier = modifier
					break
				}
			}
			if isPromiseLike && promiseModifier == nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "poorlyExpectedPromise"})
				return
			}
			if !isPromiseLike && promiseModifier != nil {
				ctx.Report(linter.ReportDescriptor{Node: promiseModifier, MessageID: "unneededRejectResolve", Data: map[string]any{"modifier": getAccessorValue(promiseModifier)}})
			}
		},
	}
}
