package typeutil

import (
	"math/big"
	"reflect"
	"slices"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// IsTrueLiteralType is ts-api-utils's isTrueLiteralType.
func IsTrueLiteralType(t *tsapi.Type) bool {
	return IsBooleanLiteralType(t) && IntrinsicName(t) == "true"
}

// IsFalseLiteralType is ts-api-utils's isFalseLiteralType.
func IsFalseLiteralType(t *tsapi.Type) bool {
	return IsBooleanLiteralType(t) && IntrinsicName(t) == "false"
}

// LiteralValue is the plugin's getValueOfLiteralType for a string,
// number or bigint literal type: a string, a float64 or a *big.Int.
// TypeScript 7 gives a number as a jsnum.Number and a bigint as a
// jsnum.PseudoBigInt, whose package is internal to the compiler's module,
// so they are read through reflection.
func LiteralValue(t *tsapi.Type) any {
	value := t.AsLiteralType().Value()
	switch v := value.(type) {
	case string, bool:
		return v
	case nil:
		return nil
	}
	rv := reflect.ValueOf(value)
	if rv.CanFloat() {
		return rv.Float()
	}
	if rv.Kind() == reflect.Struct {
		digits := rv.FieldByName("Base10Value").String()
		n := new(big.Int)
		if digits != "" {
			n.SetString(digits, 10)
		}
		if rv.FieldByName("Negative").Bool() {
			n.Neg(n)
		}
		return n
	}
	return value
}

// literalValueIsTruthy reports whether the value of a literal type is
// truthy.
func literalValueIsTruthy(t *tsapi.Type) bool {
	switch v := LiteralValue(t).(type) {
	case string:
		return v != ""
	case float64:
		return v != 0 && v == v
	case *big.Int:
		return v.Sign() != 0
	}
	return false
}

// IsFalsyType is ts-api-utils's isFalsyType: undefined, null, void, a
// falsy literal (TypeScript 7 gives the bigint zero an empty
// Base10Value, where TypeScript 5 gives "0") and false.
func IsFalsyType(t *tsapi.Type) bool {
	if HasTypeFlags(t, tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNull|tsapi.TypeFlagsVoid) {
		return true
	}
	if IsLiteral(t) {
		return !literalValueIsTruthy(t)
	}
	return IsFalseLiteralType(t)
}

func isTruthyLiteral(t *tsapi.Type) bool {
	return IsTrueLiteralType(t) || (IsLiteral(t) && literalValueIsTruthy(t))
}

// IsPossiblyFalsy is the plugin's isPossiblyFalsy: whether a part of a
// constituent of the union may be falsy, leaving out the literals that
// are always truthy.
func IsPossiblyFalsy(t *tsapi.Type) bool {
	for _, part := range UnionConstituents(t) {
		for _, sub := range IntersectionConstituents(part) {
			if !isTruthyLiteral(sub) && HasTypeFlags(sub, tsapi.TypeFlagsPossiblyFalsy) {
				return true
			}
		}
	}
	return false
}

// IsPossiblyTruthy is the plugin's isPossiblyTruthy: whether a
// constituent of the union has no falsy part ("" & { __brand: string } is
// always falsy).
func IsPossiblyTruthy(t *tsapi.Type) bool {
	for _, part := range UnionConstituents(t) {
		if !slices.ContainsFunc(IntersectionConstituents(part), IsFalsyType) {
			return true
		}
	}
	return false
}

// GetTypeOfPropertyOfName is type-utils's getTypeOfPropertyOfName for a
// name without an escaped name: the type of the property of the type.
func GetTypeOfPropertyOfName(c *tsapi.Checker, t *tsapi.Type, name string) *tsapi.Type {
	return c.GetTypeOfPropertyOfType(t, name)
}

// SymbolName is TypeScript's symbolName, which Symbol.name gives: the
// text of a private name (#a) for a private class element, otherwise the
// symbol's name.
func SymbolName(symbol *tsapi.Symbol) string {
	if declaration := symbol.ValueDeclaration; declaration != nil {
		switch declaration.Kind {
		case tsapi.KindPropertyDeclaration, tsapi.KindMethodDeclaration, tsapi.KindGetAccessor, tsapi.KindSetAccessor:
			if name := declaration.Name(); name != nil && name.Kind == tsapi.KindPrivateIdentifier {
				return name.Text()
			}
		}
	}
	return symbol.Name
}
