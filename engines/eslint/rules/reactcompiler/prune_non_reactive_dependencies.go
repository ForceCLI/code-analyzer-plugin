package reactcompiler

// This file is ReactiveScopes/PruneNonReactiveDependencies.ts.

// PruneNonReactiveDependencies removes the dependencies of scopes that
// cannot change over time: PropagateScopeDependenciesHIR does not take
// reactivity into account.
func PruneNonReactiveDependencies(fn *ReactiveFunction) {
	reactiveIdentifiers := CollectReactiveIdentifiers(fn)
	v := &pruneNonReactiveDependenciesVisitor{}
	v.SetSelf(v)
	VisitReactiveFunction[*JSSet[IdentifierId]](fn, v, reactiveIdentifiers)
}

type pruneNonReactiveDependenciesVisitor struct {
	ReactiveVisitorBase[*JSSet[IdentifierId]]
}

func (v *pruneNonReactiveDependenciesVisitor) VisitInstruction(instruction *ReactiveInstruction, state *JSSet[IdentifierId]) {
	v.TraverseInstruction(instruction, state)
	lvalue := instruction.Lvalue
	switch value := instruction.Value.(type) {
	case *LoadLocal:
		if lvalue != nil && state.Has(value.Place.Identifier.Id) {
			state.Add(lvalue.Identifier.Id)
		}
	case *StoreLocal:
		if state.Has(value.Value.Identifier.Id) {
			state.Add(value.Lvalue.Place.Identifier.Id)
			if lvalue != nil {
				state.Add(lvalue.Identifier.Id)
			}
		}
	case *Destructure:
		if state.Has(value.Value.Identifier.Id) {
			for place := range EachPatternOperand(value.Lvalue.Pattern) {
				if IsStableType(place.Identifier) {
					continue
				}
				state.Add(place.Identifier.Id)
			}
			if lvalue != nil {
				state.Add(lvalue.Identifier.Id)
			}
		}
	case *PropertyLoad:
		if lvalue != nil && state.Has(value.Object.Identifier.Id) && !IsStableType(lvalue.Identifier) {
			state.Add(lvalue.Identifier.Id)
		}
	case *ComputedLoad:
		if lvalue != nil && (state.Has(value.Object.Identifier.Id) || state.Has(value.Property.Identifier.Id)) {
			state.Add(lvalue.Identifier.Id)
		}
	}
}

func (v *pruneNonReactiveDependenciesVisitor) VisitScope(scopeBlock *ReactiveScopeBlock, state *JSSet[IdentifierId]) {
	v.TraverseScope(scopeBlock, state)
	for dep := range scopeBlock.Scope.Dependencies.All() {
		if !state.Has(dep.Identifier.Id) {
			scopeBlock.Scope.Dependencies.Delete(dep)
		}
	}
	if scopeBlock.Scope.Dependencies.Len() != 0 {
		// A scope with a reactive dependency recomputes its outputs when
		// that dependency changes, so its outputs are reactive too.
		for _, declaration := range scopeBlock.Scope.Declarations.All() {
			state.Add(declaration.Identifier.Id)
		}
		for reassignment := range scopeBlock.Scope.Reassignments.All() {
			state.Add(reassignment.Id)
		}
	}
}
