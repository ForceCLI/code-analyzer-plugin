package reactcompiler

import "strconv"

// This file is ReactiveScopes/InferReactiveScopeVariables.ts.

// InferReactiveScopeVariables groups the identifiers that are mutated
// together into reactive scopes: identifiers whose mutable ranges are
// connected by an instruction share one scope, whose range spans theirs,
// and each identifier's mutable range becomes its scope's range.
func InferReactiveScopeVariables(fn *HIRFunction) {
	scopeIdentifiers := FindDisjointMutableValues(fn)

	// The scope of each set, keyed by the set's root.
	scopes := NewJSMap[*Identifier, *ReactiveScope]()
	scopeIdentifiers.ForEach(func(identifier, groupIdentifier *Identifier) {
		scope, ok := scopes.Get(groupIdentifier)
		if !ok {
			scope = &ReactiveScope{
				Id:            fn.Env.NextScopeId(),
				Range:         identifier.MutableRange,
				Dependencies:  NewJSSet[*ReactiveScopeDependency](),
				Declarations:  NewJSMap[IdentifierId, *ReactiveScopeDeclaration](),
				Reassignments: NewJSSet[*Identifier](),
				Merged:        NewJSSet[ScopeId](),
				Loc:           identifier.Loc,
			}
			scopes.Set(groupIdentifier, scope)
		} else {
			if scope.Range.Start == 0 {
				scope.Range.Start = identifier.MutableRange.Start
			} else if identifier.MutableRange.Start != 0 {
				scope.Range.Start = MakeInstructionId(min(int(scope.Range.Start), int(identifier.MutableRange.Start)))
			}
			scope.Range.End = MakeInstructionId(max(int(scope.Range.End), int(identifier.MutableRange.End)))
			scope.Loc = mergeLocation(scope.Loc, identifier.Loc)
		}
		identifier.Scope = scope
		identifier.MutableRange = scope.Range
	})

	maxInstruction := 0
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			maxInstruction = int(MakeInstructionId(max(maxInstruction, int(instr.Id))))
		}
		maxInstruction = int(MakeInstructionId(max(maxInstruction, int(block.Terminal.GetId()))))
	}

	for _, scope := range scopes.All() {
		if scope.Range.Start == 0 || scope.Range.End == 0 || maxInstruction == 0 || int(scope.Range.End) > maxInstruction+1 {
			logPipelineValue(fn.Env, CompilerPipelineValue{Kind: "hir", Name: "InferReactiveScopeVariables (invalid scope)", HIR: fn})
			Invariant(false, InvariantOptions{
				Reason: "Invalid mutable range for scope",
				Description: Str("Scope @" + strconv.Itoa(int(scope.Id)) + " has range [" + strconv.Itoa(int(scope.Range.Start)) + ":" +
					strconv.Itoa(int(scope.Range.End)) + "] but the valid range is [1:" + strconv.Itoa(maxInstruction+1) + "]"),
				Loc: GeneratedSource,
			})
		}
	}
}

// mergeLocation is the smallest location that spans both locations; a
// location without an offset (hermes-parser gives none) makes the
// merged offset unknown, as Math.min of undefined is NaN upstream.
func mergeLocation(l, r *SourceLocation) *SourceLocation {
	if l.IsGenerated() {
		return r
	} else if r.IsGenerated() {
		return l
	}
	hasIndex := l.Start.HasIndex && r.Start.HasIndex
	return &SourceLocation{
		Filename:       l.Filename,
		IdentifierName: l.IdentifierName,
		Start: Position{
			Index:    min(l.Start.Index, r.Start.Index),
			HasIndex: hasIndex,
			Line:     min(l.Start.Line, r.Start.Line),
			Column:   min(l.Start.Column, r.Start.Column),
		},
		End: Position{
			Index:    max(l.End.Index, r.End.Index),
			HasIndex: l.End.HasIndex && r.End.HasIndex,
			Line:     max(l.End.Line, r.End.Line),
			Column:   max(l.End.Column, r.End.Column),
		},
	}
}

// IsMutable reports whether the place is mutable at the instruction.
func IsMutable(id InstructionId, place *Place) bool {
	return InRange(id, place.Identifier.MutableRange)
}

// InRange reports whether the instruction is in the range.
func InRange(id InstructionId, r *MutableRange) bool {
	return id >= r.Start && id < r.End
}

func mayAllocate(instruction *Instruction) bool {
	switch value := instruction.Value.(type) {
	case *Destructure:
		return DoesPatternContainSpreadElement(value.Lvalue.Pattern)
	case *PostfixUpdate, *PrefixUpdate, *Await, *DeclareLocal, *DeclareContext, *StoreLocal, *LoadGlobal,
		*MetaProperty, *TypeCastExpression, *LoadLocal, *LoadContext, *StoreContext, *PropertyDelete,
		*ComputedLoad, *ComputedDelete, *JSXText, *TemplateLiteral, *Primitive, *GetIterator, *IteratorNext,
		*NextPropertyOf, *Debugger, *StartMemoize, *FinishMemoize, *UnaryExpression, *BinaryExpression,
		*PropertyLoad, *StoreGlobal:
		return false
	case *TaggedTemplateExpression, *CallExpression, *MethodCall:
		_, primitive := instruction.Lvalue.Identifier.Type.(*PrimitiveType)
		return !primitive
	case *RegExpLiteral, *PropertyStore, *ComputedStore, *ArrayExpression, *JsxExpression, *JsxFragment,
		*NewExpression, *ObjectExpression, *UnsupportedNode, *ObjectMethod, *FunctionExpression:
		return true
	}
	panic("Unexpected value kind `" + instruction.Value.ValueKind() + "`")
}

// FindDisjointMutableValues groups the identifiers whose mutable ranges
// are connected: the operands that an instruction may mutate, with its
// lvalue when it allocates or is mutated later, and the operands of phis
// mutated after the phi.
func FindDisjointMutableValues(fn *HIRFunction) *DisjointSet[*Identifier] {
	scopeIdentifiers := NewDisjointSet[*Identifier]()

	declarations := NewJSMap[DeclarationId, *Identifier]()
	declareIdentifier := func(lvalue *Place) {
		if !declarations.Has(lvalue.Identifier.DeclarationId) {
			declarations.Set(lvalue.Identifier.DeclarationId, lvalue.Identifier)
		}
	}

	for _, block := range fn.Body.Blocks.All() {
		// A phi's operands are mutated together with it if the phi is
		// mutated after it is created.
		for phi := range block.Phis.All() {
			if phi.Place.Identifier.MutableRange.Start+1 != phi.Place.Identifier.MutableRange.End &&
				phi.Place.Identifier.MutableRange.End > firstInstructionIdOfBlock(block) {
				operands := []*Identifier{phi.Place.Identifier}
				if declaration, ok := declarations.Get(phi.Place.Identifier.DeclarationId); ok {
					operands = append(operands, declaration)
				}
				for _, phiId := range phi.Operands.All() {
					operands = append(operands, phiId.Identifier)
				}
				scopeIdentifiers.Union(operands)
			} else if fn.Env.Config.EnableForest {
				for _, phiId := range phi.Operands.All() {
					scopeIdentifiers.Union([]*Identifier{phi.Place.Identifier, phiId.Identifier})
				}
			}
		}

		for _, instr := range block.Instructions {
			var operands []*Identifier
			r := instr.Lvalue.Identifier.MutableRange
			if r.End > r.Start+1 || mayAllocate(instr) {
				operands = append(operands, instr.Lvalue.Identifier)
			}
			switch value := instr.Value.(type) {
			case *DeclareLocal:
				declareIdentifier(value.Lvalue.Place)
			case *DeclareContext:
				declareIdentifier(value.Lvalue.Place)
			case *StoreLocal:
				operands = storeOperands(instr, value.Lvalue.Place, value.Value, operands, declareIdentifier)
			case *StoreContext:
				operands = storeOperands(instr, value.Lvalue.Place, value.Value, operands, declareIdentifier)
			case *Destructure:
				for place := range EachPatternOperand(value.Lvalue.Pattern) {
					declareIdentifier(place)
					if place.Identifier.MutableRange.End > place.Identifier.MutableRange.Start+1 {
						operands = append(operands, place.Identifier)
					}
				}
				if IsMutable(instr.Id, value.Value) && value.Value.Identifier.MutableRange.Start > 0 {
					operands = append(operands, value.Value.Identifier)
				}
			case *MethodCall:
				for operand := range EachInstructionOperand(instr) {
					// A mutable range that starts at 0 belongs to a global
					// or an import, which is not part of a scope.
					if IsMutable(instr.Id, operand) && operand.Identifier.MutableRange.Start > 0 {
						operands = append(operands, operand.Identifier)
					}
				}
				// The method is part of the scope of its receiver, since
				// codegen emits them together.
				operands = append(operands, value.Property.Identifier)
			default:
				for operand := range EachInstructionOperand(instr) {
					if IsMutable(instr.Id, operand) && operand.Identifier.MutableRange.Start > 0 {
						operands = append(operands, operand.Identifier)
					}
				}
			}
			if len(operands) != 0 {
				scopeIdentifiers.Union(operands)
			}
		}
	}
	return scopeIdentifiers
}

func storeOperands(instr *Instruction, lvalue, value *Place, operands []*Identifier, declareIdentifier func(*Place)) []*Identifier {
	declareIdentifier(lvalue)
	if lvalue.Identifier.MutableRange.End > lvalue.Identifier.MutableRange.Start+1 {
		operands = append(operands, lvalue.Identifier)
	}
	if IsMutable(instr.Id, value) && value.Identifier.MutableRange.Start > 0 {
		operands = append(operands, value.Identifier)
	}
	return operands
}

// firstInstructionIdOfBlock is the id of the block's first instruction, or
// of its terminal when it has none.
func firstInstructionIdOfBlock(block *BasicBlock) InstructionId {
	if len(block.Instructions) > 0 {
		return block.Instructions[0].Id
	}
	return block.Terminal.GetId()
}
