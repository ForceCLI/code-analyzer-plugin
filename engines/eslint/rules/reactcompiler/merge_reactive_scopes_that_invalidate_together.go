package reactcompiler

import "slices"

// This file is ReactiveScopes/MergeReactiveScopesThatInvalidateTogether.ts.
// Its debug logging is not ported.

// MergeReactiveScopesThatInvalidateTogether reduces the memoization
// overhead by merging scopes that always invalidate together:
//
//   - consecutive scopes in the same block, with only simple instructions
//     between them whose values are last used by the second scope, when the
//     two scopes have the same dependencies or the outputs of the first are
//     the inputs of the second and are of a type that changes whenever its
//     inputs change;
//   - a nested scope whose dependencies equal those of its parent, which is
//     flattened into the parent.
func MergeReactiveScopesThatInvalidateTogether(fn *ReactiveFunction) {
	lastUsageVisitor := &mergeScopesFindLastUsageVisitor{lastUsage: NewJSMap[DeclarationId, InstructionId]()}
	lastUsageVisitor.SetSelf(lastUsageVisitor)
	VisitReactiveFunction[struct{}](fn, lastUsageVisitor, struct{}{})
	transform := &mergeScopesTransform{
		lastUsage:   lastUsageVisitor.lastUsage,
		temporaries: NewJSMap[DeclarationId, DeclarationId](),
	}
	transform.SetSelf(transform)
	VisitReactiveFunction[*JSSet[*ReactiveScopeDependency]](fn, transform, nil)
}

// mergeScopesFindLastUsageVisitor records the last instruction that reads
// each declaration.
type mergeScopesFindLastUsageVisitor struct {
	ReactiveVisitorBase[struct{}]
	lastUsage *JSMap[DeclarationId, InstructionId]
}

func (v *mergeScopesFindLastUsageVisitor) VisitPlace(id InstructionId, place *Place, _ struct{}) {
	lastUsage := id
	if previousUsage, ok := v.lastUsage.Get(place.Identifier.DeclarationId); ok {
		lastUsage = MakeInstructionId(int(max(previousUsage, id)))
	}
	v.lastUsage.Set(place.Identifier.DeclarationId, lastUsage)
}

// mergeScopesTransform's state is the dependencies of the enclosing scope,
// nil (null) outside a scope.
type mergeScopesTransform struct {
	ReactiveTransformBase[*JSSet[*ReactiveScopeDependency]]
	lastUsage   *JSMap[DeclarationId, InstructionId]
	temporaries *JSMap[DeclarationId, DeclarationId]
}

func (t *mergeScopesTransform) TransformScope(scopeBlock *ReactiveScopeBlock, state *JSSet[*ReactiveScopeDependency]) Transformed {
	t.Self.VisitScope(scopeBlock, scopeBlock.Scope.Dependencies)
	if state != nil && mergeScopesAreEqualDependencies(state, scopeBlock.Scope.Dependencies) {
		return Transformed{Kind: TransformReplaceMany, Values: slices.Clone(*scopeBlock.Instructions)}
	}
	return Transformed{Kind: TransformKeep}
}

// mergeScopesMergedScope is a scope block at index from of a block that
// absorbs the statements up to index to (exclusive).
type mergeScopesMergedScope struct {
	block   *ReactiveScopeBlock
	from    int
	to      int
	lvalues *JSSet[DeclarationId]
}

func (t *mergeScopesTransform) VisitBlock(block *ReactiveBlock, state *JSSet[*ReactiveScopeDependency]) {
	// Pass 1: visit the nested blocks, which may merge their scopes.
	t.Self.TraverseBlock(block, state)

	// Pass 2: find the scopes to merge.
	var current *mergeScopesMergedScope
	var merged []*mergeScopesMergedScope
	reset := func() {
		Invariant(current != nil, InvariantOptions{
			Reason: "MergeConsecutiveScopes: expected current scope to be non-null if reset()",
			Loc:    GeneratedSource,
		})
		if current.to > current.from+1 {
			merged = append(merged, current)
		}
		current = nil
	}
	for i := 0; i < len(*block); i++ {
		switch instr := (*block)[i].(type) {
		case *ReactiveTerminalStatement:
			// Scopes are not merged across terminals.
			if current != nil {
				reset()
			}
		case *PrunedReactiveScopeBlock:
			// Scopes are not merged across pruned scopes.
			if current != nil {
				reset()
			}
		case *ReactiveInstructionStatement:
			switch value := instr.Instruction.Value.(type) {
			case *BinaryExpression, *ComputedLoad, *JSXText, *LoadGlobal, *LoadLocal, *Primitive,
				*PropertyLoad, *TemplateLiteral, *UnaryExpression:
				// Simple instructions whose execution may become conditional,
				// as long as their values are used at or before the next
				// scope; otherwise moving them into the scope would make it
				// declare more values.
				if current != nil && instr.Instruction.Lvalue != nil {
					current.lvalues.Add(instr.Instruction.Lvalue.Identifier.DeclarationId)
					if load, ok := value.(*LoadLocal); ok {
						t.temporaries.Set(instr.Instruction.Lvalue.Identifier.DeclarationId, load.Place.Identifier.DeclarationId)
					}
				}
			case *StoreLocal:
				// A const StoreLocal may be in between if the variable is last
				// used at or before the next scope. A reassignment is a side
				// effect that must not become conditional.
				if current != nil {
					if value.Lvalue.Kind == InstructionKindConst {
						for lvalue := range EachInstructionLValue(instr.Instruction) {
							current.lvalues.Add(lvalue.Identifier.DeclarationId)
						}
						source := value.Value.Identifier.DeclarationId
						if temporary, ok := t.temporaries.Get(source); ok {
							source = temporary
						}
						t.temporaries.Set(value.Lvalue.Place.Identifier.DeclarationId, source)
					} else {
						reset()
					}
				}
			default:
				// Other instructions prevent merging.
				if current != nil {
					reset()
				}
			}
		case *ReactiveScopeBlock:
			if current != nil && mergeScopesCanMergeScopes(current.block, instr, t.temporaries) &&
				mergeScopesAreLValuesLastUsedByScope(instr.Scope, current.lvalues, t.lastUsage) {
				currentScope := current.block.Scope
				currentScope.Range.End = MakeInstructionId(int(max(currentScope.Range.End, instr.Scope.Range.End)))
				for key, value := range instr.Scope.Declarations.All() {
					currentScope.Declarations.Set(key, value)
				}
				// Remove the declarations of the earlier scope that are last
				// used at or before the end of the merged scope.
				mergeScopesUpdateScopeDeclarations(currentScope, t.lastUsage)
				current.to = i + 1
				// The values in between are used at or before the merged
				// scope, as checked above.
				current.lvalues.Clear()
				if !mergeScopesIsEligibleForMerging(instr) {
					// The scope just merged does not always invalidate when
					// its inputs change, so nothing more merges into it.
					reset()
				}
			} else {
				if current != nil {
					reset()
				}
				// Only a scope that always invalidates when its inputs change
				// is a candidate for merging.
				if mergeScopesIsEligibleForMerging(instr) {
					current = &mergeScopesMergedScope{block: instr, from: i, to: i + 1, lvalues: NewJSSet[DeclarationId]()}
				}
			}
		default:
			panic("Unexpected instruction kind `" + (*block)[i].ReactiveStatementKind() + "`")
		}
	}
	if current != nil {
		reset()
	}

	// Pass 3: merge the scopes found, if any.
	if len(merged) == 0 {
		return
	}
	var nextInstructions []ReactiveStatement
	index := 0
	for _, entry := range merged {
		if index < entry.from {
			nextInstructions = append(nextInstructions, (*block)[index:entry.from]...)
			index = entry.from
		}
		mergedScope, ok := (*block)[entry.from].(*ReactiveScopeBlock)
		Invariant(ok, InvariantOptions{
			Reason: "MergeConsecutiveScopes: Expected scope starting index to be a scope",
			Loc:    GeneratedSource,
		})
		nextInstructions = append(nextInstructions, mergedScope)
		index++
		for index < entry.to {
			instr := (*block)[index]
			index++
			if scope, ok := instr.(*ReactiveScopeBlock); ok {
				*mergedScope.Instructions = append(*mergedScope.Instructions, *scope.Instructions...)
				mergedScope.Scope.Merged.Add(scope.Scope.Id)
			} else {
				*mergedScope.Instructions = append(*mergedScope.Instructions, instr)
			}
		}
	}
	for index < len(*block) {
		nextInstructions = append(nextInstructions, (*block)[index])
		index++
	}
	*block = append(ReactiveBlock{}, nextInstructions...)
}

// mergeScopesUpdateScopeDeclarations removes the declarations of scope
// that are not used after its range, after the range was extended by a
// merge. A declaration with no recorded use is kept (upstream compares
// undefined, which is never less than a number).
func mergeScopesUpdateScopeDeclarations(scope *ReactiveScope, lastUsage *JSMap[DeclarationId, InstructionId]) {
	for id, decl := range scope.Declarations.All() {
		lastUsedAt, ok := lastUsage.Get(decl.Identifier.DeclarationId)
		if ok && lastUsedAt < scope.Range.End {
			scope.Declarations.Delete(id)
		}
	}
}

// mergeScopesAreLValuesLastUsedByScope reports whether no lvalue is used
// after scope.
func mergeScopesAreLValuesLastUsedByScope(scope *ReactiveScope, lvalues *JSSet[DeclarationId], lastUsage *JSMap[DeclarationId, InstructionId]) bool {
	for lvalue := range lvalues.All() {
		lastUsedAt, ok := lastUsage.Get(lvalue)
		if ok && lastUsedAt >= scope.Range.End {
			return false
		}
	}
	return true
}

func mergeScopesCanMergeScopes(current, next *ReactiveScopeBlock, temporaries *JSMap[DeclarationId, DeclarationId]) bool {
	// Scopes with reassignments are not merged.
	if current.Scope.Reassignments.Len() != 0 || next.Scope.Reassignments.Len() != 0 {
		return false
	}
	// Scopes with the same dependencies are merged.
	if mergeScopesAreEqualDependencies(current.Scope.Dependencies, next.Scope.Dependencies) {
		return true
	}
	// Scopes are merged when the outputs of the first are the inputs of the
	// second and are of a type that changes whenever its inputs change.
	declarationDeps := NewJSSet[*ReactiveScopeDependency]()
	for _, declaration := range current.Scope.Declarations.All() {
		declarationDeps.Add(&ReactiveScopeDependency{
			Identifier: declaration.Identifier,
			Reactive:   true,
			Path:       DependencyPath{},
			Loc:        GeneratedSource,
		})
	}
	if mergeScopesAreEqualDependencies(declarationDeps, next.Scope.Dependencies) {
		return true
	}
	if next.Scope.Dependencies.Len() == 0 {
		return false
	}
	for dep := range next.Scope.Dependencies.All() {
		if len(dep.Path) != 0 || !IsAlwaysInvalidatingType(dep.Identifier.Type) {
			return false
		}
		temporary, hasTemporary := temporaries.Get(dep.Identifier.DeclarationId)
		found := false
		for _, decl := range current.Scope.Declarations.All() {
			if decl.Identifier.DeclarationId == dep.Identifier.DeclarationId ||
				(hasTemporary && decl.Identifier.DeclarationId == temporary) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// IsAlwaysInvalidatingType reports whether a value of the type is new
// each time it is created: arrays, objects, functions and JSX.
func IsAlwaysInvalidatingType(t Type) bool {
	switch t := t.(type) {
	case *ObjectType:
		switch t.ShapeId {
		case BuiltInArrayId, BuiltInObjectId, BuiltInFunctionId, BuiltInJsxId:
			return true
		}
	case *FunctionType:
		return true
	}
	return false
}

func mergeScopesAreEqualDependencies(a, b *JSSet[*ReactiveScopeDependency]) bool {
	if a.Len() != b.Len() {
		return false
	}
	for aValue := range a.All() {
		found := false
		for bValue := range b.All() {
			if aValue.Identifier.DeclarationId == bValue.Identifier.DeclarationId && AreEqualPaths(aValue.Path, bValue.Path) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// mergeScopesIsEligibleForMerging reports whether later scopes may merge
// into the scope: when its outputs always change with its inputs, or when
// it has no dependencies, so its outputs never change.
func mergeScopesIsEligibleForMerging(scopeBlock *ReactiveScopeBlock) bool {
	if scopeBlock.Scope.Dependencies.Len() == 0 {
		return true
	}
	for _, decl := range scopeBlock.Scope.Declarations.All() {
		if IsAlwaysInvalidatingType(decl.Identifier.Type) {
			return true
		}
	}
	return false
}
