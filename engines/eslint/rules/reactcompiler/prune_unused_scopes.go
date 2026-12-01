package reactcompiler

// This file is ReactiveScopes/PruneUnusedScopes.ts.

// PruneUnusedScopes converts the scopes without outputs into pruned
// scopes: those without a return, without reassignments, and whose
// declarations all come from nested scopes.
func PruneUnusedScopes(fn *ReactiveFunction) {
	t := &pruneUnusedScopesTransform{}
	t.SetSelf(t)
	VisitReactiveFunction[*pruneUnusedScopesState](fn, t, &pruneUnusedScopesState{})
}

type pruneUnusedScopesState struct {
	hasReturnStatement bool
}

type pruneUnusedScopesTransform struct {
	ReactiveTransformBase[*pruneUnusedScopesState]
}

func (t *pruneUnusedScopesTransform) VisitTerminal(stmt *ReactiveTerminalStatement, state *pruneUnusedScopesState) {
	t.TraverseTerminal(stmt, state)
	if _, ok := stmt.Terminal.(*ReactiveReturnTerminal); ok {
		state.hasReturnStatement = true
	}
}

func (t *pruneUnusedScopesTransform) TransformScope(scopeBlock *ReactiveScopeBlock, _ *pruneUnusedScopesState) Transformed {
	scopeState := &pruneUnusedScopesState{}
	t.VisitScope(scopeBlock, scopeState)
	if !scopeState.hasReturnStatement && scopeBlock.Scope.Reassignments.Len() == 0 &&
		(scopeBlock.Scope.Declarations.Len() == 0 || !pruneUnusedScopesHasOwnDeclaration(scopeBlock)) {
		return Transformed{Kind: TransformReplace, Value: &PrunedReactiveScopeBlock{
			Scope:        scopeBlock.Scope,
			Instructions: scopeBlock.Instructions,
		}}
	}
	return Transformed{Kind: TransformKeep}
}

// pruneUnusedScopesHasOwnDeclaration reports whether the scope declares a
// value of its own, rather than only values propagated from nested scopes.
func pruneUnusedScopesHasOwnDeclaration(block *ReactiveScopeBlock) bool {
	for _, declaration := range block.Scope.Declarations.All() {
		if declaration.Scope.Id == block.Scope.Id {
			return true
		}
	}
	return false
}
