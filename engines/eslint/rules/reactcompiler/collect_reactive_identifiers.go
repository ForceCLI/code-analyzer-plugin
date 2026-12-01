package reactcompiler

// This file is ReactiveScopes/CollectReactiveIdentifiers.ts.

// CollectReactiveIdentifiers returns the identifiers that are reactive,
// from the reactivity that InferReactivePlaces gave the places, and the
// declarations of pruned scopes that are neither primitives nor refs that
// are not reactive.
func CollectReactiveIdentifiers(fn *ReactiveFunction) *JSSet[IdentifierId] {
	v := &collectReactiveIdentifiersVisitor{}
	v.SetSelf(v)
	state := NewJSSet[IdentifierId]()
	VisitReactiveFunction[*JSSet[IdentifierId]](fn, v, state)
	return state
}

type collectReactiveIdentifiersVisitor struct {
	ReactiveVisitorBase[*JSSet[IdentifierId]]
}

// VisitLValue visits lvalues as places, since they can be reactive too.
func (v *collectReactiveIdentifiersVisitor) VisitLValue(id InstructionId, lvalue *Place, state *JSSet[IdentifierId]) {
	v.Self.VisitPlace(id, lvalue, state)
}

// VisitPlace records reactive places. It follows data dependencies only,
// not the control dependencies of a value assigned in branches.
func (v *collectReactiveIdentifiersVisitor) VisitPlace(_ InstructionId, place *Place, state *JSSet[IdentifierId]) {
	if place.Reactive {
		state.Add(place.Identifier.Id)
	}
}

func (v *collectReactiveIdentifiersVisitor) VisitPrunedScope(scopeBlock *PrunedReactiveScopeBlock, state *JSSet[IdentifierId]) {
	v.TraversePrunedScope(scopeBlock, state)
	for id, decl := range scopeBlock.Scope.Declarations.All() {
		if !IsPrimitiveType(decl.Identifier) && !collectReactiveIdentifiersIsStableRefType(decl.Identifier, state) {
			state.Add(id)
		}
	}
}

func collectReactiveIdentifiersIsStableRefType(identifier *Identifier, reactiveIdentifiers *JSSet[IdentifierId]) bool {
	return IsUseRefType(identifier) && !reactiveIdentifiers.Has(identifier.Id)
}
