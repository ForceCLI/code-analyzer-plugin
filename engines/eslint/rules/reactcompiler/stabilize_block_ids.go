package reactcompiler

// This file is ReactiveScopes/StabilizeBlockIds.ts.

// StabilizeBlockIds renumbers the labels that breaks, continues and early
// returns refer to from 0, in the order in which they are first seen.
func StabilizeBlockIds(fn *ReactiveFunction) {
	referenced := NewJSSet[BlockId]()
	collect := &stabilizeBlockIdsCollectVisitor{}
	collect.SetSelf(collect)
	VisitReactiveFunction[*JSSet[BlockId]](fn, collect, referenced)

	mappings := NewJSMap[BlockId, BlockId]()
	for blockId := range referenced.All() {
		mappings.Set(blockId, MakeBlockId(mappings.Len()))
	}

	rewrite := &stabilizeBlockIdsRewriteVisitor{}
	rewrite.SetSelf(rewrite)
	VisitReactiveFunction[*JSMap[BlockId, BlockId]](fn, rewrite, mappings)
}

type stabilizeBlockIdsCollectVisitor struct {
	ReactiveVisitorBase[*JSSet[BlockId]]
}

func (v *stabilizeBlockIdsCollectVisitor) VisitScope(scope *ReactiveScopeBlock, state *JSSet[BlockId]) {
	if earlyReturnValue := scope.Scope.EarlyReturnValue; earlyReturnValue != nil {
		state.Add(earlyReturnValue.Label)
	}
	v.TraverseScope(scope, state)
}

func (v *stabilizeBlockIdsCollectVisitor) VisitTerminal(stmt *ReactiveTerminalStatement, state *JSSet[BlockId]) {
	if stmt.Label != nil && !stmt.Label.Implicit {
		state.Add(stmt.Label.Id)
	}
	v.TraverseTerminal(stmt, state)
}

type stabilizeBlockIdsRewriteVisitor struct {
	ReactiveVisitorBase[*JSMap[BlockId, BlockId]]
}

func (v *stabilizeBlockIdsRewriteVisitor) VisitScope(scope *ReactiveScopeBlock, state *JSMap[BlockId, BlockId]) {
	if earlyReturnValue := scope.Scope.EarlyReturnValue; earlyReturnValue != nil {
		rewrittenId := GetOrInsertDefault(state, earlyReturnValue.Label, BlockId(state.Len()))
		earlyReturnValue.Label = MakeBlockId(int(rewrittenId))
	}
	v.TraverseScope(scope, state)
}

func (v *stabilizeBlockIdsRewriteVisitor) VisitTerminal(stmt *ReactiveTerminalStatement, state *JSMap[BlockId, BlockId]) {
	if stmt.Label != nil {
		rewrittenId := GetOrInsertDefault(state, stmt.Label.Id, BlockId(state.Len()))
		stmt.Label.Id = MakeBlockId(int(rewrittenId))
	}
	switch t := stmt.Terminal.(type) {
	case *ReactiveBreakTerminal:
		rewrittenId := GetOrInsertDefault(state, t.Target, BlockId(state.Len()))
		t.Target = MakeBlockId(int(rewrittenId))
	case *ReactiveContinueTerminal:
		rewrittenId := GetOrInsertDefault(state, t.Target, BlockId(state.Len()))
		t.Target = MakeBlockId(int(rewrittenId))
	}
	v.TraverseTerminal(stmt, state)
}
