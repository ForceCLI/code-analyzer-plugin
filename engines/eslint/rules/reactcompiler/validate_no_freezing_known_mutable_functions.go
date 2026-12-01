package reactcompiler

// This file is Validation/ValidateNoFreezingKnownMutableFunctions.ts.

// ValidateNoFreezingKnownMutableFunctions records an error when a function
// with a known mutation of a context variable (a Mutate or
// MutateTransitive effect, not a conditional one) is passed where a frozen
// value is expected. Example:
//
//	function Component() {
//		const cache = new Map();
//		const onClick = () => {
//			cache.set(...);
//		};
//		useHook(onClick); // error: a mutable value is frozen
//		return <Foo onClick={onClick} />; // error: a mutable value is frozen
//	}
//
// Calling onClick mutates cache, so onClick is as mutable as cache. Unlike
// a receiver of a mutable array, which can choose not to mutate it, the
// receiver of a function cannot know whether calling it mutates something.
func ValidateNoFreezingKnownMutableFunctions(fn *HIRFunction) {
	// The values are the Value places of the Mutate and MutateTransitive
	// effects, which is all that is read of them.
	contextMutationEffects := NewJSMap[IdentifierId, *Place]()

	visitOperand := func(operand *Place) {
		if operand.Effect != EffectFreeze {
			return
		}
		place, ok := contextMutationEffects.Get(operand.Identifier.Id)
		if !ok {
			return
		}
		variable := "a local variable"
		if place != nil && place.Identifier.Name != nil && place.Identifier.Name.Kind == "named" {
			variable = "`" + place.Identifier.Name.Value + "`"
		}
		fn.Env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategoryImmutability,
			Reason:      "Cannot modify local variables after render completes",
			Description: Str("This argument is a function which may reassign or mutate " + variable + " after render, which can cause inconsistent behavior on subsequent renders. Consider using state instead"),
		}).WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailError,
			Loc:     operand.Loc,
			Message: Str("This function may (indirectly) reassign or modify " + variable + " after render"),
		}).WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailError,
			Loc:     place.Loc,
			Message: Str("This modifies " + variable),
		}))
	}

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *LoadLocal:
				if effect, ok := contextMutationEffects.Get(value.Place.Identifier.Id); ok {
					contextMutationEffects.Set(lvalue.Identifier.Id, effect)
				}
			case *StoreLocal:
				if effect, ok := contextMutationEffects.Get(value.Value.Identifier.Id); ok {
					contextMutationEffects.Set(lvalue.Identifier.Id, effect)
					contextMutationEffects.Set(value.Lvalue.Place.Identifier.Id, effect)
				}
			case *FunctionExpression:
				lowered := value.LoweredFunc.Func
				if lowered.AliasingEffects == nil {
					break
				}
				context := NewJSSet[IdentifierId]()
				for _, p := range lowered.Context {
					context.Add(p.Identifier.Id)
				}
			effects:
				for _, effect := range lowered.AliasingEffects {
					var mutated *Place
					switch e := effect.(type) {
					case *MutateEffect:
						mutated = e.Value
					case *MutateTransitiveEffect:
						mutated = e.Value
					case *MutateConditionallyEffect:
						if knownMutation, ok := contextMutationEffects.Get(e.Value.Identifier.Id); ok {
							contextMutationEffects.Set(lvalue.Identifier.Id, knownMutation)
						}
						continue
					case *MutateTransitiveConditionallyEffect:
						if knownMutation, ok := contextMutationEffects.Get(e.Value.Identifier.Id); ok {
							contextMutationEffects.Set(lvalue.Identifier.Id, knownMutation)
						}
						continue
					default:
						continue
					}
					if knownMutation, ok := contextMutationEffects.Get(mutated.Identifier.Id); ok {
						contextMutationEffects.Set(lvalue.Identifier.Id, knownMutation)
					} else if context.Has(mutated.Identifier.Id) && !IsRefOrRefLikeMutableType(mutated.Identifier.Type) {
						contextMutationEffects.Set(lvalue.Identifier.Id, mutated)
						break effects
					}
				}
			default:
				for operand := range EachInstructionValueOperand(value) {
					visitOperand(operand)
				}
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			visitOperand(operand)
		}
	}
}
