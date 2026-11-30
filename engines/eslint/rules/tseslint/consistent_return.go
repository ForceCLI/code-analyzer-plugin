package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-return", consistentReturn) }

// consistentReturn ports consistent-return: ESLint's consistent-return,
// where a `return;` in a function whose return type is void (or, for an
// async function, a promise of void) is allowed, and with
// treatUndefinedAsUnspecified a returned value whose type is undefined
// counts as no value.
func consistentReturn(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	rules := js.Rules["consistent-return"](ctx)
	treatUndefinedAsUnspecified, _ := ctx.ObjectOption(0)["treatUndefinedAsUnspecified"].(bool)
	var functions []ast.Node

	var isPromiseVoid func(node *tsapi.Node, t *tsapi.Type) bool
	isPromiseVoid = func(node *tsapi.Node, t *tsapi.Type) bool {
		checker := services.Checker()
		if !tu.IsThenableType(checker, node, t) || !tu.IsTypeReference(t) {
			return false
		}
		arguments := checker.GetTypeArguments(t)
		if len(arguments) == 0 {
			return false
		}
		if tu.IsTypeFlagSet(arguments[0], tsapi.TypeFlagsVoid) {
			return true
		}
		return isPromiseVoid(node, arguments[0])
	}
	isReturnVoidOrThenableVoid := func(node ast.Node) bool {
		checker := services.Checker()
		tsNode := services.ESTreeNodeToTSNode(node)
		async, _ := astutils.FunctionFlags(node)
		for _, signature := range checker.GetCallSignatures(services.GetTypeAtLocation(node)) {
			returnType := checker.GetReturnTypeOfSignature(signature)
			if async && isPromiseVoid(tsNode, returnType) || !async && tu.IsTypeFlagSet(returnType, tsapi.TypeFlagsVoid) {
				return true
			}
		}
		return false
	}

	listeners := linter.Listeners{}
	for k, v := range rules {
		listeners[k] = v
	}
	enterFunction := func(n ast.Node) { functions = append(functions, n) }
	for _, kind := range []string{"ArrowFunctionExpression", "FunctionDeclaration", "FunctionExpression"} {
		listeners[kind] = enterFunction
		baseExit := rules[kind+":exit"].(func(ast.Node))
		listeners[kind+":exit"] = func(n ast.Node) {
			functions = functions[:len(functions)-1]
			baseExit(n)
		}
	}
	baseReturn := rules["ReturnStatement"].(func(ast.Node))
	listeners["ReturnStatement"] = func(n ast.Node) {
		node := n.(*ast.ReturnStatement)
		if node.Argument == nil && len(functions) > 0 && isReturnVoidOrThenableVoid(functions[len(functions)-1]) {
			return
		}
		if treatUndefinedAsUnspecified && node.Argument != nil {
			if services.GetTypeAtLocation(node.Argument).Flags() == tsapi.TypeFlagsUndefined {
				withoutArgument := *node
				withoutArgument.Argument = nil
				baseReturn(&withoutArgument)
				return
			}
		}
		baseReturn(n)
	}
	return listeners
}
