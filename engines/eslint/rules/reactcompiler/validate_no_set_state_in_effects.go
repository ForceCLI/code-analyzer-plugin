package reactcompiler

import "fmt"

// This file is Validation/ValidateNoSetStateInEffects.ts.

// ValidateNoSetStateInEffects returns an error for each effect
// (useEffect, useLayoutEffect, useInsertionEffect) whose function calls
// setState synchronously in its body; a setState called in a callback that
// the effect schedules is allowed. It returns nil when there is none.
func ValidateNoSetStateInEffects(fn *HIRFunction, env *Environment) *CompilerError {
	setStateFunctions := NewJSMap[IdentifierId, *Place]()
	errors := NewCompilerError()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *LoadLocal:
				if setStateFunctions.Has(value.Place.Identifier.Id) {
					setStateFunctions.Set(instr.Lvalue.Identifier.Id, value.Place)
				}
			case *StoreLocal:
				if setStateFunctions.Has(value.Value.Identifier.Id) {
					setStateFunctions.Set(value.Lvalue.Place.Identifier.Id, value.Value)
					setStateFunctions.Set(instr.Lvalue.Identifier.Id, value.Value)
				}
			case *FunctionExpression:
				// The operands are a quick test of whether the function
				// refers to a setState.
				if IterableSome(EachInstructionValueOperand(instr.Value), func(operand *Place) bool {
					return IsSetStateType(operand.Identifier) || setStateFunctions.Has(operand.Identifier.Id)
				}) {
					if callee := getSetStateCall(value.LoweredFunc.Func, setStateFunctions, env); callee != nil {
						setStateFunctions.Set(instr.Lvalue.Identifier.Id, callee)
					}
				}
			case *MethodCall, *CallExpression:
				var callee *Place
				var args []Argument
				if call, ok := value.(*MethodCall); ok {
					callee, args = call.Property, call.Args
				} else {
					call := value.(*CallExpression)
					callee, args = call.Callee, call.Args
				}
				if IsUseEffectEventType(callee.Identifier) {
					if len(args) > 0 {
						if arg, ok := args[0].(*Place); ok {
							// An effect event function that calls setState
							// synchronously is followed as a setState
							// function.
							if setState, ok := setStateFunctions.Get(arg.Identifier.Id); ok {
								setStateFunctions.Set(instr.Lvalue.Identifier.Id, setState)
							}
						}
					}
				} else if IsUseEffectHookType(callee.Identifier) || IsUseLayoutEffectHookType(callee.Identifier) || IsUseInsertionEffectHookType(callee.Identifier) {
					if len(args) > 0 {
						if arg, ok := args[0].(*Place); ok {
							if setState, ok := setStateFunctions.Get(arg.Identifier.Id); ok {
								errors.PushDiagnostic(setStateInEffectDiagnostic(env, setState))
							}
						}
					}
				}
			}
		}
	}
	if !errors.HasAnyErrors() {
		return nil
	}
	return errors
}

func setStateInEffectDiagnostic(env *Environment, setState *Place) *CompilerDiagnostic {
	description := "Effects are intended to synchronize state between React and external systems such as manually updating the DOM, state management libraries, or other platform APIs. " +
		"In general, the body of an effect should do one or both of the following:\n" +
		"* Update external systems with the latest state from React.\n" +
		"* Subscribe for updates from some external system, calling setState in a callback function when external state changes.\n\n" +
		"Calling setState synchronously within an effect body causes cascading renders that can hurt performance, and is not recommended. " +
		"(https://react.dev/learn/you-might-not-need-an-effect)"
	if env.Config.EnableVerboseNoSetStateInEffect {
		description = "Effects are intended to synchronize state between React and external systems. " +
			"Calling setState synchronously causes cascading renders that hurt performance.\n\n" +
			"This pattern may indicate one of several issues:\n\n" +
			"**1. Non-local derived data**: If the value being set could be computed from props/state " +
			"but requires data from a parent component, consider restructuring state ownership so the " +
			"derivation can happen during render in the component that owns the relevant state.\n\n" +
			"**2. Derived event pattern**: If you're detecting when a prop changes (e.g., `isPlaying` " +
			"transitioning from false to true), this often indicates the parent should provide an event " +
			"callback (like `onPlay`) instead of just the current state. Request access to the original event.\n\n" +
			"**3. Force update / external sync**: If you're forcing a re-render to sync with an external " +
			"data source (mutable values outside React), use `useSyncExternalStore` to properly subscribe " +
			"to external state changes.\n\n" +
			"See: https://react.dev/learn/you-might-not-need-an-effect"
	}
	return NewCompilerDiagnostic(CompilerDiagnosticOptions{
		Category:    ErrorCategoryEffectSetState,
		Reason:      "Calling setState synchronously within an effect can trigger cascading renders",
		Description: Str(description),
	}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: setState.Loc, Message: Str("Avoid calling setState() directly within an effect")})
}

// getSetStateCall returns the callee of the first call of a setState
// function in fn that runs synchronously, or nil. With
// enableAllowSetStateFromRefsInEffects, a call whose argument is derived
// from a ref makes the result nil, and a call in a block controlled by a
// value derived from a ref is skipped.
func getSetStateCall(fn *HIRFunction, setStateFunctions *JSMap[IdentifierId, *Place], env *Environment) *Place {
	enableAllowSetStateFromRefsInEffects := env.Config.EnableAllowSetStateFromRefsInEffects
	refDerivedValues := NewJSSet[IdentifierId]()

	isDerivedFromRef := func(place *Place) bool {
		return refDerivedValues.Has(place.Identifier.Id) || IsUseRefType(place.Identifier) || IsRefValueType(place.Identifier)
	}

	isRefControlledBlock := func(BlockId) bool { return false }
	if enableAllowSetStateFromRefsInEffects {
		isRefControlledBlock = CreateControlDominators(fn, isDerivedFromRef)
	}

	for _, block := range fn.Body.Blocks.All() {
		if enableAllowSetStateFromRefsInEffects {
			for phi := range block.Phis.All() {
				if isDerivedFromRef(phi.Place) {
					continue
				}
				isPhiDerivedFromRef := false
				for _, operand := range phi.Operands.All() {
					if isDerivedFromRef(operand) {
						isPhiDerivedFromRef = true
						break
					}
				}
				if isPhiDerivedFromRef {
					refDerivedValues.Add(phi.Place.Identifier.Id)
				} else {
					for pred := range phi.Operands.All() {
						if isRefControlledBlock(pred) {
							refDerivedValues.Add(phi.Place.Identifier.Id)
							break
						}
					}
				}
			}
		}
		for _, instr := range block.Instructions {
			if enableAllowSetStateFromRefsInEffects {
				if IterableSome(EachInstructionValueOperand(instr.Value), isDerivedFromRef) {
					for lvalue := range EachInstructionLValue(instr) {
						refDerivedValues.Add(lvalue.Identifier.Id)
					}
					// A value derived from a ref also reaches the operands
					// that the instruction mutates.
					for operand := range EachInstructionValueOperand(instr.Value) {
						switch operand.Effect {
						case EffectCapture, EffectStore, EffectConditionallyMutate, EffectConditionallyMutateIterator, EffectMutate:
							if IsMutable(instr.Id, operand) {
								refDerivedValues.Add(operand.Identifier.Id)
							}
						case EffectFreeze, EffectRead:
						case EffectUnknown:
							Invariant(false, InvariantOptions{Reason: "Unexpected unknown effect", Loc: operand.Loc})
						default:
							// assertExhaustive throws a plain Error, which is
							// not a CompilerError.
							panic(fmt.Errorf("Unexpected effect kind `%s`", operand.Effect))
						}
					}
				}

				if load, ok := instr.Value.(*PropertyLoad); ok && !load.Property.IsNumber && load.Property.String == "current" &&
					(IsUseRefType(load.Object.Identifier) || IsRefValueType(load.Object.Identifier)) {
					refDerivedValues.Add(instr.Lvalue.Identifier.Id)
				}
			}

			switch value := instr.Value.(type) {
			case *LoadLocal:
				if setStateFunctions.Has(value.Place.Identifier.Id) {
					setStateFunctions.Set(instr.Lvalue.Identifier.Id, value.Place)
				}
			case *StoreLocal:
				if setStateFunctions.Has(value.Value.Identifier.Id) {
					setStateFunctions.Set(value.Lvalue.Place.Identifier.Id, value.Value)
					setStateFunctions.Set(instr.Lvalue.Identifier.Id, value.Value)
				}
			case *CallExpression:
				callee := value.Callee
				if !IsSetStateType(callee.Identifier) && !setStateFunctions.Has(callee.Identifier.Id) {
					break
				}
				if enableAllowSetStateFromRefsInEffects {
					var arg *Place
					if len(value.Args) > 0 {
						arg, _ = value.Args[0].(*Place)
					}
					if arg != nil && refDerivedValues.Has(arg.Identifier.Id) {
						// setState is allowed in an effect when the value
						// set is derived from a ref, for example to store
						// layout measurements read from a ref in state.
						return nil
					} else if isRefControlledBlock(block.Id) {
						continue
					}
				}
				return callee
			}
		}
	}
	return nil
}
