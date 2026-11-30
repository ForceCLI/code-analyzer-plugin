package typeutil

import (
	"slices"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// HasTypeFlags is ts-api-utils's isTypeFlagSet: whether a flag is set on
// the type itself (a union's constituents are not looked at).
func HasTypeFlags(t *tsapi.Type, flags tsapi.TypeFlags) bool {
	return t.Flags()&flags != 0
}

// IsObjectType is ts-api-utils's isObjectType.
func IsObjectType(t *tsapi.Type) bool {
	return t.Flags()&tsapi.TypeFlagsObject != 0
}

// IsObjectFlagSet is ts-api-utils's isObjectFlagSet.
func IsObjectFlagSet(t *tsapi.Type, flags tsapi.ObjectFlags) bool {
	return t.ObjectFlags()&flags != 0
}

// TypeConstituents is ts-api-utils's typeConstituents: the types of a
// union or intersection, or the type.
func TypeConstituents(t *tsapi.Type) []*tsapi.Type {
	if t.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
		return t.Types()
	}
	return []*tsapi.Type{t}
}

// GetCallSignaturesOfType is ts-api-utils's getCallSignaturesOfType: the
// signatures of all constituents of a union, and of the one constituent of
// an intersection that has signatures (none when several have).
func GetCallSignaturesOfType(c *tsapi.Checker, t *tsapi.Type) []*tsapi.Signature {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		var signatures []*tsapi.Signature
		for _, sub := range t.Types() {
			signatures = append(signatures, GetCallSignaturesOfType(c, sub)...)
		}
		return signatures
	}
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		var signatures []*tsapi.Signature
		found := false
		for _, sub := range t.Types() {
			sig := GetCallSignaturesOfType(c, sub)
			if len(sig) != 0 {
				if found {
					return nil
				}
				signatures, found = sig, true
			}
		}
		return signatures
	}
	return c.GetCallSignatures(t)
}

// IsTypeNeverType is type-utils's isTypeNeverType.
func IsTypeNeverType(t *tsapi.Type) bool {
	return IsTypeFlagSet(t, tsapi.TypeFlagsNever)
}

// firstTypeArgument is checker.getTypeArguments(type)[0].
func firstTypeArgument(c *tsapi.Checker, t *tsapi.Type) *tsapi.Type {
	if args := c.GetTypeArguments(t); len(args) > 0 {
		return args[0]
	}
	return nil
}

// IsTypeAnyArrayType is type-utils's isTypeAnyArrayType.
func IsTypeAnyArrayType(t *tsapi.Type, c *tsapi.Checker) bool {
	return c.IsArrayType(t) && IsTypeAnyType(firstTypeArgument(c, t))
}

// IsTypeUnknownArrayType is type-utils's isTypeUnknownArrayType.
func IsTypeUnknownArrayType(t *tsapi.Type, c *tsapi.Checker) bool {
	return c.IsArrayType(t) && IsTypeUnknownType(firstTypeArgument(c, t))
}

// IsErrorLike is type-utils's isErrorLike.
func IsErrorLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type) bool {
	return IsBuiltinSymbolLike(program, c, t, "Error")
}

// IsReadonlyErrorLike is type-utils's isReadonlyErrorLike: Readonly<E> of
// an error type E.
func IsReadonlyErrorLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type) bool {
	return isReadonlyTypeLike(program, c, t, func(sub *tsapi.Type) bool {
		argument := AliasTypeArguments(sub)[0]
		return IsErrorLike(program, c, argument) || IsReadonlyErrorLike(program, c, argument)
	})
}

func isReadonlyTypeLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, predicate func(*tsapi.Type) bool) bool {
	return isBuiltinTypeAliasLike(program, c, t, func(sub *tsapi.Type) bool {
		return AliasSymbol(sub).Name == "Readonly" && predicate != nil && predicate(sub)
	})
}

func isBuiltinTypeAliasLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, predicate func(*tsapi.Type) bool) bool {
	return isBuiltinSymbolLikeRecurser(c, t, func(sub *tsapi.Type) int {
		alias := AliasSymbol(sub)
		if alias == nil || len(AliasTypeArguments(sub)) == 0 {
			return 0
		}
		if IsSymbolFromDefaultLibrary(program, alias) && predicate(sub) {
			return 1
		}
		return -1
	})
}

// GetTypeName is type-utils's getTypeName: "string" for string-like types
// (and type parameters constrained to them, and unions and intersections
// of them), otherwise the type as the checker writes it.
func GetTypeName(c *tsapi.Checker, t *tsapi.Type) string {
	if HasTypeFlags(t, tsapi.TypeFlagsStringLike) {
		return "string"
	}
	if HasTypeFlags(t, tsapi.TypeFlagsTypeParameter) {
		if symbol := t.Symbol(); symbol != nil && len(symbol.Declarations) > 0 {
			decl := symbol.Declarations[0]
			if decl.Kind == tsapi.KindTypeParameter {
				if constraint := decl.AsTypeParameterDeclaration().Constraint; constraint != nil {
					return GetTypeName(c, c.GetTypeFromTypeNode(constraint))
				}
			}
		}
	}
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		all := true
		for _, part := range t.Types() {
			if GetTypeName(c, part) != "string" {
				all = false
			}
		}
		if all {
			return "string"
		}
	}
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		some := false
		for _, part := range t.Types() {
			if GetTypeName(c, part) == "string" {
				some = true
			}
		}
		if some {
			return "string"
		}
	}
	return c.TypeToString(t)
}

// IsNumberLike is the plugin's isNumberLike: every constituent of the
// union has a number-like part.
func IsNumberLike(t *tsapi.Type) bool {
	return everyUnionPartHas(t, tsapi.TypeFlagsNumberLike)
}

// IsStringLike is the plugin's isStringLike.
func IsStringLike(t *tsapi.Type) bool {
	return everyUnionPartHas(t, tsapi.TypeFlagsStringLike)
}

func everyUnionPartHas(t *tsapi.Type, flags tsapi.TypeFlags) bool {
	for _, part := range UnionConstituents(t) {
		if !slices.ContainsFunc(IntersectionConstituents(part), func(sub *tsapi.Type) bool { return HasTypeFlags(sub, flags) }) {
			return false
		}
	}
	return true
}

// getBaseTypesForType is the plugin's getBaseTypesForType: the base types
// of a class or interface type, or of the target of a reference to one.
func getBaseTypesForType(c *tsapi.Checker, t *tsapi.Type) []*tsapi.Type {
	if !IsObjectType(t) {
		return nil
	}
	target := t
	if IsTypeReference(t) {
		target = t.Target()
	}
	if !IsObjectFlagSet(target, tsapi.ObjectFlagsInterface|tsapi.ObjectFlagsClass) {
		return nil
	}
	return c.GetBaseTypes(target)
}

// MatchesTypeOrBaseType is the plugin's matchesTypeOrBaseType: whether the
// type or one of its base types, recursively, matches.
func MatchesTypeOrBaseType(c *tsapi.Checker, matcher func(*tsapi.Type) bool, t *tsapi.Type) bool {
	return matchesTypeOrBaseType(c, matcher, t, map[*tsapi.Type]bool{})
}

func matchesTypeOrBaseType(c *tsapi.Checker, matcher func(*tsapi.Type) bool, t *tsapi.Type, seen map[*tsapi.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	if matcher(t) {
		return true
	}
	for _, base := range getBaseTypesForType(c, t) {
		if matchesTypeOrBaseType(c, matcher, base, seen) {
			return true
		}
	}
	return false
}

// GetConstraintInfo is the plugin's getConstraintInfo: the base constraint
// of a type parameter (nil when it has none) and true, or the type and
// false.
func GetConstraintInfo(c *tsapi.Checker, t *tsapi.Type) (constraintType *tsapi.Type, isTypeParameter bool) {
	if IsTypeParameter(t) {
		return c.GetBaseConstraintOfType(t), true
	}
	return t, false
}

// ContainsAllTypesByName is type-utils's containsAllTypesByName: whether
// the type, the target of a type reference, all (with matchAnyInstead,
// some) constituents of a union or intersection, or all (some) of its
// base types have one of the names. any and unknown give !allowAny.
func ContainsAllTypesByName(c *tsapi.Checker, t *tsapi.Type, allowAny bool, allowedNames map[string]bool, matchAnyInstead bool) bool {
	if IsTypeFlagSet(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown) {
		return !allowAny
	}
	if IsTypeReference(t) {
		t = t.Target()
	}
	if symbol := t.Symbol(); symbol != nil && allowedNames[symbol.Name] {
		return true
	}
	predicate := func(part *tsapi.Type) bool {
		return ContainsAllTypesByName(c, part, allowAny, allowedNames, matchAnyInstead)
	}
	var parts []*tsapi.Type
	if t.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
		parts = t.Types()
	} else if IsObjectFlagSet(t, tsapi.ObjectFlagsClassOrInterface) {
		// TypeScript's Type.getBaseTypes gives base types only for a class
		// or interface type.
		parts = c.GetBaseTypes(t)
		if len(parts) == 0 {
			return false
		}
	} else {
		return false
	}
	for _, part := range parts {
		if predicate(part) == matchAnyInstead {
			return matchAnyInstead
		}
	}
	return !matchAnyInstead
}
