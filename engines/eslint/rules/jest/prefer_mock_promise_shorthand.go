package jest

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-mock-promise-shorthand", preferMockPromiseShorthand) }

// preferMockPromiseShorthand ports prefer-mock-promise-shorthand.
func preferMockPromiseShorthand(ctx *linter.RuleContext) linter.Listeners {
	report := func(property ast.Node, isOnce bool, outerArgNode, innerArgNode ast.Node) {
		inner, ok := innerArgNode.(*ast.CallExpression)
		if !ok {
			return
		}
		argName, ok := getNodeName(inner)
		if !ok || (argName != "Promise.resolve" && argName != "Promise.reject") {
			return
		}
		replacement := "mockResolvedValue"
		if strings.HasSuffix(argName, "reject") {
			replacement = "mockRejectedValue"
		}
		replacement = mocksWithOnce(replacement, isOnce)
		ctx.Report(linter.ReportDescriptor{
			Node:      property,
			MessageID: "useMockShorthand",
			Data:      map[string]any{"replacement": replacement},
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				// A call with more than one argument is not fixed: the
				// extra arguments have no place in the shorthand.
				if len(inner.Arguments) > 1 {
					return nil
				}
				value := "undefined"
				if len(inner.Arguments) == 1 {
					value = ctx.SourceCode.GetText(inner.Arguments[0])
				}
				return linter.Fixes(fixer.ReplaceText(property, replacement), fixer.ReplaceText(outerArgNode, value))
			},
		})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok || !isSupportedAccessor(callee.Property, nil) || len(node.Arguments) == 0 {
				return
			}
			mockFnName := getAccessorValue(callee.Property)
			isOnce := strings.HasSuffix(mockFnName, "Once")
			if mockFnName == mocksWithOnce("mockReturnValue", isOnce) {
				report(callee.Property, isOnce, node.Arguments[0], node.Arguments[0])
			} else if mockFnName == mocksWithOnce("mockImplementation", isOnce) {
				arg := node.Arguments[0]
				if !isFunction(arg) || len(functionParams(arg)) != 0 {
					return
				}
				report(callee.Property, isOnce, arg, mocksFindSingleReturnArgumentNode(arg))
			}
		},
	}
}
