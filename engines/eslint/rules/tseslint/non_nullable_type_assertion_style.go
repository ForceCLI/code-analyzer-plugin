package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("non-nullable-type-assertion-style", nonNullableTypeAssertionStyle) }

// nonNullableTypeAssertionStyle ports non-nullable-type-assertion-style.
func nonNullableTypeAssertionStyle(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	getTypesIfNotLoose := func(node ast.Node) []*tsapi.Type {
		t := services.GetTypeAtLocation(node)
		if tu.HasTypeFlags(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown) {
			return nil
		}
		return tu.UnionConstituents(t)
	}
	var couldBeNullish func(t *tsapi.Type) bool
	couldBeNullish = func(t *tsapi.Type) bool {
		if tu.HasTypeFlags(t, tsapi.TypeFlagsTypeParameter) {
			constraint := services.Checker().GetBaseConstraintOfType(t)
			return constraint == nil || couldBeNullish(constraint)
		}
		if t.Flags()&tsapi.TypeFlagsUnion != 0 {
			return slices.ContainsFunc(t.Types(), couldBeNullish)
		}
		return tu.HasTypeFlags(t, tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined)
	}
	sameTypeWithoutNullish := func(assertedTypes, originalTypes []*tsapi.Type) bool {
		var nonNullishOriginalTypes []*tsapi.Type
		for _, t := range originalTypes {
			if !tu.HasTypeFlags(t, tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined) {
				nonNullishOriginalTypes = append(nonNullishOriginalTypes, t)
			}
		}
		if len(nonNullishOriginalTypes) == len(originalTypes) {
			return false
		}
		for _, assertedType := range assertedTypes {
			if couldBeNullish(assertedType) || !slices.Contains(nonNullishOriginalTypes, assertedType) {
				return false
			}
		}
		for _, originalType := range nonNullishOriginalTypes {
			if !slices.Contains(assertedTypes, originalType) {
				return false
			}
		}
		return true
	}
	check := func(node, expression, typeAnnotation ast.Node) {
		if ref, ok := typeAnnotation.(*ast.TSTypeReference); ok {
			if id, ok := ref.TypeName.(*ast.Identifier); ok && id.Name == "const" {
				return
			}
		}
		originalTypes := getTypesIfNotLoose(expression)
		if originalTypes == nil {
			return
		}
		assertedTypes := getTypesIfNotLoose(typeAnnotation)
		if assertedTypes == nil {
			return
		}
		if !sameTypeWithoutNullish(assertedTypes, originalTypes) {
			return
		}
		expressionSourceCode := sc.GetText(expression)
		higherPrecedenceThanUnary := tsutil.GetOperatorPrecedence(services.ESTreeNodeToTSNode(expression).Kind, tsapi.KindUnknown, false) > tsutil.PrecedenceUnary
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "preferNonNullAssertion",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if higherPrecedenceThanUnary {
					return linter.Fixes(f.ReplaceText(node, expressionSourceCode+"!"))
				}
				return linter.Fixes(f.ReplaceText(node, "("+expressionSourceCode+")!"))
			},
		})
	}
	return linter.Listeners{
		"TSAsExpression, TSTypeAssertion": func(n ast.Node) {
			expression, typeAnnotation, _ := assertion(n)
			check(n, expression, typeAnnotation)
		},
	}
}
