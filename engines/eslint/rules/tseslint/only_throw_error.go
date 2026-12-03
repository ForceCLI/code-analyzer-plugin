package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("only-throw-error", onlyThrowError) }

type onlyThrowErrorOptions struct {
	Allow                []any `json:"allow"`
	AllowRethrowing      bool  `json:"allowRethrowing"`
	AllowThrowingAny     bool  `json:"allowThrowingAny"`
	AllowThrowingUnknown bool  `json:"allowThrowingUnknown"`
}

// onlyThrowError ports only-throw-error.
func onlyThrowError(ctx *linter.RuleContext) linter.Listeners {
	var options onlyThrowErrorOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	sc := ctx.SourceCode
	allow := tu.ParseSpecifiers(options.Allow)

	isRethrownError := func(node ast.Node) bool {
		id, ok := node.(*ast.Identifier)
		if !ok {
			return false
		}
		// Upstream throws for a name that no scope declares (nullThrows);
		// such a name is not a caught value.
		variable := astutils.FindVariableOfNode(sc.GetScope(node), id)
		if variable == nil {
			return false
		}
		variableDefinitions := 0
		for _, def := range variable.Defs {
			if def.IsVariableDefinition() {
				variableDefinitions++
			}
		}
		if variableDefinitions != 1 {
			return false
		}
		def := variable.Defs[0]
		// try { ... } catch (x) { throw x; }
		if def.Node.Type() == "CatchClause" {
			return true
		}
		// promise.catch(x => { throw x; })
		// promise.then(onFulfilled, x => { throw x; })
		arrow, ok := def.Node.(*ast.ArrowFunctionExpression)
		if !ok || len(arrow.Params) == 0 || arrow.Params[0] != def.Name {
			return false
		}
		call, ok := arrow.GetParent().(*ast.CallExpression)
		if !ok {
			return false
		}
		parsed := parsePromiseMethodCall(call, sc, "catch")
		if parsed == nil {
			parsed = parsePromiseMethodCall(call, sc, "then")
		}
		if parsed == nil || parsed.onRejected != def.Node {
			return false
		}
		// The object must be a promise.
		return tu.IsThenableType(checker, services.ESTreeNodeToTSNode(parsed.object), nil)
	}

	checkThrowArgument := func(node ast.Node) {
		if options.AllowRethrowing && isRethrownError(node) {
			return
		}
		t := services.GetTypeAtLocation(node)
		if tu.TypeMatchesSomeSpecifier(services.Program, services.Checker(), t, allow) {
			return
		}
		if tu.HasTypeFlags(t, tsapi.TypeFlagsUndefined) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "undef"})
			return
		}
		if options.AllowThrowingAny && tu.IsTypeAnyType(t) {
			return
		}
		if options.AllowThrowingUnknown && tu.IsTypeUnknownType(t) {
			return
		}
		if tu.IsErrorLike(services.Program, checker, t) {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "object"})
	}
	return linter.Listeners{
		"ThrowStatement": func(n ast.Node) {
			checkThrowArgument(n.(*ast.ThrowStatement).Argument)
		},
	}
}
