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
				if d := property.ValueDeclaration; d != nil && isMethodDeclaration(d) {
					continue
				}
				if n := len(property.Declarations); n > 0 && isMethodDeclaration(property.Declarations[n-1]) {
					continue
				}
			}
			if IsPropertySymbolReadonlyInType(t, property, r.c) {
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
			if slices.Contains(names, alias.Name) && (spec.isString() || specifierSourceMatches(r.program, r.c, spec, alias)) {
				return readonlynessReadonly
			}
		}
	}
	if TypeMatchesSomeSpecifier(r.program, r.c, t, r.options.Allow) {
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

// IsPropertySymbolReadonlyInType is type-utils's isPropertyReadonlyInType:
// the property is readonly through its check flags (the properties of a
// mapped type with a readonly modifier, or of an object literal in a const
// assertion), or by ts-api-utils's isPropertyReadonlyInType.
func IsPropertySymbolReadonlyInType(t *tsapi.Type, property *tsapi.Symbol, c *tsapi.Checker) bool {
	return property.CheckFlags&tsapi.CheckFlagsReadonly != 0 || IsPropertyReadonlyInType(t, property.Name, c)
}

// isMethodDeclaration reports whether a declaration is one that
// TypeScript's binder gives the Method flag: a method of a class, object
// literal or interface, or a JavaScript assignment of a function to a
// property of an object (obj.m = function () {}, obj.m = obj.m || () => {}),
// other than one of this or of CommonJS exports.
func isMethodDeclaration(declaration *tsapi.Node) bool {
	if declaration.Kind == tsapi.KindMethodDeclaration || declaration.Kind == tsapi.KindMethodSignature {
		return true
	}
	assignment := declaration
	if assignment.Kind != tsapi.KindBinaryExpression {
		assignment = declaration.Parent
	}
	if assignment == nil || assignment.Kind != tsapi.KindBinaryExpression {
		return false
	}
	binary := assignment.AsBinaryExpression()
	if binary.OperatorToken.Kind != tsapi.KindEqualsToken {
		return false
	}
	left, right := binary.Left, binary.Right
	var object *tsapi.Node
	switch left.Kind {
	case tsapi.KindPropertyAccessExpression:
		object = left.AsPropertyAccessExpression().Expression
	case tsapi.KindElementAccessExpression:
		object = left.AsElementAccessExpression().Expression
	default:
		return false
	}
	if object.Kind == tsapi.KindThisKeyword || isCommonJSExports(object) {
		return false
	}
	if isFunctionInitializer(right) {
		return true
	}
	if right.Kind != tsapi.KindBinaryExpression {
		return false
	}
	alternative := right.AsBinaryExpression()
	operator := alternative.OperatorToken.Kind
	return (operator == tsapi.KindBarBarToken || operator == tsapi.KindQuestionQuestionToken) &&
		isSameEntityName(left, alternative.Left) && isFunctionInitializer(alternative.Right)
}

// isCommonJSExports reports whether an expression is exports or
// module.exports.
func isCommonJSExports(node *tsapi.Node) bool {
	if node.Kind == tsapi.KindIdentifier {
		return node.Text() == "exports"
	}
	if node.Kind != tsapi.KindPropertyAccessExpression {
		return false
	}
	access := node.AsPropertyAccessExpression()
	return access.Expression.Kind == tsapi.KindIdentifier && access.Expression.Text() == "module" && access.Name().Text() == "exports"
}

// isSameEntityName reports whether two expressions are the same
// identifier or the same chain of property accesses (a.b.c).
func isSameEntityName(a, b *tsapi.Node) bool {
	if a.Kind == tsapi.KindIdentifier {
		return b.Kind == tsapi.KindIdentifier && a.Text() == b.Text()
	}
	if a.Kind != tsapi.KindPropertyAccessExpression || b.Kind != tsapi.KindPropertyAccessExpression {
		return false
	}
	accessA, accessB := a.AsPropertyAccessExpression(), b.AsPropertyAccessExpression()
	return accessA.Name().Text() == accessB.Name().Text() && isSameEntityName(accessA.Expression, accessB.Expression)
}

func isFunctionInitializer(node *tsapi.Node) bool {
	return node.Kind == tsapi.KindFunctionExpression || node.Kind == tsapi.KindArrowFunction
}
