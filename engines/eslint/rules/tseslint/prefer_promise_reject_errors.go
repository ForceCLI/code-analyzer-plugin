package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-promise-reject-errors", preferPromiseRejectErrors) }

type preferPromiseRejectErrorsOptions struct {
	Allow                []any `json:"allow"`
	AllowEmptyReject     bool  `json:"allowEmptyReject"`
	AllowThrowingAny     bool  `json:"allowThrowingAny"`
	AllowThrowingUnknown bool  `json:"allowThrowingUnknown"`
}

// preferPromiseRejectErrors ports prefer-promise-reject-errors.
func preferPromiseRejectErrors(ctx *linter.RuleContext) linter.Listeners {
	var options preferPromiseRejectErrorsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	program := services.Program
	checker := services.Checker()
	sc := ctx.SourceCode
	allow := tu.ParseSpecifiers(options.Allow)

	checkRejectCall := func(callExpression *ast.CallExpression) {
		if len(callExpression.Arguments) > 0 {
			t := services.GetTypeAtLocation(callExpression.Arguments[0])
			if tu.TypeMatchesSomeSpecifier(program, services.Checker(), t, allow) {
				return
			}
			if options.AllowThrowingAny && tu.IsTypeAnyType(t) {
				return
			}
			if options.AllowThrowingUnknown && tu.IsTypeUnknownType(t) {
				return
			}
			if tu.IsErrorLike(program, checker, t) || tu.IsReadonlyErrorLike(program, checker, t) {
				return
			}
		} else if options.AllowEmptyReject {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: callExpression, MessageID: "rejectAnError"})
	}
	typeAtLocationIsLikePromise := func(node ast.Node) bool {
		t := services.GetTypeAtLocation(node)
		return tu.IsPromiseConstructorLike(program, checker, t) || tu.IsPromiseLike(program, checker, t)
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression)
			if !ok {
				return
			}
			if !tsutil.IsStaticMemberAccessOfValue(callee, sc, "reject") || !typeAtLocationIsLikePromise(callee.Object) {
				return
			}
			checkRejectCall(node)
		},
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			callee := astutils.SkipChainExpression(node.Callee)
			if !tu.IsPromiseConstructorLike(program, checker, services.GetTypeAtLocation(callee)) {
				return
			}
			if len(node.Arguments) == 0 || !tsutil.IsFunction(node.Arguments[0]) {
				return
			}
			executor := node.Arguments[0]
			var params []ast.Node
			switch f := executor.(type) {
			case *ast.ArrowFunctionExpression:
				params = f.Params
			case *ast.FunctionExpression:
				params = f.Params
			case *ast.FunctionDeclaration:
				params = f.Params
			}
			if len(params) < 2 {
				return
			}
			rejectParamNode, ok := params[1].(*ast.Identifier)
			if !ok {
				return
			}
			for _, variable := range sc.GetDeclaredVariables(executor) {
				declares := false
				for _, id := range variable.Identifiers {
					if id == rejectParamNode {
						declares = true
					}
				}
				if !declares {
					continue
				}
				for _, ref := range variable.References {
					call, ok := ref.Identifier.GetParent().(*ast.CallExpression)
					if !ok || call.Callee != ref.Identifier {
						continue
					}
					checkRejectCall(call)
				}
				break
			}
		},
	}
}
