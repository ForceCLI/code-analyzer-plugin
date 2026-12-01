package reactcompiler

import "sync/atomic"

// Type is a type of HIR/Types.ts: a *PrimitiveType, *FunctionType,
// *ObjectType, *TypeVar, *PolyType, *PhiType, *PropType or
// *ObjectMethodType. Types are pointers because upstream compares some of
// them by identity; the types without fields have a blank field so that
// two of them are never the same pointer, as Go may give zero-size
// values one address.
type Type interface {
	TypeKind() string
}

// PrimitiveType is {kind: 'Primitive'}.
type PrimitiveType struct{ _ byte }

// FunctionType is a callable value. ShapeId is "" for null; shape ids are
// never empty.
type FunctionType struct {
	ShapeId       string
	Return        Type
	IsConstructor bool
}

// ObjectType is an object. ShapeId is "" for null.
type ObjectType struct {
	ShapeId string
}

// TypeId is the id of a type variable.
type TypeId int

// TypeVar is a type variable {kind: 'Type', id}.
type TypeVar struct {
	Id TypeId
}

// PolyType is {kind: 'Poly'}: any type.
type PolyType struct{ _ byte }

// PhiType joins the types of the operands of a phi.
type PhiType struct {
	Operands []Type
}

// PropTypeName is the propertyName of a PropType: Kind "literal" with
// Literal, or "computed" with Computed.
type PropTypeName struct {
	Kind     string
	Literal  PropertyLiteral
	Computed Type
}

// PropType is the type of a property of a typed object.
type PropType struct {
	ObjectType   Type
	ObjectName   string
	PropertyName *PropTypeName
}

// ObjectMethodType is {kind: 'ObjectMethod'}.
type ObjectMethodType struct{ _ byte }

func (*PrimitiveType) TypeKind() string    { return "Primitive" }
func (*FunctionType) TypeKind() string     { return "Function" }
func (*ObjectType) TypeKind() string       { return "Object" }
func (*TypeVar) TypeKind() string          { return "Type" }
func (*PolyType) TypeKind() string         { return "Poly" }
func (*PhiType) TypeKind() string          { return "Phi" }
func (*PropType) TypeKind() string         { return "Property" }
func (*ObjectMethodType) TypeKind() string { return "ObjectMethod" }

// MakeTypeId checks that id is a non-negative integer. Its reason says
// "instruction id", as upstream's does.
func MakeTypeId(id int) TypeId {
	Invariant(id >= 0, InvariantOptions{
		Reason: "Expected instruction id to be a non-negative integer",
		Loc:    GeneratedSource,
	})
	return TypeId(id)
}

// typeCounter is Types.ts's module-level counter of type variables. The
// built-in shapes take the first ids when the package is initialized, as
// the module's evaluation does upstream; every later MakeType continues
// from there for the life of the process, so the ids a file gets depend
// on what was compiled before it in the same process, as upstream.
var typeCounter atomic.Int64

// MakeType returns a new type variable.
func MakeType() *TypeVar {
	return &TypeVar{Id: MakeTypeId(int(typeCounter.Add(1) - 1))}
}

// DuplicateType copies a type, with new type variables for abstract types.
func DuplicateType(t Type) Type {
	switch t := t.(type) {
	case *FunctionType:
		return &FunctionType{Return: DuplicateType(t.Return), ShapeId: t.ShapeId, IsConstructor: t.IsConstructor}
	case *ObjectType:
		return &ObjectType{ShapeId: t.ShapeId}
	case *ObjectMethodType:
		return &ObjectMethodType{}
	case *PhiType:
		operands := make([]Type, len(t.Operands))
		for i, o := range t.Operands {
			operands[i] = DuplicateType(o)
		}
		return &PhiType{Operands: operands}
	case *PolyType:
		return &PolyType{}
	case *PrimitiveType:
		return &PrimitiveType{}
	case *PropType:
		return &PropType{ObjectType: DuplicateType(t.ObjectType), ObjectName: t.ObjectName, PropertyName: t.PropertyName}
	case *TypeVar:
		return MakeType()
	}
	return nil
}

// TypeEquals is Types.ts's typeEquals. Two PropTypes are equal only if
// they share one PropertyName, which upstream compares by identity.
//
// Upstream's phiTypeEquals compares the operands (by identity) and then
// returns false in every case, because it has no "return true" after the
// loop, so two PhiTypes are never equal. The port returns true when the
// operands match. The result matters only to InferTypes (phase 5): in
// unify two PhiTypes are left alone either way, and in bindVariableTo
// two resolved operands that are equal PhiTypes are kept as the candidate
// type instead of being passed to tryUnionTypes.
func TypeEquals(a, b Type) bool {
	if a.TypeKind() != b.TypeKind() {
		return false
	}
	switch a := a.(type) {
	case *TypeVar:
		return a.Id == b.(*TypeVar).Id
	case *FunctionType:
		return TypeEquals(a.Return, b.(*FunctionType).Return)
	case *ObjectType:
		return a.ShapeId == b.(*ObjectType).ShapeId
	case *PrimitiveType, *PolyType, *ObjectMethodType:
		return true
	case *PhiType:
		bp := b.(*PhiType)
		if len(a.Operands) != len(bp.Operands) {
			return false
		}
		for _, operand := range bp.Operands {
			found := false
			for _, o := range a.Operands {
				if o == operand {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	case *PropType:
		bp := b.(*PropType)
		if !TypeEquals(a.ObjectType, bp.ObjectType) {
			return false
		}
		return a.PropertyName == bp.PropertyName && a.ObjectName == bp.ObjectName
	}
	return false
}
