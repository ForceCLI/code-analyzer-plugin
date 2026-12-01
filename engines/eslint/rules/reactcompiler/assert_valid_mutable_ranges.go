package reactcompiler

// This file is HIR/AssertValidMutableRanges.ts. Lint mode does not run it
// (assertValidMutableRanges is false); it is ported for the option.

// AssertValidMutableRanges checks that every mutable range, and the range
// of every scope, is empty ([0:0]) or ends after it starts.
func AssertValidMutableRanges(fn *HIRFunction) {
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			passVisitMutableRange(phi.Place, "phi for block bb"+itoa(int(block.Id)))
			for pred, operand := range phi.Operands.All() {
				passVisitMutableRange(operand, "phi predecessor bb"+itoa(int(pred))+" for block bb"+itoa(int(block.Id)))
			}
		}
		for _, instr := range block.Instructions {
			for operand := range EachInstructionLValue(instr) {
				passVisitMutableRange(operand, "instruction ["+itoa(int(instr.Id))+"]")
			}
			for operand := range EachInstructionOperand(instr) {
				passVisitMutableRange(operand, "instruction ["+itoa(int(instr.Id))+"]")
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			passVisitMutableRange(operand, "terminal ["+itoa(int(block.Terminal.GetId()))+"]")
		}
	}
}

func passVisitMutableRange(place *Place, description string) {
	passValidateMutableRange(place, place.Identifier.MutableRange, description)
	if place.Identifier.Scope != nil {
		passValidateMutableRange(place, place.Identifier.Scope.Range, description)
	}
}

func passValidateMutableRange(place *Place, r *MutableRange, description string) {
	if (r.Start == 0 && r.End == 0) || r.End > r.Start {
		return
	}
	Invariant(false, InvariantOptions{
		Reason:      "Invalid mutable range: [" + itoa(int(r.Start)) + ":" + itoa(int(r.End)) + "]",
		Description: Str(PrintPlace(place) + " in " + description),
		Loc:         place.Loc,
	})
}
