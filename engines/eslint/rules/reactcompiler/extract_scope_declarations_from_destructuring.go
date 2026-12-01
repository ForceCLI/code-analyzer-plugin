package reactcompiler

// This file is ReactiveScopes/ExtractScopeDeclarationsFromDestructuring.ts.

// ExtractScopeDeclarationsFromDestructuring rewrites a destructuring that
// declares some variables and assigns others that are already declared
// (for example by a scope, which declares its outputs before its block):
// the assigned ones are destructured into new promoted temporaries, and a
// StoreLocal after the destructuring reassigns each variable from its
// temporary. A destructuring that only assigns becomes a reassignment.
func ExtractScopeDeclarationsFromDestructuring(fn *ReactiveFunction) {
	state := &extractScopeDeclarationsState{env: fn.Env, declared: map[DeclarationId]bool{}}
	for _, param := range fn.Params {
		var place *Place
		switch p := param.(type) {
		case *Place:
			place = p
		case *SpreadPattern:
			place = p.Place
		}
		state.declared[place.Identifier.DeclarationId] = true
	}
	v := &extractScopeDeclarationsVisitor{}
	v.SetSelf(v)
	VisitReactiveFunction[*extractScopeDeclarationsState](fn, v, state)
}

// extractScopeDeclarationsState holds the declarations seen so far, by
// declaration id, so that a later destructuring of one becomes a
// reassignment.
type extractScopeDeclarationsState struct {
	env      *Environment
	declared map[DeclarationId]bool
}

type extractScopeDeclarationsVisitor struct {
	ReactiveTransformBase[*extractScopeDeclarationsState]
}

func (v *extractScopeDeclarationsVisitor) VisitScope(scope *ReactiveScopeBlock, state *extractScopeDeclarationsState) {
	for _, declaration := range scope.Scope.Declarations.All() {
		state.declared[declaration.Identifier.DeclarationId] = true
	}
	v.TraverseScope(scope, state)
}

func (v *extractScopeDeclarationsVisitor) TransformInstruction(instruction *ReactiveInstruction, state *extractScopeDeclarationsState) Transformed {
	v.Self.VisitInstruction(instruction, state)

	instructionsToProcess := []*ReactiveInstruction{instruction}
	result := Transformed{Kind: TransformKeep}

	if destructure, ok := instruction.Value.(*Destructure); ok {
		if transformed := extractScopeDeclarationsTransformDestructuring(state, instruction, destructure); transformed != nil {
			instructionsToProcess = transformed
			values := make([]ReactiveStatement, len(transformed))
			for i, instr := range transformed {
				values[i] = &ReactiveInstructionStatement{Instruction: instr}
			}
			result = Transformed{Kind: TransformReplaceMany, Values: values}
		}
	}

	for _, instr := range instructionsToProcess {
		for place, kind := range EachInstructionLValueWithKind(instr) {
			if kind != InstructionKindReassign {
				state.declared[place.Identifier.DeclarationId] = true
			}
		}
	}
	return result
}

func extractScopeDeclarationsTransformDestructuring(state *extractScopeDeclarationsState, instr *ReactiveInstruction, destructure *Destructure) []*ReactiveInstruction {
	reassigned := map[IdentifierId]bool{}
	hasDeclaration := false
	for place := range EachPatternOperand(destructure.Lvalue.Pattern) {
		if state.declared[place.Identifier.DeclarationId] {
			reassigned[place.Identifier.Id] = true
		} else {
			hasDeclaration = true
		}
	}
	if !hasDeclaration {
		destructure.Lvalue.Kind = InstructionKindReassign
		return nil
	}
	// A mix of declarations and reassignments: destructure the reassigned
	// places into temporaries and assign each in its own instruction.
	instructions := []*ReactiveInstruction{}
	renamed := NewJSMap[*Place, *Place]()
	MapPatternOperands(destructure.Lvalue.Pattern, func(place *Place) *Place {
		if !reassigned[place.Identifier.Id] {
			return place
		}
		temporary := ClonePlaceToTemporary(state.env, place)
		PromoteTemporary(temporary.Identifier)
		renamed.Set(place, temporary)
		return temporary
	})
	instructions = append(instructions, instr)
	for original, temporary := range renamed.All() {
		instructions = append(instructions, &ReactiveInstruction{
			Id:     instr.Id,
			Lvalue: nil,
			Value: &StoreLocal{
				Lvalue: LValue{Kind: InstructionKindReassign, Place: original},
				Value:  temporary,
				Type:   nil,
				Loc:    destructure.Loc,
			},
			Loc: instr.Loc,
		})
	}
	return instructions
}
