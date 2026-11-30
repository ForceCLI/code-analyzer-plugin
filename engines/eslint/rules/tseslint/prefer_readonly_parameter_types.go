package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-readonly-parameter-types", preferReadonlyParameterTypes) }

type preferReadonlyParameterTypesOptions struct {
	Allow                    []any `json:"allow"`
	CheckParameterProperties bool  `json:"checkParameterProperties"`
	IgnoreInferredTypes      bool  `json:"ignoreInferredTypes"`
	TreatMethodsAsReadonly   bool  `json:"treatMethodsAsReadonly"`
}

// preferReadonlyParameterTypes ports prefer-readonly-parameter-types.
func preferReadonlyParameterTypes(ctx *linter.RuleContext) linter.Listeners {
	var options preferReadonlyParameterTypesOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	readonlyness := tu.ReadonlynessOptions{Allow: tu.ParseSpecifiers(options.Allow), TreatMethodsAsReadonly: options.TreatMethodsAsReadonly}

	getParameterType := func(param ast.Node) *tsapi.Type {
		if annotation, ok := paramTypeAnnotation(param).(*ast.TSTypeAnnotation); ok && annotation.TypeAnnotation != nil {
			// The type of the annotation keeps its alias symbol.
			return services.GetTypeFromTypeNode(annotation.TypeAnnotation)
		}
		return services.GetTypeAtLocation(param)
	}
	return linter.Listeners{
		"ArrowFunctionExpression, FunctionDeclaration, FunctionExpression, TSCallSignatureDeclaration, TSConstructSignatureDeclaration, TSDeclareFunction, TSEmptyBodyFunctionExpression, TSFunctionType, TSMethodSignature": func(node ast.Node) {
			for _, param := range signatureParams(node) {
				property, isProperty := param.(*ast.TSParameterProperty)
				if !options.CheckParameterProperties && isProperty {
					continue
				}
				actualParam := param
				if isProperty {
					actualParam = property.Parameter
				}
				if options.IgnoreInferredTypes && paramTypeAnnotation(actualParam) == nil {
					continue
				}
				t := getParameterType(actualParam)
				checker := services.Checker()
				if !tu.IsTypeReadonly(services.Program, checker, t, readonlyness) && !tu.IsTypeBrandedLiteralLike(checker, t) {
					ctx.Report(linter.ReportDescriptor{Node: actualParam, MessageID: "shouldBeReadonly"})
				}
			}
		},
	}
}

// paramTypeAnnotation returns the typeAnnotation of a parameter node, or
// nil.
func paramTypeAnnotation(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.TypeAnnotation
	case *ast.ArrayPattern:
		return n.TypeAnnotation
	case *ast.ObjectPattern:
		return n.TypeAnnotation
	case *ast.RestElement:
		return n.TypeAnnotation
	case *ast.AssignmentPattern:
		return n.TypeAnnotation
	}
	return nil
}
