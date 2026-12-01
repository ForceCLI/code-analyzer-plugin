package reactcompiler

// This file is ReactiveScopes/AssertScopeInstructionsWithinScope.ts.

// AssertScopeInstructionsWithinScopes checks that every place whose scope
// is active at its instruction is inside the block of that scope, when the
// scope has a block: a place after the end of its scope's block means that
// an earlier pass built the scopes wrongly.
func AssertScopeInstructionsWithinScopes(fn *ReactiveFunction) {
	existingScopes := map[ScopeId]bool{}
	find := &findAllScopesVisitor{}
	find.SetSelf(find)
	VisitReactiveFunction[map[ScopeId]bool](fn, find, existingScopes)
	check := &checkInstructionsAgainstScopesVisitor{activeScopes: map[ScopeId]bool{}}
	check.SetSelf(check)
	VisitReactiveFunction[map[ScopeId]bool](fn, check, existingScopes)
}

type findAllScopesVisitor struct {
	ReactiveVisitorBase[map[ScopeId]bool]
}

func (v *findAllScopesVisitor) VisitScope(block *ReactiveScopeBlock, state map[ScopeId]bool) {
	v.TraverseScope(block, state)
	state[block.Scope.Id] = true
}

type checkInstructionsAgainstScopesVisitor struct {
	ReactiveVisitorBase[map[ScopeId]bool]
	activeScopes map[ScopeId]bool
}

func (v *checkInstructionsAgainstScopesVisitor) VisitPlace(id InstructionId, place *Place, state map[ScopeId]bool) {
	scope := GetPlaceScope(id, place)
	if scope != nil && state[scope.Id] && !v.activeScopes[scope.Id] {
		Invariant(false, InvariantOptions{
			Reason:      "Encountered an instruction that should be part of a scope, but where that scope has already completed",
			Description: Str("Instruction [" + itoa(int(id)) + "] is part of scope @" + itoa(int(scope.Id)) + ", but that scope has already completed"),
			Loc:         place.Loc,
		})
	}
}

func (v *checkInstructionsAgainstScopesVisitor) VisitScope(block *ReactiveScopeBlock, state map[ScopeId]bool) {
	v.activeScopes[block.Scope.Id] = true
	v.TraverseScope(block, state)
	delete(v.activeScopes, block.Scope.Id)
}
