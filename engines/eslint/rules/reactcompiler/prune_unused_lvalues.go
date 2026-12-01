package reactcompiler

// This file is ReactiveScopes/PruneTemporaryLValues.ts.

// PruneUnusedLValues sets the lvalue of an instruction to null when it is
// a temporary that no later place reads. The instruction itself stays.
//
// The temporaries are keyed by declaration id, because the lvalue of a
// compound value (ternary, logical, optional) may have another identifier
// id than the phi that later instructions read.
func PruneUnusedLValues(fn *ReactiveFunction) {
	lvalues := map[DeclarationId]*ReactiveInstruction{}
	v := &pruneUnusedLValuesVisitor{}
	v.SetSelf(v)
	VisitReactiveFunction[map[DeclarationId]*ReactiveInstruction](fn, v, lvalues)
	for _, instr := range lvalues {
		instr.Lvalue = nil
	}
}

type pruneUnusedLValuesVisitor struct {
	ReactiveVisitorBase[map[DeclarationId]*ReactiveInstruction]
}

func (v *pruneUnusedLValuesVisitor) VisitPlace(_ InstructionId, place *Place, state map[DeclarationId]*ReactiveInstruction) {
	delete(state, place.Identifier.DeclarationId)
}

func (v *pruneUnusedLValuesVisitor) VisitInstruction(instruction *ReactiveInstruction, state map[DeclarationId]*ReactiveInstruction) {
	v.TraverseInstruction(instruction, state)
	if instruction.Lvalue != nil && instruction.Lvalue.Identifier.Name == nil {
		state[instruction.Lvalue.Identifier.DeclarationId] = instruction
	}
}
