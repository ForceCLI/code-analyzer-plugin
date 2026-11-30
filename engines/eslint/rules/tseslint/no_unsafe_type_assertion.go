package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-type-assertion", noUnsafeTypeAssertion) }

// noUnsafeTypeAssertion ports no-unsafe-type-assertion.
func noUnsafeTypeAssertion(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	getAnyTypeName := func(t *tsapi.Type) string {
		if tu.IsIntrinsicErrorType(t) {
			return "error typed"
		}
		return "`any`"
	}
	report := func(node ast.Node, messageID, typeName string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"type": typeName}})
	}
	checkExpression := func(node, expression, typeAnnotation ast.Node) {
		expressionType := services.GetTypeAtLocation(expression)
		assertedType := services.GetTypeAtLocation(typeAnnotation)
		if expressionType == assertedType {
			return
		}
		// unknown asserted to any.
		if tu.IsTypeAnyType(assertedType) && tu.IsTypeUnknownType(expressionType) {
			report(node, "unsafeToAnyTypeAssertion", "`any`")
			return
		}
		if unsafe := tu.IsUnsafeAssignment(expressionType, assertedType, checker, expression); unsafe != nil {
			report(node, "unsafeOfAnyTypeAssertion", getAnyTypeName(unsafe.Sender))
			return
		}
		if unsafe := tu.IsUnsafeAssignment(assertedType, expressionType, checker, typeAnnotation); unsafe != nil {
			report(node, "unsafeToAnyTypeAssertion", getAnyTypeName(unsafe.Sender))
			return
		}
		// An object literal's type is widened, so that the assignability
		// check does not reject excess properties.
		expressionWidenedType := expressionType
		if tu.IsObjectType(expressionType) && tu.IsObjectFlagSet(expressionType, tsapi.ObjectFlagsObjectLiteral) {
			expressionWidenedType = checker.GetWidenedType(expressionType)
		}
		if checker.IsTypeAssignableTo(expressionWidenedType, assertedType) {
			return
		}
		if tu.IsTypeParameter(assertedType) {
			constraint := checker.GetBaseConstraintOfType(assertedType)
			if constraint == nil {
				report(node, "unsafeToUnconstrainedTypeAssertion", checker.TypeToString(assertedType))
				return
			}
			if checker.IsTypeAssignableTo(expressionWidenedType, constraint) {
				report(node, "unsafeTypeAssertionAssignableToConstraint", checker.TypeToString(assertedType))
				return
			}
		}
		report(node, "unsafeTypeAssertion", checker.TypeToString(assertedType))
	}
	return linter.Listeners{
		"TSAsExpression, TSTypeAssertion": func(n ast.Node) {
			switch node := n.(type) {
			case *ast.TSAsExpression:
				checkExpression(node, node.Expression, node.TypeAnnotation)
			case *ast.TSTypeAssertion:
				checkExpression(node, node.Expression, node.TypeAnnotation)
			}
		},
	}
}
