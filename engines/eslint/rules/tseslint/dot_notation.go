package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("dot-notation", dotNotation) }

// dotNotation ports dot-notation: ESLint's dot-notation, which allows the
// bracket notation for private and protected members and for properties
// of an index signature when the options say so.
func dotNotation(ctx *linter.RuleContext) linter.Listeners {
	rules := js.Rules["dot-notation"](ctx)
	services := tu.GetParserServices(ctx)
	options := ctx.ObjectOption(0)
	allowPrivateClassPropertyAccess, _ := options["allowPrivateClassPropertyAccess"].(bool)
	allowProtectedClassPropertyAccess, _ := options["allowProtectedClassPropertyAccess"].(bool)
	allowIndexSignaturePropertyAccess, _ := options["allowIndexSignaturePropertyAccess"].(bool)
	if services.Program.CompilerOptions().NoPropertyAccessFromIndexSignature == tsapi.TSTrue {
		allowIndexSignaturePropertyAccess = true
	}
	base := rules["MemberExpression"].(func(ast.Node))
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if (allowPrivateClassPropertyAccess || allowProtectedClassPropertyAccess || allowIndexSignaturePropertyAccess) && node.Computed {
				checker := services.Checker()
				propertySymbol := services.GetSymbolAtLocation(node.Property)
				if propertySymbol == nil {
					if lit, ok := node.Property.(*ast.Literal); ok {
						if value, ok := lit.Value.(string); ok {
							for _, property := range checker.GetPropertiesOfType(checker.GetNonNullableType(services.GetTypeAtLocation(node.Object))) {
								if property.Name == value {
									propertySymbol = property
									break
								}
							}
						}
					}
				}
				modifierKind := tsapi.KindUnknown
				if propertySymbol != nil && len(propertySymbol.Declarations) > 0 {
					modifierKind = firstModifierKind(propertySymbol.Declarations[0])
				}
				if allowPrivateClassPropertyAccess && modifierKind == tsapi.KindPrivateKeyword ||
					allowProtectedClassPropertyAccess && modifierKind == tsapi.KindProtectedKeyword {
					return
				}
				if propertySymbol == nil && allowIndexSignaturePropertyAccess {
					objectType := checker.GetNonNullableType(services.GetTypeAtLocation(node.Object))
					for _, info := range checker.GetIndexInfosOfType(objectType) {
						if tu.HasTypeFlags(info.KeyType(), tsapi.TypeFlagsStringLike) {
							return
						}
					}
				}
			}
			base(n)
		},
	}
}

// firstModifierKind is the kind of the first modifier of a declaration
// that is not a decorator (typescript-estree's getModifiers), or
// KindUnknown.
func firstModifierKind(declaration *tsapi.Node) tsapi.Kind {
	modifiers := declaration.Modifiers()
	if modifiers == nil {
		return tsapi.KindUnknown
	}
	for _, modifier := range modifiers.Nodes {
		if modifier.Kind != tsapi.KindDecorator {
			return modifier.Kind
		}
	}
	return tsapi.KindUnknown
}
