package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-reduce-type-parameter", preferReduceTypeParameter) }

// preferReduceTypeParameter ports prefer-reduce-type-parameter.
func preferReduceTypeParameter(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	isArrayType := func(t *tsapi.Type) bool {
		checker := services.Checker()
		for _, unionPart := range tu.UnionConstituents(t) {
			for _, part := range tu.IntersectionConstituents(unionPart) {
				if !checker.IsArrayType(part) && !tsapi.IsTupleType(part) {
					return false
				}
			}
		}
		return true
	}
	return linter.Listeners{
		"CallExpression > MemberExpression.callee": func(n ast.Node) {
			callee := n.(*ast.MemberExpression)
			if !tsutil.IsStaticMemberAccessOfValue(callee, sc, "reduce") {
				return
			}
			call := callee.Parent.(*ast.CallExpression)
			if len(call.Arguments) < 2 {
				return
			}
			secondArg := call.Arguments[1]
			expression, typeAnnotation, ok := assertion(secondArg)
			if !ok {
				return
			}
			initializerType := services.GetTypeAtLocation(expression)
			assertedType := services.GetTypeAtLocation(typeAnnotation)
			if !services.Checker().IsTypeAssignableTo(initializerType, assertedType) {
				return
			}
			calleeObjType := tu.GetConstrainedTypeAtLocation(services, callee.Object)
			if !isArrayType(calleeObjType) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      secondArg,
				MessageID: "preferTypeParameter",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					fixes := []linter.Fix{
						f.RemoveRange(ast.Range{secondArg.GetRange()[0], expression.GetRange()[0]}),
						f.RemoveRange(ast.Range{expression.GetRange()[1], secondArg.GetRange()[1]}),
					}
					if call.TypeArguments == nil {
						fixes = append(fixes, f.InsertTextAfter(callee, "<"+sc.GetText(typeAnnotation)+">"))
					}
					return fixes
				},
			})
		},
	}
}
