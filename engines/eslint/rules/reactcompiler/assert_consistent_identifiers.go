package reactcompiler

// This file is HIR/AssertConsistentIdentifiers.ts.

// AssertConsistentIdentifiers checks that every instruction's lvalue is a
// temporary assigned once and that each identifier id has one Identifier
// object.
func AssertConsistentIdentifiers(fn *HIRFunction) {
	identifiers := map[IdentifierId]*Identifier{}
	assignments := map[IdentifierId]bool{}
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			validateConsistentIdentifier(identifiers, phi.Place.Identifier, nil)
			for _, operand := range phi.Operands.All() {
				validateConsistentIdentifier(identifiers, operand.Identifier, nil)
			}
		}
		for _, instr := range block.Instructions {
			if instr.Lvalue.Identifier.Name != nil {
				Invariant(false, InvariantOptions{
					Reason:      "Expected all lvalues to be temporaries",
					Description: Str("Found named lvalue `" + jsObjectString(instr.Lvalue.Identifier.Name) + "`"),
					Loc:         instr.Lvalue.Loc,
				})
			}
			if assignments[instr.Lvalue.Identifier.Id] {
				Invariant(false, InvariantOptions{
					Reason:      "Expected lvalues to be assigned exactly once",
					Description: Str("Found duplicate assignment of '" + PrintPlace(instr.Lvalue) + "'"),
					Loc:         instr.Lvalue.Loc,
				})
			}
			assignments[instr.Lvalue.Identifier.Id] = true
			for operand := range EachInstructionLValue(instr) {
				validateConsistentIdentifier(identifiers, operand.Identifier, operand.Loc)
			}
			for operand := range EachInstructionValueOperand(instr.Value) {
				validateConsistentIdentifier(identifiers, operand.Identifier, operand.Loc)
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			validateConsistentIdentifier(identifiers, operand.Identifier, operand.Loc)
		}
	}
}

// validateConsistentIdentifier is validate(identifiers, identifier, loc);
// loc nil is null.
func validateConsistentIdentifier(identifiers map[IdentifierId]*Identifier, identifier *Identifier, loc *SourceLocation) {
	previous, ok := identifiers[identifier.Id]
	if !ok {
		identifiers[identifier.Id] = identifier
		return
	}
	if loc == nil {
		loc = GeneratedSource
	}
	Invariant(identifier == previous, InvariantOptions{
		Reason:      "Duplicate identifier object",
		Description: Str("Found duplicate identifier object for id " + itoa(int(identifier.Id))),
		Loc:         loc,
	})
}
