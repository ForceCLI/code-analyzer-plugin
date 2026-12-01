package reactcompiler

import (
	"strconv"
	"sync/atomic"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Validation/ValidateNoRefAccessInRender.ts: it validates that
// a function does not access a ref value during render, including a
// partial check of ref values accessed indirectly through function
// expressions.
//
//	// Error
//	const ref = useRef();
//	ref.current;
//
//	const ref = useRef();
//	foo(ref); // may access .current
//
//	// Allowed
//	const ref = useHookThatReturnsRef();
//	ref.current;

// refAccessRefIdCounter is the module-level _refId counter of upstream.
// Ref ids are only compared with each other, never printed. Ids start at 1
// here so that 0 stands for an absent refId.
var refAccessRefIdCounter atomic.Int64

func refAccessNextRefId() int64 {
	return refAccessRefIdCounter.Add(1)
}

type refAccessKind int

const (
	refAccessNone refAccessKind = iota
	refAccessNullable
	refAccessGuard
	refAccessRef
	refAccessRefValue
	refAccessStructure
)

// refAccessType is RefAccessType. refId is 0 when absent (a RefValue
// without refId); loc is nil when absent; value and fn are used by
// Structure and are nil for null.
type refAccessType struct {
	kind  refAccessKind
	refId int64
	loc   *SourceLocation
	value *refAccessType
	fn    *refFnType
}

type refFnType struct {
	readRefEffect bool
	returnType    *refAccessType
}

func refAccessNoneType() *refAccessType { return &refAccessType{kind: refAccessNone} }

// refAccessEnv is the Env class of upstream. changes counts the changes
// that set has made, so that a caller can tell whether a nested
// validation changed the environment.
type refAccessEnv struct {
	changed     bool
	changes     int
	data        *JSMap[IdentifierId, *refAccessType]
	temporaries *JSMap[IdentifierId, *Place]
}

func (e *refAccessEnv) lookup(place *Place) *Place {
	if p, ok := e.temporaries.Get(place.Identifier.Id); ok {
		return p
	}
	return place
}

func (e *refAccessEnv) define(place, value *Place) {
	e.temporaries.Set(place.Identifier.Id, value)
}

func (e *refAccessEnv) operandId(key IdentifierId) IdentifierId {
	if p, ok := e.temporaries.Get(key); ok {
		return p.Identifier.Id
	}
	return key
}

// get returns nil for undefined.
func (e *refAccessEnv) get(key IdentifierId) *refAccessType {
	t, _ := e.data.Get(e.operandId(key))
	return t
}

func (e *refAccessEnv) set(key IdentifierId, value *refAccessType) {
	operandId := e.operandId(key)
	cur, _ := e.data.Get(operandId)
	other := cur
	if other == nil {
		other = refAccessNoneType()
	}
	widenedValue := joinRefAccessTypes(value, other)
	if !(cur == nil && widenedValue.kind == refAccessNone) && (cur == nil || !refAccessTyEqual(cur, widenedValue)) {
		e.changed = true
		e.changes++
	}
	e.data.Set(operandId, widenedValue)
}

// ValidateNoRefAccessInRender records an error for each access to a ref
// value during render.
func ValidateNoRefAccessInRender(fn *HIRFunction) {
	env := &refAccessEnv{
		data:        NewJSMap[IdentifierId, *refAccessType](),
		temporaries: NewJSMap[IdentifierId, *Place](),
	}
	refAccessCollectTemporariesSidemap(fn, env)
	errors := NewCompilerError()
	validateNoRefAccessInRenderImpl(fn, env, errors)
	for _, detail := range errors.Details {
		fn.Env.RecordError(detail)
	}
}

func refAccessCollectTemporariesSidemap(fn *HIRFunction, env *refAccessEnv) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *LoadLocal:
				env.define(lvalue, env.lookup(value.Place))
			case *StoreLocal:
				temp := env.lookup(value.Value)
				env.define(lvalue, temp)
				env.define(value.Lvalue.Place, temp)
			case *PropertyLoad:
				if IsUseRefType(value.Object.Identifier) && !value.Property.IsNumber && value.Property.String == "current" {
					continue
				}
				env.define(lvalue, env.lookup(value.Object))
			}
		}
	}
}

func refTypeOfType(place *Place) *refAccessType {
	if IsRefValueType(place.Identifier) {
		return &refAccessType{kind: refAccessRefValue}
	} else if IsUseRefType(place.Identifier) {
		return &refAccessType{kind: refAccessRef, refId: refAccessNextRefId()}
	}
	return refAccessNoneType()
}

func refAccessTyEqual(a, b *refAccessType) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case refAccessNone, refAccessRef, refAccessNullable:
		return true
	case refAccessGuard:
		return a.refId == b.refId
	case refAccessRefValue:
		// Upstream compares the location objects with ==.
		return a.loc.Identity() == b.loc.Identity()
	default:
		fnTypesEqual := (a.fn == nil && b.fn == nil) ||
			(a.fn != nil && b.fn != nil && a.fn.readRefEffect == b.fn.readRefEffect &&
				refAccessTyEqual(a.fn.returnType, b.fn.returnType))
		return fnTypesEqual && (a.value == b.value ||
			(a.value != nil && b.value != nil && refAccessTyEqual(a.value, b.value)))
	}
}

func joinRefAccessRefTypes(a, b *refAccessType) *refAccessType {
	if a.kind == refAccessRefValue {
		if b.kind == refAccessRefValue && a.refId == b.refId {
			return a
		}
		return &refAccessType{kind: refAccessRefValue}
	} else if b.kind == refAccessRefValue {
		return b
	} else if a.kind == refAccessRef || b.kind == refAccessRef {
		if a.kind == refAccessRef && b.kind == refAccessRef && a.refId == b.refId {
			return a
		}
		return &refAccessType{kind: refAccessRef, refId: refAccessNextRefId()}
	}
	Invariant(a.kind == refAccessStructure && b.kind == refAccessStructure, InvariantOptions{
		Reason: "Expected structure",
		Loc:    GeneratedSource,
	})
	var fn *refFnType
	switch {
	case a.fn == nil:
		fn = b.fn
	case b.fn == nil:
		fn = a.fn
	default:
		fn = &refFnType{
			readRefEffect: a.fn.readRefEffect || b.fn.readRefEffect,
			returnType:    joinRefAccessTypes(a.fn.returnType, b.fn.returnType),
		}
	}
	var value *refAccessType
	switch {
	case a.value == nil:
		value = b.value
	case b.value == nil:
		value = a.value
	default:
		value = joinRefAccessRefTypes(a.value, b.value)
	}
	return &refAccessType{kind: refAccessStructure, fn: fn, value: value}
}

func joinRefAccessTypes(types ...*refAccessType) *refAccessType {
	a := refAccessNoneType()
	for _, b := range types {
		switch {
		case a.kind == refAccessNone:
			a = b
		case b.kind == refAccessNone:
		case a.kind == refAccessGuard:
			if b.kind == refAccessGuard && a.refId == b.refId {
			} else if b.kind == refAccessNullable || b.kind == refAccessGuard {
				a = refAccessNoneType()
			} else {
				a = b
			}
		case b.kind == refAccessGuard:
			if a.kind == refAccessNullable {
				a = refAccessNoneType()
			} else {
				a = b
			}
		case a.kind == refAccessNullable:
			a = b
		case b.kind == refAccessNullable:
		default:
			a = joinRefAccessRefTypes(a, b)
		}
	}
	return a
}

type refAccessSafeBlock struct {
	block BlockId
	ref   int64
}

func refAccessOrNone(t *refAccessType) *refAccessType {
	if t == nil {
		return refAccessNoneType()
	}
	return t
}

func validateNoRefAccessInRenderImpl(fn *HIRFunction, env *refAccessEnv, errors *CompilerError) *refAccessType {
	var returnValues []*refAccessType
	for _, param := range fn.Params {
		var place *Place
		switch p := param.(type) {
		case *Place:
			place = p
		case *SpreadPattern:
			place = p.Place
		}
		env.set(place.Identifier.Id, refTypeOfType(place))
	}

	interpolatedAsJsx := NewJSSet[IdentifierId]()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			var children []*Place
			switch value := instr.Value.(type) {
			case *JsxExpression:
				children = value.Children
			case *JsxFragment:
				children = value.Children
			}
			for _, child := range children {
				interpolatedAsJsx.Add(child.Identifier.Id)
			}
		}
	}

	for i := 0; (i == 0 || env.changed) && i < 10; i++ {
		env.changed = false
		returnValues = nil
		var safeBlocks []*refAccessSafeBlock
		for _, block := range fn.Body.Blocks.All() {
			RetainWhere(&safeBlocks, func(entry *refAccessSafeBlock, _ int) bool { return entry.block != block.Id })
			for phi := range block.Phis.All() {
				var operands []*refAccessType
				for _, operand := range phi.Operands.All() {
					operands = append(operands, refAccessOrNone(env.get(operand.Identifier.Id)))
				}
				env.set(phi.Place.Identifier.Id, joinRefAccessTypes(operands...))
			}

			for _, instr := range block.Instructions {
				refAccessVisitInstruction(fn, env, errors, instr, interpolatedAsJsx, &safeBlocks)

				// Guard values are derived from ref.current, so they can
				// only be used in if statement targets.
				for operand := range EachInstructionOperand(instr) {
					refAccessGuardCheck(errors, operand, env)
				}

				if IsUseRefType(instr.Lvalue.Identifier) {
					if t := env.get(instr.Lvalue.Identifier.Id); t == nil || t.kind != refAccessRef {
						env.set(instr.Lvalue.Identifier.Id, joinRefAccessTypes(refAccessOrNone(t),
							&refAccessType{kind: refAccessRef, refId: refAccessNextRefId()}))
					}
				}
				if IsRefValueType(instr.Lvalue.Identifier) {
					if t := env.get(instr.Lvalue.Identifier.Id); t == nil || t.kind != refAccessRefValue {
						env.set(instr.Lvalue.Identifier.Id, joinRefAccessTypes(refAccessOrNone(t),
							&refAccessType{kind: refAccessRefValue, loc: instr.Loc}))
					}
				}
			}

			if terminal, ok := block.Terminal.(*IfTerminal); ok {
				test := env.get(terminal.Test.Identifier.Id)
				if test != nil && test.kind == refAccessGuard && refAccessFindSafeBlock(safeBlocks, test.refId) == nil {
					safeBlocks = append(safeBlocks, &refAccessSafeBlock{block: terminal.Fallthrough, ref: test.refId})
				}
			}

			_, isReturn := block.Terminal.(*ReturnTerminal)
			_, isIf := block.Terminal.(*IfTerminal)
			for operand := range EachTerminalOperand(block.Terminal) {
				if !isReturn {
					refAccessValidateNoRefValueAccess(errors, env, operand)
					if !isIf {
						refAccessGuardCheck(errors, operand, env)
					}
				} else {
					// Functions that contain refs may be returned, but not
					// direct ref values.
					refAccessValidateNoDirectRefValueAccess(errors, operand, env)
					refAccessGuardCheck(errors, operand, env)
					returnValues = append(returnValues, env.get(operand.Identifier.Id))
				}
			}
		}

		if errors.HasAnyErrors() {
			return refAccessNoneType()
		}
	}

	Invariant(!env.changed, InvariantOptions{
		Reason: "Ref type environment did not converge",
		Loc:    GeneratedSource,
	})

	var defined []*refAccessType
	for _, t := range returnValues {
		if t != nil {
			defined = append(defined, t)
		}
	}
	return joinRefAccessTypes(defined...)
}

func refAccessFindSafeBlock(safeBlocks []*refAccessSafeBlock, ref int64) *refAccessSafeBlock {
	for _, entry := range safeBlocks {
		if entry.ref == ref {
			return entry
		}
	}
	return nil
}

func refAccessVisitInstruction(fn *HIRFunction, env *refAccessEnv, errors *CompilerError, instr *Instruction, interpolatedAsJsx *JSSet[IdentifierId], safeBlocks *[]*refAccessSafeBlock) {
	switch value := instr.Value.(type) {
	case *JsxExpression, *JsxFragment:
		for operand := range EachInstructionValueOperand(value) {
			refAccessValidateNoDirectRefValueAccess(errors, operand, env)
		}
	case *ComputedLoad:
		refAccessValidateNoDirectRefValueAccess(errors, value.Property, env)
		refAccessVisitLoad(env, instr, value.Object)
	case *PropertyLoad:
		refAccessVisitLoad(env, instr, value.Object)
	case *TypeCastExpression:
		env.set(instr.Lvalue.Identifier.Id, refAccessGetOr(env, value.Value, instr.Lvalue))
	case *LoadContext:
		env.set(instr.Lvalue.Identifier.Id, refAccessGetOr(env, value.Place, instr.Lvalue))
	case *LoadLocal:
		env.set(instr.Lvalue.Identifier.Id, refAccessGetOr(env, value.Place, instr.Lvalue))
	case *StoreContext:
		env.set(value.Lvalue.Place.Identifier.Id, refAccessGetOr(env, value.Value, value.Lvalue.Place))
		env.set(instr.Lvalue.Identifier.Id, refAccessGetOr(env, value.Value, instr.Lvalue))
	case *StoreLocal:
		env.set(value.Lvalue.Place.Identifier.Id, refAccessGetOr(env, value.Value, value.Lvalue.Place))
		env.set(instr.Lvalue.Identifier.Id, refAccessGetOr(env, value.Value, instr.Lvalue))
	case *Destructure:
		objType := env.get(value.Value.Identifier.Id)
		var lookupType *refAccessType
		if objType != nil && objType.kind == refAccessStructure {
			lookupType = objType.value
		}
		if lookupType != nil {
			env.set(instr.Lvalue.Identifier.Id, lookupType)
		} else {
			env.set(instr.Lvalue.Identifier.Id, refTypeOfType(instr.Lvalue))
		}
		for lval := range EachPatternOperand(value.Lvalue.Pattern) {
			if lookupType != nil {
				env.set(lval.Identifier.Id, lookupType)
			} else {
				env.set(lval.Identifier.Id, refTypeOfType(lval))
			}
		}
	case *ObjectMethod:
		refAccessVisitFunction(env, instr, value.LoweredFunc.Func)
	case *FunctionExpression:
		refAccessVisitFunction(env, instr, value.LoweredFunc.Func)
	case *MethodCall:
		refAccessVisitCall(fn, env, errors, instr, value.Property, interpolatedAsJsx)
	case *CallExpression:
		refAccessVisitCall(fn, env, errors, instr, value.Callee, interpolatedAsJsx)
	case *ObjectExpression, *ArrayExpression:
		var types []*refAccessType
		for operand := range EachInstructionValueOperand(value) {
			refAccessValidateNoDirectRefValueAccess(errors, operand, env)
			types = append(types, refAccessOrNone(env.get(operand.Identifier.Id)))
		}
		joined := joinRefAccessTypes(types...)
		if joined.kind == refAccessNone || joined.kind == refAccessGuard || joined.kind == refAccessNullable {
			env.set(instr.Lvalue.Identifier.Id, refAccessNoneType())
		} else {
			env.set(instr.Lvalue.Identifier.Id, &refAccessType{kind: refAccessStructure, value: joined})
		}
	case *PropertyDelete:
		refAccessVisitStore(env, errors, instr, value.Object, nil, nil, safeBlocks, false)
	case *PropertyStore:
		refAccessVisitStore(env, errors, instr, value.Object, nil, value.Value, safeBlocks, true)
	case *ComputedDelete:
		refAccessVisitStore(env, errors, instr, value.Object, value.Property, nil, safeBlocks, false)
	case *ComputedStore:
		refAccessVisitStore(env, errors, instr, value.Object, value.Property, value.Value, safeBlocks, false)
	case *StartMemoize, *FinishMemoize:
	case *LoadGlobal:
		if value.Binding.Name == "undefined" {
			env.set(instr.Lvalue.Identifier.Id, &refAccessType{kind: refAccessNullable})
		}
	case *Primitive:
		if value.Value == nil || value.Value == babel.Undefined {
			env.set(instr.Lvalue.Identifier.Id, &refAccessType{kind: refAccessNullable})
		}
	case *UnaryExpression:
		if value.Operator == "!" {
			t := env.get(value.Value.Identifier.Id)
			if t != nil && t.kind == refAccessRefValue && t.refId != 0 {
				// Record an error suggesting the `if (ref.current == null)`
				// pattern, and record the lvalue as a guard so that the
				// write to the ref gives no second error.
				env.set(instr.Lvalue.Identifier.Id, &refAccessType{kind: refAccessGuard, refId: t.refId})
				errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category:    ErrorCategoryRefs,
					Reason:      "Cannot access refs during render",
					Description: Str(refAccessErrorDescription),
				}).WithDetails(CompilerDiagnosticDetail{
					Kind:    DiagnosticDetailError,
					Loc:     value.Value.Loc,
					Message: Str("Cannot access ref value during render"),
				}, CompilerDiagnosticDetail{
					Kind:    DiagnosticDetailHint,
					Message: Str("To initialize a ref only once, check that the ref is null with the pattern `if (ref.current == null) { ref.current = ... }`"),
				}))
				return
			}
		}
		refAccessValidateNoRefValueAccess(errors, env, value.Value)
	case *BinaryExpression:
		left := env.get(value.Left.Identifier.Id)
		right := env.get(value.Right.Identifier.Id)
		nullish := false
		var refId int64
		if left != nil && left.kind == refAccessRefValue && left.refId != 0 {
			refId = left.refId
		} else if right != nil && right.kind == refAccessRefValue && right.refId != 0 {
			refId = right.refId
		}
		if left != nil && left.kind == refAccessNullable {
			nullish = true
		} else if right != nil && right.kind == refAccessNullable {
			nullish = true
		}
		if refId != 0 && nullish {
			env.set(instr.Lvalue.Identifier.Id, &refAccessType{kind: refAccessGuard, refId: refId})
		} else {
			for operand := range EachInstructionValueOperand(value) {
				refAccessValidateNoRefValueAccess(errors, env, operand)
			}
		}
	default:
		for operand := range EachInstructionValueOperand(value) {
			refAccessValidateNoRefValueAccess(errors, env, operand)
		}
	}
}

// refAccessGetOr is `env.get(place.identifier.id) ?? refTypeOfType(lvalue)`.
func refAccessGetOr(env *refAccessEnv, place, lvalue *Place) *refAccessType {
	if t := env.get(place.Identifier.Id); t != nil {
		return t
	}
	return refTypeOfType(lvalue)
}

func refAccessVisitLoad(env *refAccessEnv, instr *Instruction, object *Place) {
	objType := env.get(object.Identifier.Id)
	var lookupType *refAccessType
	if objType != nil && objType.kind == refAccessStructure {
		lookupType = objType.value
	} else if objType != nil && objType.kind == refAccessRef {
		lookupType = &refAccessType{kind: refAccessRefValue, loc: instr.Loc, refId: objType.refId}
	}
	if lookupType == nil {
		lookupType = refTypeOfType(instr.Lvalue)
	}
	env.set(instr.Lvalue.Identifier.Id, lookupType)
}

// refAccessVisitFunction validates a function expression or object
// method with the environment of the enclosing function. The nested
// validation runs its own iterations, which reset the change flag at the
// start of each; upstream lets that reset clear the changes the enclosing
// function's current iteration has made, so that iteration can end as if
// nothing had changed and the enclosing function stops before its types
// are complete. The flag is restored here, and set when the nested
// validation changed the environment.
func refAccessVisitFunction(env *refAccessEnv, instr *Instruction, inner *HIRFunction) {
	returnType := refAccessNoneType()
	readRefEffect := false
	innerErrors := NewCompilerError()
	outerChanged, changesBefore := env.changed, env.changes
	result := validateNoRefAccessInRenderImpl(inner, env, innerErrors)
	if outerChanged || env.changes != changesBefore {
		env.changed = true
	}
	if !innerErrors.HasAnyErrors() {
		returnType = result
	} else {
		readRefEffect = true
	}
	env.set(instr.Lvalue.Identifier.Id, &refAccessType{
		kind: refAccessStructure,
		fn:   &refFnType{readRefEffect: readRefEffect, returnType: returnType},
	})
}

func refAccessVisitCall(fn *HIRFunction, env *refAccessEnv, errors *CompilerError, instr *Instruction, callee *Place, interpolatedAsJsx *JSSet[IdentifierId]) {
	hookKind := GetHookKindForType(fn.Env, callee.Identifier.Type)
	returnType := refAccessNoneType()
	fnType := env.get(callee.Identifier.Id)
	didError := false
	if fnType != nil && fnType.kind == refAccessStructure && fnType.fn != nil {
		returnType = fnType.fn.returnType
		if fnType.fn.readRefEffect {
			didError = true
			errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category:    ErrorCategoryRefs,
				Reason:      "Cannot access refs during render",
				Description: Str(refAccessErrorDescription),
			}).WithDetails(CompilerDiagnosticDetail{
				Kind:    DiagnosticDetailError,
				Loc:     callee.Loc,
				Message: Str("This function accesses a ref value"),
			}))
		}
	}
	// An instruction that already has an error gets no other.
	if !didError {
		isRefLValue := IsUseRefType(instr.Lvalue.Identifier)
		if isRefLValue || (hookKind != "" && hookKind != HookKindUseState && hookKind != HookKindUseReducer) {
			// Refs and functions that access refs may be passed when the
			// lvalue is a ref (mergeRefs(ref1, ref2)) and to hooks, which
			// are validated for ref safety on their own.
			for operand := range EachInstructionValueOperand(instr.Value) {
				refAccessValidateNoDirectRefValueAccess(errors, operand, env)
			}
		} else if interpolatedAsJsx.Has(instr.Lvalue.Identifier.Id) {
			// The result is a JSX child, as in
			// `<Foo>{renderHelper(ref)}</Foo>`: the function is taken to
			// be a render function that follows the rules.
			for operand := range EachInstructionValueOperand(instr.Value) {
				refAccessValidateNoRefValueAccess(errors, env, operand)
			}
		} else if hookKind == "" && instr.Effects != nil {
			// A function that is not a hook and has known aliasing
			// effects: each effect decides the validation of its place.
			// Each id:kind pair is validated once, to avoid duplicate
			// errors.
			visitedEffects := NewJSSet[string]()
			for _, effect := range instr.Effects {
				var place *Place
				validation := ""
				switch e := effect.(type) {
				case *FreezeEffect:
					place, validation = e.Value, "direct-ref"
				case *MutateEffect:
					place, validation = e.Value, "ref-passed"
				case *MutateTransitiveEffect:
					place, validation = e.Value, "ref-passed"
				case *MutateConditionallyEffect:
					place, validation = e.Value, "ref-passed"
				case *MutateTransitiveConditionallyEffect:
					place, validation = e.Value, "ref-passed"
				case *RenderEffect:
					place, validation = e.Place, "ref-passed"
				case *CaptureEffect:
					place, validation = e.From, "ref-passed"
				case *AliasEffect:
					place, validation = e.From, "ref-passed"
				case *MaybeAliasEffect:
					place, validation = e.From, "ref-passed"
				case *AssignEffect:
					place, validation = e.From, "ref-passed"
				case *CreateFromEffect:
					place, validation = e.From, "ref-passed"
				case *ImmutableCaptureEffect:
					// ImmutableCapture comes from a known signature that
					// freezes the operand (PanResponder.create, which calls
					// no callback during render), or from defaults
					// downgraded because the operand is already frozen
					// (foo(propRef), an unknown function that may access
					// the ref). Only a known signature also gives a Freeze
					// effect of the same operand.
					place = e.From
					isFrozen := false
					for _, other := range instr.Effects {
						if f, ok := other.(*FreezeEffect); ok && f.Value.Identifier.Id == e.From.Identifier.Id {
							isFrozen = true
							break
						}
					}
					if isFrozen {
						validation = "direct-ref"
					} else {
						validation = "ref-passed"
					}
				}
				if place != nil && validation != "" {
					key := strconv.Itoa(int(place.Identifier.Id)) + ":" + validation
					if !visitedEffects.Has(key) {
						visitedEffects.Add(key)
						if validation == "direct-ref" {
							refAccessValidateNoDirectRefValueAccess(errors, place, env)
						} else {
							refAccessValidateNoRefPassedToFunction(errors, env, place, place.Loc)
						}
					}
				}
			}
		} else {
			for operand := range EachInstructionValueOperand(instr.Value) {
				refAccessValidateNoRefPassedToFunction(errors, env, operand, operand.Loc)
			}
		}
	}
	env.set(instr.Lvalue.Identifier.Id, returnType)
}

// refAccessVisitStore handles PropertyDelete, PropertyStore, ComputedDelete
// and ComputedStore; property is nil for the first two and stored is nil
// for the deletes.
func refAccessVisitStore(env *refAccessEnv, errors *CompilerError, instr *Instruction, object, property, stored *Place, safeBlocks *[]*refAccessSafeBlock, isPropertyStore bool) {
	target := env.get(object.Identifier.Id)
	var safe *refAccessSafeBlock
	if isPropertyStore && target != nil && target.kind == refAccessRef {
		safe = refAccessFindSafeBlock(*safeBlocks, target.refId)
	}
	if safe != nil {
		RetainWhere(safeBlocks, func(entry *refAccessSafeBlock, _ int) bool { return entry != safe })
	} else {
		refAccessValidateNoRefUpdate(errors, env, object, instr.Loc)
	}
	if property != nil {
		refAccessValidateNoRefValueAccess(errors, env, property)
	}
	if stored != nil {
		refAccessValidateNoDirectRefValueAccess(errors, stored, env)
		t := env.get(stored.Identifier.Id)
		if t != nil && t.kind == refAccessStructure {
			objectType := t
			if target != nil {
				objectType = joinRefAccessTypes(objectType, target)
			}
			env.set(object.Identifier.Id, objectType)
		}
	}
}

func refAccessDestructure(t *refAccessType) *refAccessType {
	if t != nil && t.kind == refAccessStructure && t.value != nil {
		return refAccessDestructure(t.value)
	}
	return t
}

func refAccessPushError(errors *CompilerError, loc *SourceLocation, message string) {
	errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
		Category:    ErrorCategoryRefs,
		Reason:      "Cannot access refs during render",
		Description: Str(refAccessErrorDescription),
	}).WithDetails(CompilerDiagnosticDetail{
		Kind:    DiagnosticDetailError,
		Loc:     loc,
		Message: Str(message),
	}))
}

// refAccessLocOr is `(type.kind === 'RefValue' && type.loc) || loc`.
func refAccessLocOr(t *refAccessType, loc *SourceLocation) *SourceLocation {
	if t.kind == refAccessRefValue && t.loc != nil {
		return t.loc
	}
	return loc
}

func refAccessGuardCheck(errors *CompilerError, operand *Place, env *refAccessEnv) {
	if t := env.get(operand.Identifier.Id); t != nil && t.kind == refAccessGuard {
		refAccessPushError(errors, operand.Loc, "Cannot access ref value during render")
	}
}

func refAccessValidateNoRefValueAccess(errors *CompilerError, env *refAccessEnv, operand *Place) {
	t := refAccessDestructure(env.get(operand.Identifier.Id))
	if t != nil && (t.kind == refAccessRefValue || (t.kind == refAccessStructure && t.fn != nil && t.fn.readRefEffect)) {
		refAccessPushError(errors, refAccessLocOr(t, operand.Loc), "Cannot access ref value during render")
	}
}

func refAccessValidateNoRefPassedToFunction(errors *CompilerError, env *refAccessEnv, operand *Place, loc *SourceLocation) {
	t := refAccessDestructure(env.get(operand.Identifier.Id))
	if t != nil && (t.kind == refAccessRef || t.kind == refAccessRefValue ||
		(t.kind == refAccessStructure && t.fn != nil && t.fn.readRefEffect)) {
		refAccessPushError(errors, refAccessLocOr(t, loc), "Passing a ref to a function may read its value during render")
	}
}

func refAccessValidateNoRefUpdate(errors *CompilerError, env *refAccessEnv, operand *Place, loc *SourceLocation) {
	t := refAccessDestructure(env.get(operand.Identifier.Id))
	if t != nil && (t.kind == refAccessRef || t.kind == refAccessRefValue) {
		refAccessPushError(errors, refAccessLocOr(t, loc), "Cannot update ref during render")
	}
}

func refAccessValidateNoDirectRefValueAccess(errors *CompilerError, operand *Place, env *refAccessEnv) {
	t := refAccessDestructure(env.get(operand.Identifier.Id))
	if t != nil && t.kind == refAccessRefValue {
		loc := t.loc
		if loc == nil {
			loc = operand.Loc
		}
		refAccessPushError(errors, loc, "Cannot access ref value during render")
	}
}

const refAccessErrorDescription = "React refs are values that are not needed for rendering. Refs should only be accessed " +
	"outside of render, such as in event handlers or effects. " +
	"Accessing a ref value (the `current` property) during render can cause your component " +
	"not to update as expected (https://react.dev/reference/react/useRef)"
