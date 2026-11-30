package typeutil

import "github.com/microsoft/typescript-go/pkg/tsapi"

// IsFunctionScopeBoundary is ts-api-utils's isFunctionScopeBoundary.
func IsFunctionScopeBoundary(node *tsapi.Node) bool {
	switch node.Kind {
	case tsapi.KindArrowFunction, tsapi.KindCallSignature, tsapi.KindClassDeclaration, tsapi.KindClassExpression,
		tsapi.KindConstructor, tsapi.KindConstructorType, tsapi.KindConstructSignature, tsapi.KindEnumDeclaration,
		tsapi.KindFunctionDeclaration, tsapi.KindFunctionExpression, tsapi.KindFunctionType, tsapi.KindGetAccessor,
		tsapi.KindMethodDeclaration, tsapi.KindMethodSignature, tsapi.KindModuleDeclaration, tsapi.KindSetAccessor:
		return true
	case tsapi.KindSourceFile:
		return node.AsSourceFile().ExternalModuleIndicator != nil
	}
	return false
}

// IsAssignmentKind is ts-api-utils's isAssignmentKind: the kind of an
// assignment operator token.
func IsAssignmentKind(kind tsapi.Kind) bool {
	return kind >= tsapi.KindFirstAssignment && kind <= tsapi.KindLastAssignment
}

// TypeIsOrHasBaseType is type-utils's typeIsOrHasBaseType: whether the
// type or one of its direct base types has the name of the symbol of
// parentType.
func TypeIsOrHasBaseType(c *tsapi.Checker, t, parentType *tsapi.Type) bool {
	parentSymbol := parentType.Symbol()
	if t.Symbol() == nil || parentSymbol == nil {
		return false
	}
	types := []*tsapi.Type{t}
	// TypeScript's Type.getBaseTypes gives base types only for a class or
	// interface type.
	if IsObjectFlagSet(t, tsapi.ObjectFlagsClassOrInterface) {
		types = append(types, c.GetBaseTypes(t)...)
	}
	for _, base := range types {
		if symbol := base.Symbol(); symbol != nil && symbol.Name == parentSymbol.Name {
			return true
		}
	}
	return false
}
