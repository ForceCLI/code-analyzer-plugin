package reactcompiler

import (
	"slices"
)

// This file is HIR/MergeOverlappingReactiveScopesHIR.ts.

// MergeOverlappingReactiveScopesHIR merges reactive scopes that cannot
// become separate memoization blocks: scopes whose ranges overlap without
// one being nested in the other, scopes with the same range, and an inner
// scope with an outer scope that one of the inner scope's instructions
// mutates. Codegen emits exactly one block per scope and keeps the order
// of instructions, so the scopes must form a tree in which an instruction
// only mutates its innermost active scope.
func MergeOverlappingReactiveScopesHIR(fn *HIRFunction) {
	// All scopes are collected first, because some begin before the first
	// instruction that references them (AlignReactiveScopesToBlockScopesHIR
	// extends them).
	scopesInfo := collectScopeInfo(fn)

	joinedScopes := getOverlappingReactiveScopes(fn, scopesInfo)

	joinedScopes.ForEach(func(scope, groupScope *ReactiveScope) {
		if scope != groupScope {
			groupScope.Range.Start = MakeInstructionId(min(int(groupScope.Range.Start), int(scope.Range.Start)))
			groupScope.Range.End = MakeInstructionId(max(int(groupScope.Range.End), int(scope.Range.End)))
		}
	})
	for place, originalScope := range scopesInfo.placeScopes.All() {
		if nextScope, ok := joinedScopes.Find(originalScope); ok && nextScope != originalScope {
			place.Identifier.Scope = nextScope
		}
	}
}

type scopesAtInstruction struct {
	id     InstructionId
	scopes *JSSet[*ReactiveScope]
}

type mergeScopeInfo struct {
	// scopeStarts and scopeEnds are sorted by descending instruction id,
	// so that the next instruction's scopes are at the end.
	scopeStarts []scopesAtInstruction
	scopeEnds   []scopesAtInstruction
	placeScopes *JSMap[*Place, *ReactiveScope]
}

type mergeTraversalState struct {
	joined       *DisjointSet[*ReactiveScope]
	activeScopes []*ReactiveScope
}

func collectScopeInfo(fn *HIRFunction) *mergeScopeInfo {
	scopeStarts := NewJSMap[InstructionId, *JSSet[*ReactiveScope]]()
	scopeEnds := NewJSMap[InstructionId, *JSSet[*ReactiveScope]]()
	placeScopes := NewJSMap[*Place, *ReactiveScope]()

	collectPlaceScope := func(place *Place) {
		scope := place.Identifier.Scope
		if scope == nil {
			return
		}
		placeScopes.Set(place, scope)
		// Both mutating and non-mutating scopes are recorded, so that scopes
		// of still-mutating values merge with inner scopes that alias those
		// values (nonmutating-capture-in-unsplittable-memo-block). This also
		// merges mutating scopes with the single-instruction scopes of JSX
		// (mutation-within-jsx).
		if scope.Range.Start != scope.Range.End {
			GetOrInsertWith(scopeStarts, scope.Range.Start, func() *JSSet[*ReactiveScope] { return NewJSSet[*ReactiveScope]() }).Add(scope)
			GetOrInsertWith(scopeEnds, scope.Range.End, func() *JSSet[*ReactiveScope] { return NewJSSet[*ReactiveScope]() }).Add(scope)
		}
	}

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			for operand := range EachInstructionLValue(instr) {
				collectPlaceScope(operand)
			}
			for operand := range EachInstructionOperand(instr) {
				collectPlaceScope(operand)
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			collectPlaceScope(operand)
		}
	}

	sortedDescending := func(m *JSMap[InstructionId, *JSSet[*ReactiveScope]]) []scopesAtInstruction {
		var entries []scopesAtInstruction
		for id, scopes := range m.All() {
			entries = append(entries, scopesAtInstruction{id: id, scopes: scopes})
		}
		slices.SortStableFunc(entries, func(a, b scopesAtInstruction) int { return int(b.id) - int(a.id) })
		return entries
	}
	return &mergeScopeInfo{
		scopeStarts: sortedDescending(scopeStarts),
		scopeEnds:   sortedDescending(scopeEnds),
		placeScopes: placeScopes,
	}
}

func visitScopesAtInstructionId(id InstructionId, info *mergeScopeInfo, state *mergeTraversalState) {
	// The scopes that end at this instruction.
	if n := len(info.scopeEnds); n > 0 && info.scopeEnds[n-1].id <= id {
		scopeEndTop := info.scopeEnds[n-1]
		info.scopeEnds = info.scopeEnds[:n-1]

		// The stack of active scopes is ordered by start, so the scopes
		// that end here are matched with it in descending order of start.
		scopesSortedStartDescending := scopeEndTop.scopes.Values()
		slices.SortStableFunc(scopesSortedStartDescending, func(a, b *ReactiveScope) int {
			return int(b.Range.Start) - int(a.Range.Start)
		})
		for _, scope := range scopesSortedStartDescending {
			idx := slices.Index(state.activeScopes, scope)
			if idx != -1 {
				// Every active scope between a completed scope s and the top
				// of the stack started later than s and completes after it.
				if idx != len(state.activeScopes)-1 {
					state.joined.Union(append([]*ReactiveScope{scope}, state.activeScopes[idx+1:]...))
				}
				state.activeScopes = slices.Delete(state.activeScopes, idx, idx+1)
			}
		}
	}

	// The scopes that begin at this instruction are pushed on the stack.
	if n := len(info.scopeStarts); n > 0 && info.scopeStarts[n-1].id <= id {
		scopeStartTop := info.scopeStarts[n-1]
		info.scopeStarts = info.scopeStarts[:n-1]

		scopesSortedEndDescending := scopeStartTop.scopes.Values()
		slices.SortStableFunc(scopesSortedEndDescending, func(a, b *ReactiveScope) int {
			return int(b.Range.End) - int(a.Range.End)
		})
		state.activeScopes = append(state.activeScopes, scopesSortedEndDescending...)
		// Scopes with the same start and end become the same reactive
		// block, so they are merged.
		for i := 1; i < len(scopesSortedEndDescending); i++ {
			prev := scopesSortedEndDescending[i-1]
			curr := scopesSortedEndDescending[i]
			if prev.Range.End == curr.Range.End {
				state.joined.Union([]*ReactiveScope{prev, curr})
			}
		}
	}
}

func visitPlaceForMerging(id InstructionId, place *Place, state *mergeTraversalState) {
	// An instruction that mutates an outer scope flattens all scopes from
	// the top of the stack to the mutated outer scope.
	placeScope := GetPlaceScope(id, place)
	if placeScope != nil && IsMutable(id, place) {
		placeScopeIdx := slices.Index(state.activeScopes, placeScope)
		if placeScopeIdx != -1 && placeScopeIdx != len(state.activeScopes)-1 {
			state.joined.Union(append([]*ReactiveScope{placeScope}, state.activeScopes[placeScopeIdx+1:]...))
		}
	}
}

func getOverlappingReactiveScopes(fn *HIRFunction, context *mergeScopeInfo) *DisjointSet[*ReactiveScope] {
	state := &mergeTraversalState{joined: NewDisjointSet[*ReactiveScope]()}

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			visitScopesAtInstructionId(instr.Id, context, state)
			_, isFunction := instr.Value.(*FunctionExpression)
			_, isObjectMethod := instr.Value.(*ObjectMethod)
			for place := range EachInstructionOperand(instr) {
				if _, isPrimitive := place.Identifier.Type.(*PrimitiveType); (isFunction || isObjectMethod) && isPrimitive {
					continue
				}
				visitPlaceForMerging(instr.Id, place, state)
			}
			for place := range EachInstructionLValue(instr) {
				visitPlaceForMerging(instr.Id, place, state)
			}
		}
		visitScopesAtInstructionId(block.Terminal.GetId(), context, state)
		for place := range EachTerminalOperand(block.Terminal) {
			visitPlaceForMerging(block.Terminal.GetId(), place, state)
		}
	}
	return state.joined
}
