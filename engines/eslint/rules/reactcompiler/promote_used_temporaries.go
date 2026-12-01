package reactcompiler

// This file is ReactiveScopes/PromoteUsedTemporaries.ts.

// promoteUsedTemporariesState is the State of upstream: the declarations
// used as JSX tags, the promoted declarations, and the declarations of
// pruned scopes with the scopes active where they were declared and
// whether a place in another scope reads them.
type promoteUsedTemporariesState struct {
	tags     map[DeclarationId]bool
	promoted map[DeclarationId]bool
	pruned   map[DeclarationId]*promoteUsedTemporariesPruned
}

type promoteUsedTemporariesPruned struct {
	activeScopes     []ScopeId
	usedOutsideScope bool
}

// PromoteUsedTemporaries names the temporaries that codegen must declare
// as variables: the dependencies and declarations of scopes, the
// declarations of pruned scopes read in another scope, the parameters,
// and the temporaries whose definition and use an emitted statement
// separates. Then it names every other identifier of the same
// declarations.
func PromoteUsedTemporaries(fn *ReactiveFunction) {
	state := &promoteUsedTemporariesState{
		tags:     map[DeclarationId]bool{},
		promoted: map[DeclarationId]bool{},
		pruned:   map[DeclarationId]*promoteUsedTemporariesPruned{},
	}
	collect := &promoteUsedTemporariesCollectVisitor{}
	collect.SetSelf(collect)
	VisitReactiveFunction[*promoteUsedTemporariesState](fn, collect, state)
	for _, operand := range fn.Params {
		place := promoteUsedTemporariesParamPlace(operand)
		if place.Identifier.Name == nil {
			promoteUsedTemporariesPromoteIdentifier(place.Identifier, state)
		}
	}
	promote := &promoteUsedTemporariesPromoteVisitor{}
	promote.SetSelf(promote)
	VisitReactiveFunction[*promoteUsedTemporariesState](fn, promote, state)

	interposed := newPromoteUsedTemporariesInterposedVisitor(state, fn.Params)
	VisitReactiveFunction[map[IdentifierId]*promoteUsedTemporariesInterposed](fn, interposed, map[IdentifierId]*promoteUsedTemporariesInterposed{})

	all := &promoteUsedTemporariesAllInstancesVisitor{}
	all.SetSelf(all)
	VisitReactiveFunction[*promoteUsedTemporariesState](fn, all, state)
}

func promoteUsedTemporariesParamPlace(param Argument) *Place {
	switch p := param.(type) {
	case *Place:
		return p
	case *SpreadPattern:
		return p.Place
	}
	panic("unexpected parameter kind")
}

func promoteUsedTemporariesPromoteIdentifier(identifier *Identifier, state *promoteUsedTemporariesState) {
	Invariant(identifier.Name == nil, InvariantOptions{
		Reason: "promoteTemporary: Expected to be called only for temporary variables",
		Loc:    GeneratedSource,
	})
	if state.tags[identifier.DeclarationId] {
		PromoteTemporaryJsxTag(identifier)
	} else {
		PromoteTemporary(identifier)
	}
	state.promoted[identifier.DeclarationId] = true
}

// promoteUsedTemporariesPromoteVisitor is PromoteTemporaries (phase 2):
// it promotes the identifiers used where a named variable is required.
type promoteUsedTemporariesPromoteVisitor struct {
	ReactiveVisitorBase[*promoteUsedTemporariesState]
}

func (v *promoteUsedTemporariesPromoteVisitor) VisitScope(scopeBlock *ReactiveScopeBlock, state *promoteUsedTemporariesState) {
	for dep := range scopeBlock.Scope.Dependencies.All() {
		if dep.Identifier.Name == nil {
			promoteUsedTemporariesPromoteIdentifier(dep.Identifier, state)
		}
	}
	// Every output is promoted (and memoized), whether or not another
	// computation or the return value uses it.
	for _, declaration := range scopeBlock.Scope.Declarations.All() {
		if declaration.Identifier.Name == nil {
			promoteUsedTemporariesPromoteIdentifier(declaration.Identifier, state)
		}
	}
	v.TraverseScope(scopeBlock, state)
}

func (v *promoteUsedTemporariesPromoteVisitor) VisitPrunedScope(scopeBlock *PrunedReactiveScopeBlock, state *promoteUsedTemporariesState) {
	for _, declaration := range scopeBlock.Scope.Declarations.All() {
		if declaration.Identifier.Name == nil {
			if pruned := state.pruned[declaration.Identifier.DeclarationId]; pruned != nil && pruned.usedOutsideScope {
				promoteUsedTemporariesPromoteIdentifier(declaration.Identifier, state)
			}
		}
	}
	v.TraversePrunedScope(scopeBlock, state)
}

func (v *promoteUsedTemporariesPromoteVisitor) VisitParam(place *Place, state *promoteUsedTemporariesState) {
	if place.Identifier.Name == nil {
		promoteUsedTemporariesPromoteIdentifier(place.Identifier, state)
	}
}

func (v *promoteUsedTemporariesPromoteVisitor) VisitValue(id InstructionId, value ReactiveValue, state *promoteUsedTemporariesState) {
	v.TraverseValue(id, value, state)
	switch val := value.(type) {
	case *FunctionExpression:
		v.VisitHirFunction(val.LoweredFunc.Func, state)
	case *ObjectMethod:
		v.VisitHirFunction(val.LoweredFunc.Func, state)
	}
}

// promoteUsedTemporariesAllInstancesVisitor is
// PromoteAllInstancedOfPromotedTemporaries (phase 3): it promotes every
// other identifier of the promoted declarations.
type promoteUsedTemporariesAllInstancesVisitor struct {
	ReactiveVisitorBase[*promoteUsedTemporariesState]
}

func (v *promoteUsedTemporariesAllInstancesVisitor) VisitPlace(_ InstructionId, place *Place, state *promoteUsedTemporariesState) {
	if place.Identifier.Name == nil && state.promoted[place.Identifier.DeclarationId] {
		promoteUsedTemporariesPromoteIdentifier(place.Identifier, state)
	}
}

func (v *promoteUsedTemporariesAllInstancesVisitor) VisitLValue(id InstructionId, lvalue *Place, state *promoteUsedTemporariesState) {
	v.VisitPlace(id, lvalue, state)
}

func (v *promoteUsedTemporariesAllInstancesVisitor) traverseScopeIdentifiers(scope *ReactiveScope, state *promoteUsedTemporariesState) {
	for _, decl := range scope.Declarations.All() {
		if decl.Identifier.Name == nil && state.promoted[decl.Identifier.DeclarationId] {
			promoteUsedTemporariesPromoteIdentifier(decl.Identifier, state)
		}
	}
	for dep := range scope.Dependencies.All() {
		if dep.Identifier.Name == nil && state.promoted[dep.Identifier.DeclarationId] {
			promoteUsedTemporariesPromoteIdentifier(dep.Identifier, state)
		}
	}
	for reassignment := range scope.Reassignments.All() {
		if reassignment.Name == nil && state.promoted[reassignment.DeclarationId] {
			promoteUsedTemporariesPromoteIdentifier(reassignment, state)
		}
	}
}

func (v *promoteUsedTemporariesAllInstancesVisitor) VisitScope(scope *ReactiveScopeBlock, state *promoteUsedTemporariesState) {
	v.TraverseScope(scope, state)
	v.traverseScopeIdentifiers(scope.Scope, state)
}

func (v *promoteUsedTemporariesAllInstancesVisitor) VisitPrunedScope(scopeBlock *PrunedReactiveScopeBlock, state *promoteUsedTemporariesState) {
	v.TraversePrunedScope(scopeBlock, state)
	v.traverseScopeIdentifiers(scopeBlock.Scope, state)
}

// promoteUsedTemporariesCollectVisitor is CollectPromotableTemporaries
// (phase 1): it finds the declarations of pruned scopes that are read in
// another scope and the identifiers used as JSX tags, which are promoted
// with another prefix.
type promoteUsedTemporariesCollectVisitor struct {
	ReactiveVisitorBase[*promoteUsedTemporariesState]
	activeScopes []ScopeId
}

func (v *promoteUsedTemporariesCollectVisitor) VisitPlace(_ InstructionId, place *Place, state *promoteUsedTemporariesState) {
	if len(v.activeScopes) != 0 {
		if prunedPlace, ok := state.pruned[place.Identifier.DeclarationId]; ok {
			current := v.activeScopes[len(v.activeScopes)-1]
			found := false
			for _, s := range prunedPlace.activeScopes {
				if s == current {
					found = true
					break
				}
			}
			if !found {
				prunedPlace.usedOutsideScope = true
			}
		}
	}
}

func (v *promoteUsedTemporariesCollectVisitor) VisitValue(id InstructionId, value ReactiveValue, state *promoteUsedTemporariesState) {
	v.TraverseValue(id, value, state)
	if jsx, ok := value.(*JsxExpression); ok {
		if tag, ok := jsx.Tag.(*Place); ok {
			state.tags[tag.Identifier.DeclarationId] = true
		}
	}
}

func (v *promoteUsedTemporariesCollectVisitor) VisitPrunedScope(scopeBlock *PrunedReactiveScopeBlock, state *promoteUsedTemporariesState) {
	for _, decl := range scopeBlock.Scope.Declarations.All() {
		state.pruned[decl.Identifier.DeclarationId] = &promoteUsedTemporariesPruned{
			activeScopes:     append([]ScopeId{}, v.activeScopes...),
			usedOutsideScope: false,
		}
	}
	v.Self.VisitBlock(scopeBlock.Instructions, state)
}

func (v *promoteUsedTemporariesCollectVisitor) VisitScope(scopeBlock *ReactiveScopeBlock, state *promoteUsedTemporariesState) {
	v.activeScopes = append(v.activeScopes, scopeBlock.Scope.Id)
	v.TraverseScope(scopeBlock, state)
	v.activeScopes = v.activeScopes[:len(v.activeScopes)-1]
}

// promoteUsedTemporariesInterposed is an entry of InterState: a temporary
// and whether an emitted statement follows its definition.
type promoteUsedTemporariesInterposed struct {
	identifier     *Identifier
	needsPromotion bool
}

// promoteUsedTemporariesInterposedVisitor is PromoteInterposedTemporaries.
// Codegen emits a temporary that is not promoted at its use, not at its
// definition. If an instruction emitted as a statement comes between the
// two, emitting the temporary at its use would move it after that
// statement, which may change what it reads; such temporaries are
// promoted when a use follows the statement.
type promoteUsedTemporariesInterposedVisitor struct {
	ReactiveVisitorBase[map[IdentifierId]*promoteUsedTemporariesInterposed]
	promotable *promoteUsedTemporariesState
	consts     map[IdentifierId]bool
	globals    map[IdentifierId]bool
}

func newPromoteUsedTemporariesInterposedVisitor(promotable *promoteUsedTemporariesState, params []Argument) *promoteUsedTemporariesInterposedVisitor {
	v := &promoteUsedTemporariesInterposedVisitor{
		promotable: promotable,
		consts:     map[IdentifierId]bool{},
		globals:    map[IdentifierId]bool{},
	}
	v.SetSelf(v)
	for _, param := range params {
		switch p := param.(type) {
		case *Place:
			v.consts[p.Identifier.Id] = true
		case *SpreadPattern:
			v.consts[p.Place.Identifier.Id] = true
		}
	}
	return v
}

func (v *promoteUsedTemporariesInterposedVisitor) VisitPlace(_ InstructionId, place *Place, state map[IdentifierId]*promoteUsedTemporariesInterposed) {
	if promo, ok := state[place.Identifier.Id]; ok {
		identifier := promo.identifier
		if promo.needsPromotion && identifier.Name == nil && !v.consts[identifier.Id] {
			promoteUsedTemporariesPromoteIdentifier(identifier, v.promotable)
		}
	}
}

func promoteUsedTemporariesIsConstLike(kind InstructionKind) bool {
	return kind == InstructionKindConst || kind == InstructionKindHoistedConst
}

func (v *promoteUsedTemporariesInterposedVisitor) VisitInstruction(instruction *ReactiveInstruction, state map[IdentifierId]*promoteUsedTemporariesInterposed) {
	for lval := range EachInstructionValueLValue(instruction.Value) {
		Invariant(lval.Identifier.Name != nil, InvariantOptions{
			Reason: "PromoteInterposedTemporaries: Assignment targets not expected to be temporaries",
			Loc:    instruction.Loc,
		})
	}

	switch value := instruction.Value.(type) {
	case *CallExpression, *MethodCall, *Await, *PropertyStore, *PropertyDelete, *ComputedStore,
		*ComputedDelete, *PostfixUpdate, *PrefixUpdate, *StoreLocal, *StoreContext, *StoreGlobal, *Destructure:
		constStore := false
		switch val := value.(type) {
		case *StoreContext:
			if promoteUsedTemporariesIsConstLike(val.Lvalue.Kind) {
				// A const cannot change between its load and its use.
				v.consts[val.Lvalue.Place.Identifier.Id] = true
				constStore = true
			}
		case *StoreLocal:
			if promoteUsedTemporariesIsConstLike(val.Lvalue.Kind) {
				v.consts[val.Lvalue.Place.Identifier.Id] = true
				constStore = true
			}
		case *Destructure:
			if promoteUsedTemporariesIsConstLike(val.Lvalue.Kind) {
				for ident := range EachPatternOperand(val.Lvalue.Pattern) {
					v.consts[ident.Identifier.Id] = true
				}
				constStore = true
			}
		case *MethodCall:
			// The property of a method call is treated as a const, so that
			// it is not promoted.
			v.consts[val.Property.Identifier.Id] = true
		}

		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
		if !constStore && (instruction.Lvalue == nil || instruction.Lvalue.Identifier.Name != nil) {
			// This instruction is emitted as a statement, which may mutate
			// the values of the temporaries defined before it: they need
			// promotion if a use follows.
			for _, promo := range state {
				promo.needsPromotion = true
			}
		}
		if instruction.Lvalue != nil && instruction.Lvalue.Identifier.Name == nil {
			state[instruction.Lvalue.Identifier.Id] = &promoteUsedTemporariesInterposed{identifier: instruction.Lvalue.Identifier}
		}
	case *DeclareContext:
		if promoteUsedTemporariesIsConstLike(value.Lvalue.Kind) {
			v.consts[value.Lvalue.Place.Identifier.Id] = true
		}
		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
	case *DeclareLocal:
		if promoteUsedTemporariesIsConstLike(value.Lvalue.Kind) {
			v.consts[value.Lvalue.Place.Identifier.Id] = true
		}
		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
	case *LoadContext, *LoadLocal:
		var loaded *Place
		if l, ok := value.(*LoadContext); ok {
			loaded = l.Place
		} else {
			loaded = value.(*LoadLocal).Place
		}
		if instruction.Lvalue != nil && instruction.Lvalue.Identifier.Name == nil {
			if v.consts[loaded.Identifier.Id] {
				v.consts[instruction.Lvalue.Identifier.Id] = true
			}
			state[instruction.Lvalue.Identifier.Id] = &promoteUsedTemporariesInterposed{identifier: instruction.Lvalue.Identifier}
		}
		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
	case *PropertyLoad, *ComputedLoad:
		var object *Place
		if l, ok := value.(*PropertyLoad); ok {
			object = l.Object
		} else {
			object = value.(*ComputedLoad).Object
		}
		if instruction.Lvalue != nil {
			if v.globals[object.Identifier.Id] {
				v.globals[instruction.Lvalue.Identifier.Id] = true
				v.consts[instruction.Lvalue.Identifier.Id] = true
			}
			if instruction.Lvalue.Identifier.Name == nil {
				state[instruction.Lvalue.Identifier.Id] = &promoteUsedTemporariesInterposed{identifier: instruction.Lvalue.Identifier}
			}
		}
		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
	case *LoadGlobal:
		if instruction.Lvalue != nil {
			v.globals[instruction.Lvalue.Identifier.Id] = true
		}
		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
	default:
		v.ReactiveVisitorBase.VisitInstruction(instruction, state)
	}
}
