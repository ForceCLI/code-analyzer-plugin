package reactcompiler

import (
	"regexp"
	"strconv"
)

// This file is TypeInference/InferTypes.ts: it generates type equations
// for the instructions of a function (and its nested functions), solves
// them with a unifier and gives every identifier its resolved type.
//
// Upstream generates the equations lazily and unifies each one as soon as
// it is generated; the port calls the unifier from the generator in the
// same order, so that type variables, module types and errors are created
// in upstream's order.

func inferTypesIsPrimitiveBinaryOp(op string) bool {
	switch op {
	case "+", "-", "/", "%", "*", "**", "&", "|", ">>", "<<", "^", ">", "<", ">=", "<=", "|>":
		return true
	}
	return false
}

// InferTypes infers the types of the identifiers of fn.
func InferTypes(fn *HIRFunction) {
	unifier := &inferTypesUnifier{substitutions: map[TypeId]Type{}, env: fn.Env}
	inferTypesGenerate(fn, unifier.unify)
	inferTypesApply(fn, unifier)
}

func inferTypesApply(fn *HIRFunction, unifier *inferTypesUnifier) {
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			phi.Place.Identifier.Type = unifier.get(phi.Place.Identifier.Type)
		}
		for _, instr := range block.Instructions {
			for operand := range EachInstructionLValue(instr) {
				operand.Identifier.Type = unifier.get(operand.Identifier.Type)
			}
			for place := range EachInstructionOperand(instr) {
				place.Identifier.Type = unifier.get(place.Identifier.Type)
			}
			instr.Lvalue.Identifier.Type = unifier.get(instr.Lvalue.Identifier.Type)
			switch value := instr.Value.(type) {
			case *FunctionExpression:
				inferTypesApply(value.LoweredFunc.Func, unifier)
			case *ObjectMethod:
				inferTypesApply(value.LoweredFunc.Func, unifier)
			}
		}
	}
	returns := fn.Returns.Identifier
	returns.Type = unifier.get(returns.Type)
}

// inferTypesEquation receives an equation (left = right) as upstream's
// generator yields it.
type inferTypesEquation func(left, right Type)

func inferTypesGenerate(fn *HIRFunction, equation inferTypesEquation) {
	if fn.FnType == ReactFunctionComponent {
		if len(fn.Params) > 0 {
			if props, ok := fn.Params[0].(*Place); ok {
				equation(props.Identifier.Type, &ObjectType{ShapeId: BuiltInPropsId})
			}
		}
		if len(fn.Params) > 1 {
			if ref, ok := fn.Params[1].(*Place); ok {
				equation(ref.Identifier.Type, &ObjectType{ShapeId: BuiltInUseRefId})
			}
		}
	}

	names := map[IdentifierId]string{}
	var returnTypes []Type
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			var operands []Type
			for _, operand := range phi.Operands.All() {
				operands = append(operands, operand.Identifier.Type)
			}
			if operands == nil {
				operands = []Type{}
			}
			equation(phi.Place.Identifier.Type, &PhiType{Operands: operands})
		}
		for _, instr := range block.Instructions {
			inferTypesGenerateInstruction(fn.Env, names, instr, equation)
		}
		if terminal, ok := block.Terminal.(*ReturnTerminal); ok {
			returnTypes = append(returnTypes, terminal.Value.Identifier.Type)
		}
	}
	if len(returnTypes) > 1 {
		equation(fn.Returns.Identifier.Type, &PhiType{Operands: returnTypes})
	} else if len(returnTypes) == 1 {
		equation(fn.Returns.Identifier.Type, returnTypes[0])
	}
}

func inferTypesSetName(names map[IdentifierId]string, id IdentifierId, name *Identifier) {
	if name.Name != nil && name.Name.Kind == "named" {
		names[id] = name.Name.Value
	}
}

func inferTypesGetName(names map[IdentifierId]string, id IdentifierId) string {
	return names[id]
}

func inferTypesPropertyType(objectType Type, objectName string, property PropertyLiteral) *PropType {
	return &PropType{
		ObjectType:   objectType,
		ObjectName:   objectName,
		PropertyName: &PropTypeName{Kind: "literal", Literal: property},
	}
}

func inferTypesGenerateInstruction(env *Environment, names map[IdentifierId]string, instr *Instruction, equation inferTypesEquation) {
	lvalue := instr.Lvalue
	left := lvalue.Identifier.Type

	switch value := instr.Value.(type) {
	case *TemplateLiteral, *JSXText, *Primitive:
		equation(left, &PrimitiveType{})

	case *UnaryExpression:
		equation(left, &PrimitiveType{})

	case *LoadLocal:
		inferTypesSetName(names, lvalue.Identifier.Id, value.Place.Identifier)
		equation(left, value.Place.Identifier.Type)

	// Upstream does not infer types for most context variables.
	case *DeclareContext, *LoadContext:

	case *StoreContext:
		// A const context variable is assigned once, so wherever it is
		// read it has the type of the assigned value.
		if value.Lvalue.Kind == InstructionKindConst {
			equation(value.Lvalue.Place.Identifier.Type, value.Value.Identifier.Type)
		}

	case *StoreLocal:
		equation(left, value.Value.Identifier.Type)
		equation(value.Lvalue.Place.Identifier.Type, value.Value.Identifier.Type)

	case *StoreGlobal:
		equation(left, value.Value.Identifier.Type)

	case *BinaryExpression:
		if inferTypesIsPrimitiveBinaryOp(value.Operator) {
			equation(value.Left.Identifier.Type, &PrimitiveType{})
			equation(value.Right.Identifier.Type, &PrimitiveType{})
		}
		equation(left, &PrimitiveType{})

	case *PostfixUpdate:
		equation(value.Value.Identifier.Type, &PrimitiveType{})
		equation(value.Lvalue.Identifier.Type, &PrimitiveType{})
		equation(left, &PrimitiveType{})

	case *PrefixUpdate:
		equation(value.Value.Identifier.Type, &PrimitiveType{})
		equation(value.Lvalue.Identifier.Type, &PrimitiveType{})
		equation(left, &PrimitiveType{})

	case *LoadGlobal:
		if globalType := env.GetGlobalDeclaration(value.Binding, value.Loc); globalType != nil {
			equation(left, globalType)
		}

	case *CallExpression:
		returnType := MakeType()
		shapeId := ""
		if env.Config.EnableTreatSetIdentifiersAsStateSetters {
			name := inferTypesGetName(names, value.Callee.Identifier.Id)
			if len(name) >= 3 && name[:3] == "set" {
				shapeId = BuiltInSetStateId
			}
		}
		equation(value.Callee.Identifier.Type, &FunctionType{ShapeId: shapeId, Return: returnType})
		equation(left, returnType)

	case *TaggedTemplateExpression:
		returnType := MakeType()
		equation(value.Tag.Identifier.Type, &FunctionType{Return: returnType})
		equation(left, returnType)

	case *ObjectExpression:
		for _, property := range value.Properties {
			if p, ok := property.(*ObjectProperty); ok && p.Key.Kind == "computed" {
				equation(p.Key.Computed.Identifier.Type, &PrimitiveType{})
			}
		}
		equation(left, &ObjectType{ShapeId: BuiltInObjectId})

	case *ArrayExpression:
		equation(left, &ObjectType{ShapeId: BuiltInArrayId})

	case *PropertyLoad:
		equation(left, inferTypesPropertyType(value.Object.Identifier.Type,
			inferTypesGetName(names, value.Object.Identifier.Id), value.Property))

	case *ComputedLoad:
		equation(left, &PropType{
			ObjectType:   value.Object.Identifier.Type,
			ObjectName:   inferTypesGetName(names, value.Object.Identifier.Id),
			PropertyName: &PropTypeName{Kind: "computed", Computed: value.Property.Identifier.Type},
		})

	case *MethodCall:
		returnType := MakeType()
		equation(value.Property.Identifier.Type, &FunctionType{Return: returnType})
		equation(left, returnType)

	case *Destructure:
		switch pattern := value.Lvalue.Pattern.(type) {
		case *ArrayPattern:
			for i, item := range pattern.Items {
				switch item := item.(type) {
				case *Place:
					// Tuples are simulated with properties named by the
					// index, such as "0".
					equation(item.Identifier.Type, inferTypesPropertyType(value.Value.Identifier.Type,
						inferTypesGetName(names, value.Value.Identifier.Id), MakeStringPropertyLiteral(strconv.Itoa(i))))
				case *SpreadPattern:
					// An array pattern's spread always creates an array.
					equation(item.Place.Identifier.Type, &ObjectType{ShapeId: BuiltInArrayId})
				}
			}
		case *ObjectPattern:
			for _, property := range pattern.Properties {
				p, ok := property.(*ObjectProperty)
				if !ok {
					continue
				}
				if p.Key.Kind == "identifier" || p.Key.Kind == "string" {
					equation(p.Place.Identifier.Type, inferTypesPropertyType(value.Value.Identifier.Type,
						inferTypesGetName(names, value.Value.Identifier.Id), MakeStringPropertyLiteral(p.Key.Name)))
				}
			}
		}

	case *TypeCastExpression:
		equation(left, value.Value.Identifier.Type)

	case *PropertyDelete, *ComputedDelete:
		equation(left, &PrimitiveType{})

	case *FunctionExpression:
		inferTypesGenerate(value.LoweredFunc.Func, equation)
		equation(left, &FunctionType{ShapeId: BuiltInFunctionId, Return: value.LoweredFunc.Func.Returns.Identifier.Type})

	case *NextPropertyOf:
		equation(left, &PrimitiveType{})

	case *ObjectMethod:
		inferTypesGenerate(value.LoweredFunc.Func, equation)
		equation(left, &ObjectMethodType{})

	case *JsxExpression:
		if env.Config.EnableTreatRefLikeIdentifiersAsRefs {
			for _, prop := range value.Props {
				if prop.Kind == "JsxAttribute" && prop.Name == "ref" {
					equation(prop.Place.Identifier.Type, &ObjectType{ShapeId: BuiltInUseRefId})
				}
			}
		}
		equation(left, &ObjectType{ShapeId: BuiltInJsxId})

	case *JsxFragment:
		equation(left, &ObjectType{ShapeId: BuiltInJsxId})

	case *NewExpression:
		returnType := MakeType()
		equation(value.Callee.Identifier.Type, &FunctionType{Return: returnType, IsConstructor: true})
		equation(left, returnType)

	case *PropertyStore:
		// An assignment to a known property, such as `.current` of a ref,
		// gives the object's type. The left side is a new type variable,
		// so nothing is inferred about the assigned value; unify only
		// reads a Property type on the right.
		equation(MakeType(), inferTypesPropertyType(value.Object.Identifier.Type,
			inferTypesGetName(names, value.Object.Identifier.Id), value.Property))

	case *DeclareLocal, *RegExpLiteral, *MetaProperty, *ComputedStore, *Await, *GetIterator,
		*IteratorNext, *UnsupportedNode, *Debugger, *FinishMemoize, *StartMemoize:

	default:
		panic("Unhandled instruction value kind: " + instr.Value.ValueKind())
	}
}

// inferTypesUnifier is InferTypes.ts's Unifier. The substitutions are
// only read and written by id, so a Go map keeps upstream's behavior.
type inferTypesUnifier struct {
	substitutions map[TypeId]Type
	env           *Environment
}

func (u *inferTypesUnifier) unify(tA, tB Type) {
	if prop, ok := tB.(*PropType); ok {
		if u.env.Config.EnableTreatRefLikeIdentifiersAsRefs && inferTypesIsRefLikeName(prop) {
			u.unify(prop.ObjectType, &ObjectType{ShapeId: BuiltInUseRefId})
			u.unify(tA, &ObjectType{ShapeId: BuiltInRefValueId})
			return
		}
		objectType := u.get(prop.ObjectType)
		var propertyType Type
		if prop.PropertyName.Kind == "literal" {
			if prop.PropertyName.Literal.IsNumber {
				propertyType = u.env.GetPropertyType(objectType, prop.PropertyName.Literal.Number)
			} else {
				propertyType = u.env.GetPropertyType(objectType, prop.PropertyName.Literal.String)
			}
		} else {
			propertyType = u.env.GetFallthroughPropertyType(objectType, prop.PropertyName.Computed)
		}
		if propertyType != nil {
			u.unify(tA, propertyType)
		}
		// An unknown object or a primitive is not an error, since
		// JavaScript converts primitives to objects.
		return
	}

	if TypeEquals(tA, tB) {
		return
	}
	if v, ok := tA.(*TypeVar); ok {
		u.bindVariableTo(v, tB)
		return
	}
	if v, ok := tB.(*TypeVar); ok {
		u.bindVariableTo(v, tA)
		return
	}
	fB, okB := tB.(*FunctionType)
	fA, okA := tA.(*FunctionType)
	if okA && okB && fA.IsConstructor == fB.IsConstructor {
		u.unify(fA.Return, fB.Return)
	}
}

func (u *inferTypesUnifier) bindVariableTo(v *TypeVar, t Type) {
	if _, ok := t.(*PolyType); ok {
		// Polymorphic types are not supported, so they are ignored.
		return
	}
	if sub, ok := u.substitutions[v.Id]; ok {
		u.unify(sub, t)
		return
	}
	if tv, ok := t.(*TypeVar); ok {
		if sub, ok := u.substitutions[tv.Id]; ok {
			u.unify(v, sub)
			return
		}
	}
	if phi, ok := t.(*PhiType); ok {
		Invariant(len(phi.Operands) > 0, InvariantOptions{
			Reason: "there should be at least one operand",
			Loc:    GeneratedSource,
		})
		var candidateType Type
		for _, operand := range phi.Operands {
			resolved := u.get(operand)
			if candidateType == nil {
				candidateType = resolved
			} else if !TypeEquals(resolved, candidateType) {
				unionType := inferTypesTryUnionTypes(resolved, candidateType)
				if unionType == nil {
					candidateType = nil
					break
				}
				candidateType = unionType
			}
		}
		if candidateType != nil {
			u.unify(v, candidateType)
			return
		}
	}
	if u.occursCheck(v, t) {
		if resolvedType := u.tryResolveType(v, t); resolvedType != nil {
			u.substitutions[v.Id] = resolvedType
			return
		}
		panic("cycle detected")
	}
	u.substitutions[v.Id] = t
}

// tryResolveType removes v from the operands of phis in t, at any depth,
// so that binding v to t creates no cycle. It returns nil when that is not
// possible.
func (u *inferTypesUnifier) tryResolveType(v *TypeVar, t Type) Type {
	switch t := t.(type) {
	case *PhiType:
		operands := []Type{}
		for _, operand := range t.Operands {
			if tv, ok := operand.(*TypeVar); ok && tv.Id == v.Id {
				continue
			}
			resolved := u.tryResolveType(v, operand)
			if resolved == nil {
				return nil
			}
			operands = append(operands, resolved)
		}
		return &PhiType{Operands: operands}
	case *TypeVar:
		substitution := u.get(t)
		if substitution != Type(t) {
			resolved := u.tryResolveType(v, substitution)
			if resolved != nil {
				u.substitutions[t.Id] = resolved
			}
			return resolved
		}
		return t
	case *PropType:
		objectType := u.tryResolveType(v, u.get(t.ObjectType))
		if objectType == nil {
			return nil
		}
		return &PropType{ObjectName: t.ObjectName, ObjectType: objectType, PropertyName: t.PropertyName}
	case *FunctionType:
		returnType := u.tryResolveType(v, u.get(t.Return))
		if returnType == nil {
			return nil
		}
		return &FunctionType{Return: returnType, ShapeId: t.ShapeId, IsConstructor: t.IsConstructor}
	case *ObjectMethodType, *ObjectType, *PrimitiveType, *PolyType:
		return t
	}
	panic("Unexpected type kind '" + t.TypeKind() + "'")
}

func (u *inferTypesUnifier) occursCheck(v *TypeVar, t Type) bool {
	if TypeEquals(v, t) {
		return true
	}
	switch t := t.(type) {
	case *TypeVar:
		if sub, ok := u.substitutions[t.Id]; ok {
			return u.occursCheck(v, sub)
		}
	case *PhiType:
		for _, o := range t.Operands {
			if u.occursCheck(v, o) {
				return true
			}
		}
		return false
	case *FunctionType:
		return u.occursCheck(v, t.Return)
	}
	return false
}

// get resolves t through the substitutions. Like upstream, it returns new
// PhiType and FunctionType values, and the same value for other types.
func (u *inferTypesUnifier) get(t Type) Type {
	if tv, ok := t.(*TypeVar); ok {
		if sub, ok := u.substitutions[tv.Id]; ok {
			return u.get(sub)
		}
	}
	switch t := t.(type) {
	case *PhiType:
		operands := make([]Type, len(t.Operands))
		for i, o := range t.Operands {
			operands[i] = u.get(o)
		}
		return &PhiType{Operands: operands}
	case *FunctionType:
		return &FunctionType{IsConstructor: t.IsConstructor, ShapeId: t.ShapeId, Return: u.get(t.Return)}
	}
	return t
}

var inferTypesRefLikeName = regexp.MustCompile(`^(?:[a-zA-Z$_][a-zA-Z$_0-9]*)Ref$|^ref$`)

func inferTypesIsRefLikeName(t *PropType) bool {
	return t.PropertyName.Kind == "literal" &&
		inferTypesRefLikeName.MatchString(t.ObjectName) &&
		!t.PropertyName.Literal.IsNumber && t.PropertyName.Literal.String == "current"
}

func inferTypesTryUnionTypes(ty1, ty2 Type) Type {
	var readonlyType, otherType Type
	if o, ok := ty1.(*ObjectType); ok && o.ShapeId == BuiltInMixedReadonlyId {
		readonlyType, otherType = ty1, ty2
	} else if o, ok := ty2.(*ObjectType); ok && o.ShapeId == BuiltInMixedReadonlyId {
		readonlyType, otherType = ty2, ty1
	} else {
		return nil
	}
	switch o := otherType.(type) {
	case *PrimitiveType:
		// `data ?? null` may give data, so the union of a primitive and a
		// mixed read-only value is the mixed read-only value.
		return readonlyType
	case *ObjectType:
		// In practice the union of an array and a mixed read-only value is
		// always an array.
		if o.ShapeId == BuiltInArrayId {
			return otherType
		}
	}
	return nil
}
