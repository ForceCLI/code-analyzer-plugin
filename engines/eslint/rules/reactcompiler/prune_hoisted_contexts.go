package reactcompiler

// This file is ReactiveScopes/PruneHoistedContexts.ts.

// PruneHoistedContexts removes the DeclareContext instructions that
// lowering emits for hoisted declarations, and turns a let or const
// StoreContext of a variable that a scope declares into a reassignment,
// since codegen declares the scope's variables before the scope.
//
// It throws a Todo error for a reference to a hoisted function
// declaration made before the function is defined: codegen turns
// `function foo() {}` into a `let foo` before the memoized blocks and an
// assignment in the block, so such a reference would read undefined.
func PruneHoistedContexts(fn *ReactiveFunction) {
	v := &pruneHoistedContextsVisitor{}
	v.SetSelf(v)
	VisitReactiveFunction[*pruneHoistedContextsState](fn, v, &pruneHoistedContextsState{
		activeScopes:  EmptyStack[*JSSet[IdentifierId]](),
		uninitialized: map[IdentifierId]*pruneHoistedContextsUninitialized{},
	})
}

type pruneHoistedContextsState struct {
	activeScopes  *Stack[*JSSet[IdentifierId]]
	uninitialized map[IdentifierId]*pruneHoistedContextsUninitialized
}

// pruneHoistedContextsUninitialized is a variable declared by an active
// scope and not yet assigned: kind "unknown-kind", or "func" for a hoisted
// function declaration, with its definition (nil for null).
type pruneHoistedContextsUninitialized struct {
	kind       string
	definition *Place
}

type pruneHoistedContextsVisitor struct {
	ReactiveTransformBase[*pruneHoistedContextsState]
}

func (v *pruneHoistedContextsVisitor) VisitScope(scope *ReactiveScopeBlock, state *pruneHoistedContextsState) {
	state.activeScopes = state.activeScopes.Push(NewJSSet(scope.Scope.Declarations.Keys()...))
	// The variables declared but not yet assigned, which may include
	// function declarations that escape the scope.
	for _, decl := range scope.Scope.Declarations.All() {
		state.uninitialized[decl.Identifier.Id] = &pruneHoistedContextsUninitialized{kind: "unknown-kind"}
	}
	v.TraverseScope(scope, state)
	state.activeScopes = state.activeScopes.Pop()
	for _, decl := range scope.Scope.Declarations.All() {
		delete(state.uninitialized, decl.Identifier.Id)
	}
}

func (v *pruneHoistedContextsVisitor) VisitPlace(_ InstructionId, place *Place, state *pruneHoistedContextsState) {
	maybeHoistedFn := state.uninitialized[place.Identifier.Id]
	if maybeHoistedFn != nil && maybeHoistedFn.kind == "func" && maybeHoistedFn.definition != place {
		ThrowTodo(CompilerErrorDetailOptions{
			Reason: "[PruneHoistedContexts] Rewrite hoisted function references",
			Loc:    place.Loc,
		})
	}
}

func (v *pruneHoistedContextsVisitor) TransformInstruction(instruction *ReactiveInstruction, state *pruneHoistedContextsState) Transformed {
	// Hoisted declarations are removed, to keep the temporal dead zone.
	if declare, ok := instruction.Value.(*DeclareContext); ok {
		if maybeNonHoisted := ConvertHoistedLValueKind(declare.Lvalue.Kind); maybeNonHoisted != "" {
			if _, uninitialized := state.uninitialized[declare.Lvalue.Place.Identifier.Id]; maybeNonHoisted == InstructionKindFunction && uninitialized {
				state.uninitialized[declare.Lvalue.Place.Identifier.Id] = &pruneHoistedContextsUninitialized{kind: "func"}
			}
			return Transformed{Kind: TransformRemove}
		}
	}
	if store, ok := instruction.Value.(*StoreContext); ok && store.Lvalue.Kind != InstructionKindReassign {
		// A let or const that codegen declares before the scope becomes a
		// reassignment.
		lvalueId := store.Lvalue.Place.Identifier.Id
		isDeclaredByScope := state.activeScopes.Find(func(scope *JSSet[IdentifierId]) bool {
			return scope.Has(lvalueId)
		})
		if isDeclaredByScope {
			switch store.Lvalue.Kind {
			case InstructionKindLet, InstructionKindConst:
				store.Lvalue.Kind = InstructionKindReassign
			case InstructionKindFunction:
				if maybeHoistedFn := state.uninitialized[lvalueId]; maybeHoistedFn != nil {
					Invariant(maybeHoistedFn.kind == "func", InvariantOptions{
						Reason: "[PruneHoistedContexts] Unexpected hoisted function",
						Loc:    instruction.Loc,
					})
					maybeHoistedFn.definition = store.Lvalue.Place
					// The assignment is done: references to the function
					// are safe from here on.
					delete(state.uninitialized, lvalueId)
				}
			default:
				ThrowTodo(CompilerErrorDetailOptions{
					Reason:      "[PruneHoistedContexts] Unexpected kind",
					Description: Str("(" + string(store.Lvalue.Kind) + ")"),
					Loc:         instruction.Loc,
				})
			}
		}
	}
	v.Self.VisitInstruction(instruction, state)
	return Transformed{Kind: TransformKeep}
}
