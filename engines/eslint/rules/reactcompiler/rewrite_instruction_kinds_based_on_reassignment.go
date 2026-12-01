package reactcompiler

// This file is SSA/RewriteInstructionKindsBasedOnReassignment.ts.

// RewriteInstructionKindsBasedOnReassignment sets the kind of each
// declaration and assignment of a named variable: Const for a variable
// assigned once, Let for the declaration of a variable that is reassigned,
// and Reassign for the later assignments.
func RewriteInstructionKindsBasedOnReassignment(fn *HIRFunction) {
	// The values are the kind fields of the declaring lvalues, which the
	// pass changes when it finds a reassignment.
	declarations := NewJSMap[DeclarationId, *InstructionKind]()
	for _, param := range fn.Params {
		place := argumentPlace(param)
		if place.Identifier.Name != nil {
			kind := InstructionKindLet
			declarations.Set(place.Identifier.DeclarationId, &kind)
		}
	}
	for _, place := range fn.Context {
		if place.Identifier.Name != nil {
			kind := InstructionKindLet
			declarations.Set(place.Identifier.DeclarationId, &kind)
		}
	}
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *DeclareLocal:
				lvalue := &value.Lvalue
				Invariant(!declarations.Has(lvalue.Place.Identifier.DeclarationId), InvariantOptions{
					Reason:      "Expected variable not to be defined prior to declaration",
					Description: Str(PrintPlace(lvalue.Place) + " was already defined"),
					Loc:         lvalue.Place.Loc,
				})
				declarations.Set(lvalue.Place.Identifier.DeclarationId, &lvalue.Kind)
			case *StoreLocal:
				lvalue := &value.Lvalue
				if lvalue.Place.Identifier.Name != nil {
					declaration, ok := declarations.Get(lvalue.Place.Identifier.DeclarationId)
					if !ok {
						Invariant(!declarations.Has(lvalue.Place.Identifier.DeclarationId), InvariantOptions{
							Reason:      "Expected variable not to be defined prior to declaration",
							Description: Str(PrintPlace(lvalue.Place) + " was already defined"),
							Loc:         lvalue.Place.Loc,
						})
						declarations.Set(lvalue.Place.Identifier.DeclarationId, &lvalue.Kind)
						lvalue.Kind = InstructionKindConst
					} else {
						*declaration = InstructionKindLet
						lvalue.Kind = InstructionKindReassign
					}
				}
			case *Destructure:
				lvalue := &value.Lvalue
				var kind InstructionKind
				for place := range EachPatternOperand(lvalue.Pattern) {
					if place.Identifier.Name == nil {
						Invariant(kind == "" || kind == InstructionKindConst, InvariantOptions{
							Reason:      "Expected consistent kind for destructuring",
							Description: Str("other places were `" + nullableKind(kind) + "` but '" + PrintPlace(place) + "' is const"),
							Loc:         place.Loc,
						})
						kind = InstructionKindConst
					} else {
						declaration, ok := declarations.Get(place.Identifier.DeclarationId)
						if !ok {
							Invariant(block.Kind != BlockKindValue, InvariantOptions{
								Reason: "TODO: Handle reassignment in a value block where the original declaration was removed by dead code elimination (DCE)",
								Loc:    place.Loc,
							})
							declarations.Set(place.Identifier.DeclarationId, &lvalue.Kind)
							Invariant(kind == "" || kind == InstructionKindConst, InvariantOptions{
								Reason:      "Expected consistent kind for destructuring",
								Description: Str("Other places were `" + nullableKind(kind) + "` but '" + PrintPlace(place) + "' is const"),
								Loc:         place.Loc,
							})
							kind = InstructionKindConst
						} else {
							Invariant(kind == "" || kind == InstructionKindReassign, InvariantOptions{
								Reason:      "Expected consistent kind for destructuring",
								Description: Str("Other places were `" + nullableKind(kind) + "` but '" + PrintPlace(place) + "' is reassigned"),
								Loc:         place.Loc,
							})
							kind = InstructionKindReassign
							*declaration = InstructionKindLet
						}
					}
				}
				Invariant(kind != "", InvariantOptions{Reason: "Expected at least one operand", Loc: GeneratedSource})
				lvalue.Kind = kind
			case *PostfixUpdate:
				rewriteUpdateDeclarationKind(declarations, value.Lvalue)
			case *PrefixUpdate:
				rewriteUpdateDeclarationKind(declarations, value.Lvalue)
			}
		}
	}
}

func rewriteUpdateDeclarationKind(declarations *JSMap[DeclarationId, *InstructionKind], lvalue *Place) {
	declaration, ok := declarations.Get(lvalue.Identifier.DeclarationId)
	Invariant(ok, InvariantOptions{
		Reason:      "Expected variable to have been defined",
		Description: Str("No declaration for " + PrintPlace(lvalue)),
		Loc:         lvalue.Loc,
	})
	*declaration = InstructionKindLet
}

// nullableKind is a kind in a template literal: "null" for null.
func nullableKind(kind InstructionKind) string {
	if kind == "" {
		return "null"
	}
	return string(kind)
}

// argumentPlace is the place of a parameter or argument: the place itself
// or the place of a spread.
func argumentPlace(arg Argument) *Place {
	switch a := arg.(type) {
	case *Place:
		return a
	case *SpreadPattern:
		return a.Place
	}
	panic("Unexpected argument kind " + arg.ArgumentKind())
}
