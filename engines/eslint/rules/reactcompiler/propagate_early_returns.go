package reactcompiler

// This file is ReactiveScopes/PropagateEarlyReturns.ts.

// PropagateEarlyReturns makes the reactive scopes keep the early returns
// of the source: if a scope returned early on the previous render and its
// inputs have not changed, the function returns the same value again.
//
// For each outermost scope that contains a return, the pass labels the
// scope's statements, adds a new temporary to the scope's declarations
// and assigns it a sentinel at the start of the scope, and replaces each
// return in the scope with an assignment of the returned value to the
// temporary and a break to the label. Codegen then returns the temporary
// after the scope when it is not the sentinel.
func PropagateEarlyReturns(fn *ReactiveFunction) {
	t := &propagateEarlyReturnsTransform{env: fn.Env}
	t.SetSelf(t)
	VisitReactiveFunction[*propagateEarlyReturnsState](fn, t, &propagateEarlyReturnsState{})
}

type propagateEarlyReturnsState struct {
	// withinReactiveScope tells whether the statement is within a scope: a
	// return becomes an assignment and a break only within a scope, and
	// only the outermost scope gets the early return.
	withinReactiveScope bool
	// earlyReturnValue carries the early return found in a scope up to the
	// outermost scope; nil for null.
	earlyReturnValue *EarlyReturnValue
}

type propagateEarlyReturnsTransform struct {
	ReactiveTransformBase[*propagateEarlyReturnsState]
	env *Environment
}

func (t *propagateEarlyReturnsTransform) VisitScope(scopeBlock *ReactiveScopeBlock, parentState *propagateEarlyReturnsState) {
	// An earlier pass may have made the early return already, in other
	// configurations of the compiler.
	if scopeBlock.Scope.EarlyReturnValue != nil {
		return
	}
	innerState := &propagateEarlyReturnsState{
		withinReactiveScope: true,
		earlyReturnValue:    parentState.earlyReturnValue,
	}
	t.Self.TraverseScope(scopeBlock, innerState)

	earlyReturnValue := innerState.earlyReturnValue
	if earlyReturnValue == nil {
		return
	}
	if parentState.withinReactiveScope {
		// Not the outermost scope: keep the early return for the other
		// returns of the outermost scope.
		parentState.earlyReturnValue = earlyReturnValue
		return
	}
	scopeBlock.Scope.EarlyReturnValue = earlyReturnValue
	scopeBlock.Scope.Declarations.Set(earlyReturnValue.Value.Id, &ReactiveScopeDeclaration{
		Identifier: earlyReturnValue.Value,
		Scope:      scopeBlock.Scope,
	})

	instructions := scopeBlock.Instructions
	loc := earlyReturnValue.Loc
	sentinelTemp := CreateTemporaryPlace(t.env, loc)
	symbolTemp := CreateTemporaryPlace(t.env, loc)
	forTemp := CreateTemporaryPlace(t.env, loc)
	argTemp := CreateTemporaryPlace(t.env, loc)
	instruction := func(lvalue *Place, value InstructionValue) ReactiveStatement {
		return &ReactiveInstructionStatement{Instruction: &ReactiveInstruction{
			Id:     MakeInstructionId(0),
			Loc:    loc,
			Lvalue: lvalue,
			Value:  value,
		}}
	}
	scopeBlock.Instructions = NewReactiveBlock(
		instruction(CopyPlace(symbolTemp), &LoadGlobal{
			Binding: NonLocalBinding{Kind: NonLocalGlobal, Name: "Symbol"},
			Loc:     loc,
		}),
		instruction(CopyPlace(forTemp), &PropertyLoad{
			Object:   CopyPlace(symbolTemp),
			Property: MakeStringPropertyLiteral("for"),
			Loc:      loc,
		}),
		instruction(CopyPlace(argTemp), &Primitive{
			Value: EarlyReturnSentinel,
			Loc:   loc,
		}),
		instruction(CopyPlace(sentinelTemp), &MethodCall{
			Receiver: symbolTemp,
			Property: forTemp,
			Args:     []Argument{argTemp},
			Loc:      loc,
		}),
		instruction(nil, &StoreLocal{
			Loc: loc,
			Lvalue: LValue{
				Kind: InstructionKindLet,
				Place: &Place{
					Effect:     EffectConditionallyMutate,
					Loc:        loc,
					Reactive:   true,
					Identifier: earlyReturnValue.Value,
				},
			},
			Value: CopyPlace(sentinelTemp),
		}),
		&ReactiveTerminalStatement{
			Label: &ReactiveLabel{Id: earlyReturnValue.Label, Implicit: false},
			Terminal: &ReactiveLabelTerminal{
				Id:    MakeInstructionId(0),
				Loc:   GeneratedSource,
				Block: instructions,
			},
		},
	)
}

func (t *propagateEarlyReturnsTransform) TransformTerminal(stmt *ReactiveTerminalStatement, state *propagateEarlyReturnsState) Transformed {
	if ret, ok := stmt.Terminal.(*ReactiveReturnTerminal); ok && state.withinReactiveScope {
		loc := ret.Value.Loc
		earlyReturnValue := state.earlyReturnValue
		if earlyReturnValue == nil {
			identifier := CreateTemporaryPlace(t.env, loc).Identifier
			PromoteTemporary(identifier)
			earlyReturnValue = &EarlyReturnValue{
				Label: t.env.NextBlockId(),
				Loc:   loc,
				Value: identifier,
			}
		}
		state.earlyReturnValue = earlyReturnValue
		return Transformed{Kind: TransformReplaceMany, Values: []ReactiveStatement{
			&ReactiveInstructionStatement{Instruction: &ReactiveInstruction{
				Id:     MakeInstructionId(0),
				Loc:    loc,
				Lvalue: nil,
				Value: &StoreLocal{
					Loc: loc,
					Lvalue: LValue{
						Kind: InstructionKindReassign,
						Place: &Place{
							Identifier: earlyReturnValue.Value,
							Effect:     EffectCapture,
							Loc:        loc,
							Reactive:   true,
						},
					},
					Value: ret.Value,
				},
			}},
			&ReactiveTerminalStatement{
				Terminal: &ReactiveBreakTerminal{
					Id:         MakeInstructionId(0),
					Loc:        loc,
					TargetKind: TargetKindLabeled,
					Target:     earlyReturnValue.Label,
				},
			},
		}}
	}
	t.Self.TraverseTerminal(stmt, state)
	return Transformed{Kind: TransformKeep}
}
