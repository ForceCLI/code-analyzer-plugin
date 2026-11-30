package tseslint

import (
	"reflect"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-enum-comparison", noUnsafeEnumComparison) }

// noUnsafeEnumComparison ports no-unsafe-enum-comparison.
func noUnsafeEnumComparison(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	return linter.Listeners{
		"BinaryExpression[operator=/^[<>!=]?={0,2}$/]": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			leftType := services.GetTypeAtLocation(node.Left)
			rightType := services.GetTypeAtLocation(node.Right)
			if !isMismatchedEnumComparisonTypes(checker, leftType, rightType) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "mismatchedCondition",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "replaceValueWithEnum",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						// Fruit.Apple === 'apple' becomes Fruit.Apple === Fruit.Apple.
						if key, ok := getEnumKeyForLiteral(getEnumLiterals(leftType), astutils.GetStaticValue(node.Right, nil)); ok {
							return linter.Fixes(f.ReplaceText(node.Right, key))
						}
						// 'apple' === Fruit.Apple becomes Fruit.Apple === Fruit.Apple.
						if key, ok := getEnumKeyForLiteral(getEnumLiterals(rightType), astutils.GetStaticValue(node.Left, nil)); ok {
							return linter.Fixes(f.ReplaceText(node.Left, key))
						}
						return nil
					},
				}},
			})
		},
		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			// default
			if node.Test == nil {
				return
			}
			leftType := services.GetTypeAtLocation(node.GetParent().(*ast.SwitchStatement).Discriminant)
			rightType := services.GetTypeAtLocation(node.Test)
			if isMismatchedEnumComparisonTypes(checker, leftType, rightType) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "mismatchedCase"})
			}
		},
	}
}

// getBaseEnumType is the enum type of an enum member's type, or the type.
func getBaseEnumType(c *tsapi.Checker, t *tsapi.Type) *tsapi.Type {
	symbol := t.Symbol()
	if symbol == nil || symbol.Flags&tsapi.SymbolFlagsEnumMember == 0 {
		return t
	}
	return c.GetTypeAtLocation(symbol.ValueDeclaration.Parent)
}

// getEnumLiterals is the constituents of a type that are enum literals.
func getEnumLiterals(t *tsapi.Type) []*tsapi.Type {
	var literals []*tsapi.Type
	for _, sub := range tu.UnionConstituents(t) {
		if tu.IsTypeFlagSet(sub, tsapi.TypeFlagsEnumLiteral) {
			literals = append(literals, sub)
		}
	}
	return literals
}

// getEnumTypes is the enum types of the enum literals of a type.
func getEnumTypes(c *tsapi.Checker, t *tsapi.Type) []*tsapi.Type {
	var types []*tsapi.Type
	for _, literal := range getEnumLiterals(t) {
		types = append(types, getBaseEnumType(c, literal))
	}
	return types
}

// isMismatchedEnumComparisonTypes reports whether an enum value is
// compared with a value of the same primitive kind that is not of the
// enum.
func isMismatchedEnumComparisonTypes(c *tsapi.Checker, leftType, rightType *tsapi.Type) bool {
	leftEnumTypes := getEnumTypes(c, leftType)
	rightEnumTypes := getEnumTypes(c, rightType)
	// 1 === 2 does not involve enums.
	if len(leftEnumTypes) == 0 && len(rightEnumTypes) == 0 {
		return false
	}
	// Fruit.Apple === Fruit.Banana shares an enum type.
	for _, left := range leftEnumTypes {
		if slices.Contains(rightEnumTypes, left) {
			return false
		}
	}
	// A type on both sides is safe: with fruit: Fruit.Apple | 0,
	// fruit === 0.
	leftTypeParts := tu.UnionConstituents(leftType)
	rightTypeParts := tu.UnionConstituents(rightType)
	for _, left := range leftTypeParts {
		if slices.Contains(rightTypeParts, left) {
			return false
		}
	}
	return typeViolates(leftTypeParts, rightType) || typeViolates(rightTypeParts, leftType)
}

// typeViolates reports whether rightType is compared unsafely with one of
// the enum types of leftTypeParts.
func typeViolates(leftTypeParts []*tsapi.Type, rightType *tsapi.Type) bool {
	hasNumber, hasString := false, false
	for _, part := range leftTypeParts {
		if !tu.HasTypeFlags(part, tsapi.TypeFlagsEnumLike) {
			continue
		}
		if tu.HasTypeFlags(part, tsapi.TypeFlagsNumberLiteral) {
			hasNumber = true
		} else {
			hasString = true
		}
	}
	return (hasNumber && tu.IsNumberLike(rightType)) || (hasString && tu.IsStringLike(rightType))
}

// getEnumKeyForLiteral is the expression of the member of one of the enum
// literals whose value is the static value (Fruit.Apple for 'apple').
func getEnumKeyForLiteral(enumLiterals []*tsapi.Type, value *astutils.StaticValue) (string, bool) {
	var literal any
	if value != nil {
		literal = value.Value
	}
	for _, enumLiteral := range enumLiterals {
		if enumLiteral.Flags()&(tsapi.TypeFlagsStringLiteral|tsapi.TypeFlagsNumberLiteral) == 0 || !enumValueEquals(enumLiteral.AsLiteralType().Value(), literal) {
			continue
		}
		memberDeclaration := enumLiteral.Symbol().ValueDeclaration
		enumName := memberDeclaration.Parent.Name().Text()
		memberName := memberDeclaration.Name()
		switch memberName.Kind {
		case tsapi.KindIdentifier:
			return enumName + "." + memberName.Text(), true
		case tsapi.KindStringLiteral:
			return enumName + "['" + strings.ReplaceAll(memberName.Text(), "'", "\\'") + "']", true
		case tsapi.KindComputedPropertyName:
			return enumName + "[" + tsapi.NodeText(memberName.Expression()) + "]", true
		}
	}
	return "", false
}

// enumValueEquals is === of an enum literal type's value (a string or a
// number) and a static value.
func enumValueEquals(enumValue, value any) bool {
	if enumValue == nil || value == nil {
		return false
	}
	if s, ok := enumValue.(string); ok {
		v, ok := value.(string)
		return ok && s == v
	}
	n, ok := value.(float64)
	if !ok {
		return false
	}
	v := reflect.ValueOf(enumValue)
	return v.CanFloat() && v.Float() == n
}
