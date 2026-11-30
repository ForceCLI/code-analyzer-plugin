package typeutil

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// ReadonlynessOptions are type-utils's ReadonlynessOptions.
type ReadonlynessOptions struct {
	Allow                  []Specifier
	TreatMethodsAsReadonly bool
}

type readonlyness int

const (
	readonlynessUnknownType readonlyness = iota + 1
	readonlynessMutable
	readonlynessReadonly
)

// IsTypeReadonly is type-utils's isTypeReadonly: whether the type and the
// types of its properties, elements and index signatures, recursively,
// are readonly.
func IsTypeReadonly(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, options ReadonlynessOptions) bool {
	r := &readonlyChecker{program: program, c: c, options: options, seen: map[*tsapi.Type]bool{}}
	return r.recurse(t) == readonlynessReadonly
}

type readonlyChecker struct {
	program *tsapi.Program
	c       *tsapi.Checker
	options ReadonlynessOptions
	seen    map[*tsapi.Type]bool
}

func (r *readonlyChecker) arrayOrTuple(t *tsapi.Type) readonlyness {
	checkTypeArguments := func(arrayType *tsapi.Type) readonlyness {
		typeArguments := r.c.GetTypeArguments(arrayType)
		if len(typeArguments) == 0 {
			return readonlynessReadonly
		}
		for _, typeArgument := range typeArguments {
			if r.recurse(typeArgument) == readonlynessMutable {
				return readonlynessMutable
			}
		}
		return readonlynessReadonly
	}
	if r.c.IsArrayType(t) {
		if symbol := t.Symbol(); symbol != nil && symbol.Name == "Array" {
			return readonlynessMutable
		}
		return checkTypeArguments(t)
	}
	if IsTupleTypeReference(t) {
		if !t.Target().AsTupleType().IsReadonly() {
			return readonlynessMutable
		}
		return checkTypeArguments(t)
	}
	return readonlynessUnknownType
}

func (r *readonlyChecker) object(t *tsapi.Type) readonlyness {
	checkIndexSignature := func(keyType *tsapi.Type) readonlyness {
		info := r.c.GetIndexInfoOfType(t, keyType)
		if info == nil {
			return readonlynessUnknownType
		}
		if !info.IsReadonly() {
			return readonlynessMutable
		}
		if info.ValueType() == t || r.seen[info.ValueType()] {
			return readonlynessReadonly
		}
		return r.recurse(info.ValueType())
	}
	properties := r.c.GetPropertiesOfType(t)
	if len(properties) > 0 {
		for _, property := range properties {
			if r.options.TreatMethodsAsReadonly {
				if d := property.ValueDeclaration; d != nil && d.Symbol() != nil && d.Symbol().Flags&tsapi.SymbolFlagsMethod != 0 {
					continue
				}
				if n := len(property.Declarations); n > 0 {
					if d := property.Declarations[n-1]; d.Symbol() != nil && d.Symbol().Flags&tsapi.SymbolFlagsMethod != 0 {
						continue
					}
				}
			}
			if IsPropertyReadonlyInType(t, property.Name, r.c) {
				continue
			}
			if d := property.ValueDeclaration; d != nil {
				if name := d.Name(); name != nil && name.Kind == tsapi.KindPrivateIdentifier {
					continue
				}
			}
			return readonlynessMutable
		}
		for _, property := range properties {
			propertyType := getTypeOfPropertyOfType(r.c, t, property)
			if propertyType == nil || r.seen[propertyType] {
				continue
			}
			if r.recurse(propertyType) == readonlynessMutable {
				return readonlynessMutable
			}
		}
	}
	if result := checkIndexSignature(r.c.GetStringType()); result == readonlynessMutable {
		return result
	}
	if result := checkIndexSignature(r.c.GetNumberType()); result == readonlynessMutable {
		return result
	}
	return readonlynessReadonly
}

func (r *readonlyChecker) recurse(t *tsapi.Type) readonlyness {
	r.seen[t] = true
	if alias := AliasSymbol(t); alias != nil && r.options.Allow != nil {
		for _, spec := range r.options.Allow {
			names := spec.Names
			if spec.isString() {
				names = []string{spec.Name}
			}
			if slices.Contains(names, alias.Name) {
				return readonlynessReadonly
			}
		}
	}
	if TypeMatchesSomeSpecifier(r.program, t, r.options.Allow) {
		return readonlynessReadonly
	}
	all := func(types []*tsapi.Type) readonlyness {
		for _, part := range types {
			if !r.seen[part] && r.recurse(part) != readonlynessReadonly {
				return readonlynessMutable
			}
		}
		return readonlynessReadonly
	}
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		return all(UnionConstituents(t))
	}
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		if slices.ContainsFunc(t.Types(), func(part *tsapi.Type) bool { return r.c.IsArrayType(part) || IsTupleTypeReference(part) }) {
			return all(t.Types())
		}
		if result := r.object(t); result != readonlynessUnknownType {
			return result
		}
	}
	if t.Flags()&tsapi.TypeFlagsConditional != 0 {
		node := t.AsConditionalType().Node().AsConditionalTypeNode()
		return all([]*tsapi.Type{r.c.GetTypeFromTypeNode(node.TrueType), r.c.GetTypeFromTypeNode(node.FalseType)})
	}
	if !IsObjectType(t) {
		return readonlynessReadonly
	}
	if len(r.c.GetSignaturesOfType(t, tsapi.SignatureKindCall)) > 0 && len(r.c.GetPropertiesOfType(t)) == 0 {
		return readonlynessReadonly
	}
	if result := r.arrayOrTuple(t); result != readonlynessUnknownType {
		return result
	}
	return r.object(t)
}

// getTypeOfPropertyOfType is type-utils's getTypeOfPropertyOfType. For a
// property named by a unique symbol or a private name, whose TypeScript 7
// names start with "\xFE@" and "\xFE#" (TypeScript 5: "__@" and "__#"),
// type-utils gives the declared type of the property's symbol, which for
// a property is the error type.
func getTypeOfPropertyOfType(c *tsapi.Checker, t *tsapi.Type, property *tsapi.Symbol) *tsapi.Type {
	if strings.HasPrefix(property.Name, "\xFE@") || strings.HasPrefix(property.Name, "\xFE#") {
		for _, p := range c.GetPropertiesOfType(t) {
			if p.Name == property.Name {
				return c.GetDeclaredTypeOfSymbol(p)
			}
		}
		return nil
	}
	return c.GetTypeOfPropertyOfType(t, property.Name)
}

// IsTypeBrandedLiteralLike is type-utils's isTypeBrandedLiteralLike: an
// intersection of a literal or a string, number, bigint or template
// literal type with an object type without signatures (a branded
// primitive), or a union of them.
func IsTypeBrandedLiteralLike(c *tsapi.Checker, t *tsapi.Type) bool {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if !isTypeBrandedLiteral(c, part) {
				return false
			}
		}
		return true
	}
	return isTypeBrandedLiteral(c, t)
}

func isTypeBrandedLiteral(c *tsapi.Checker, t *tsapi.Type) bool {
	if t.Flags()&tsapi.TypeFlagsIntersection == 0 {
		return false
	}
	hadObjectLike, hadPrimitiveLike := false, false
	for _, part := range t.Types() {
		if len(c.GetSignaturesOfType(part, tsapi.SignatureKindCall)) == 0 && len(c.GetSignaturesOfType(part, tsapi.SignatureKindConstruct)) == 0 && IsObjectType(part) {
			hadObjectLike = true
		} else if IsLiteral(part) || HasTypeFlags(part, tsapi.TypeFlagsBigInt|tsapi.TypeFlagsNumber|tsapi.TypeFlagsString|tsapi.TypeFlagsTemplateLiteral) {
			hadPrimitiveLike = true
		} else {
			return false
		}
	}
	return hadObjectLike && hadPrimitiveLike
}
