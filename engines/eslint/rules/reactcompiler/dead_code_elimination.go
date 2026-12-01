package reactcompiler

// This file is Optimization/DeadCodeElimination.ts.

// DeadCodeElimination removes the instructions and phis whose values are
// never used, the unused items of destructuring patterns, and the unused
// context variables; it turns a declaration whose initial value is never
// read into a DeclareLocal. Blocks that cannot be reached were removed
// when the HIR was built.
func DeadCodeElimination(fn *HIRFunction) {
	// Uses may be visited after declarations when phis or data depend on
	// each other across blocks, so the sweep waits until the marking has
	// reached a fixed point.
	state := findReferencedIdentifiers(fn)

	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			if !state.isIdOrNameUsed(phi.Place.Identifier) {
				block.Phis.Delete(phi)
			}
		}
		RetainWhere(&block.Instructions, func(instr *Instruction, _ int) bool {
			return state.isIdOrNameUsed(instr.Lvalue.Identifier)
		})
		for i := 0; i < len(block.Instructions); i++ {
			isBlockValue := block.Kind != BlockKindBlock && i == len(block.Instructions)-1
			if !isBlockValue {
				rewriteInstruction(block.Instructions[i], state)
			}
		}
	}

	// Constant propagation and the sweep above may have removed or
	// rewritten the instructions that referenced a context variable.
	RetainWhere(&fn.Context, func(contextVar *Place, _ int) bool {
		return state.isIdOrNameUsed(contextVar.Identifier)
	})
}

type deadCodeState struct {
	env         *Environment
	named       *JSSet[string]
	identifiers *JSSet[IdentifierId]
}

// reference marks an identifier, and every version of its name, as used.
func (s *deadCodeState) reference(identifier *Identifier) {
	s.identifiers.Add(identifier.Id)
	if identifier.Name != nil {
		s.named.Add(identifier.Name.Value)
	}
}

// isIdOrNameUsed reports whether this SSA version of the identifier or, for
// a named identifier, any version of its name is used.
func (s *deadCodeState) isIdOrNameUsed(identifier *Identifier) bool {
	return s.identifiers.Has(identifier.Id) || (identifier.Name != nil && s.named.Has(identifier.Name.Value))
}

// isIdUsed reports whether this SSA version of the identifier is used.
func (s *deadCodeState) isIdUsed(identifier *Identifier) bool {
	return s.identifiers.Has(identifier.Id)
}

func findReferencedIdentifiers(fn *HIRFunction) *deadCodeState {
	// Without back edges one pass over the blocks reaches the fixed point.
	hasLoop := HasBackEdge(fn)
	blocks := fn.Body.Blocks.Values()
	reversedBlocks := make([]*BasicBlock, len(blocks))
	for i, b := range blocks {
		reversedBlocks[len(blocks)-1-i] = b
	}

	state := &deadCodeState{env: fn.Env, named: NewJSSet[string](), identifiers: NewJSSet[IdentifierId]()}
	for {
		size := state.identifiers.Len()

		// Blocks in postorder (successors before predecessors, except for
		// loops) visit uses before declarations.
		for _, block := range reversedBlocks {
			for operand := range EachTerminalOperand(block.Terminal) {
				state.reference(operand.Identifier)
			}

			for i := len(block.Instructions) - 1; i >= 0; i-- {
				instr := block.Instructions[i]
				isBlockValue := block.Kind != BlockKindBlock && i == len(block.Instructions)-1

				if isBlockValue {
					// The last instruction of a value block is the block's
					// value and is never removed; all its operands count as
					// used so that it is not rewritten either.
					state.reference(instr.Lvalue.Identifier)
					for place := range EachInstructionValueOperand(instr.Value) {
						state.reference(place.Identifier)
					}
				} else if state.isIdOrNameUsed(instr.Lvalue.Identifier) || !pruneableValue(instr.Value, state) {
					state.reference(instr.Lvalue.Identifier)

					if store, ok := instr.Value.(*StoreLocal); ok {
						// The initial value of a declaration is used only if
						// this SSA version of the variable is used.
						if store.Lvalue.Kind == InstructionKindReassign || state.isIdUsed(store.Lvalue.Place.Identifier) {
							state.reference(store.Value.Identifier)
						}
					} else {
						for operand := range EachInstructionValueOperand(instr.Value) {
							state.reference(operand.Identifier)
						}
					}
				}
			}
			for phi := range block.Phis.All() {
				if state.isIdOrNameUsed(phi.Place.Identifier) {
					for _, operand := range phi.Operands.All() {
						state.reference(operand.Identifier)
					}
				}
			}
		}
		if !(state.identifiers.Len() > size && hasLoop) {
			break
		}
	}
	return state
}

func rewriteInstruction(instr *Instruction, state *deadCodeState) {
	switch value := instr.Value.(type) {
	case *Destructure:
		switch pattern := value.Lvalue.Pattern.(type) {
		case *ArrayPattern:
			// Unused items before the last used one become holes; the
			// ones after it are dropped.
			lastEntryIndex := 0
			items := pattern.Items
			for i := 0; i < len(items); i++ {
				switch item := items[i].(type) {
				case *Place:
					if !state.isIdOrNameUsed(item.Identifier) {
						items[i] = &Hole{}
					} else {
						lastEntryIndex = i
					}
				case *SpreadPattern:
					if !state.isIdOrNameUsed(item.Place.Identifier) {
						items[i] = &Hole{}
					} else {
						lastEntryIndex = i
					}
				}
			}
			pattern.Items = setArrayLength(items, lastEntryIndex+1)
		case *ObjectPattern:
			// Unused properties can be removed unless a used rest element
			// follows (`const {x, ...y} = z`): removing x would add it to
			// y.
			var nextProperties []ObjectPropertyOrSpread
			removable := false
			for _, property := range pattern.Properties {
				if p, ok := property.(*ObjectProperty); ok {
					if state.isIdOrNameUsed(p.Place.Identifier) {
						if !removable {
							nextProperties = []ObjectPropertyOrSpread{}
							removable = true
						}
						nextProperties = append(nextProperties, property)
					}
				} else if state.isIdOrNameUsed(property.(*SpreadPattern).Place.Identifier) {
					nextProperties = nil
					removable = false
					break
				}
			}
			if removable {
				pattern.Properties = nextProperties
			}
		default:
			panic("Unexpected pattern kind '" + value.Lvalue.Pattern.PatternKind() + "'")
		}
	case *StoreLocal:
		if value.Lvalue.Kind != InstructionKindReassign && !state.isIdUsed(value.Lvalue.Place.Identifier) {
			// A declaration whose variable is read later but whose initial
			// value is always overwritten before that: a DeclareLocal lets
			// the initial value be removed.
			instr.Value = &DeclareLocal{Lvalue: value.Lvalue, Type: value.Type, Loc: value.Loc}
		}
	}
}

// setArrayLength sets the length of an array as JavaScript's
// `array.length = n` does: it drops the elements after n, or adds holes up
// to n.
func setArrayLength(items []Argument, n int) []Argument {
	if n <= len(items) {
		return items[:n]
	}
	for len(items) < n {
		items = append(items, &Hole{})
	}
	return items
}

// pruneableValue reports whether an instruction with this value can be
// removed when its result is unused.
func pruneableValue(value InstructionValue, state *deadCodeState) bool {
	switch v := value.(type) {
	case *DeclareLocal:
		// A declaration can be removed only if the variable is never read.
		return !state.isIdOrNameUsed(v.Lvalue.Place.Identifier)
	case *StoreLocal:
		if v.Lvalue.Kind == InstructionKindReassign {
			// A reassignment can be removed if this SSA version is never
			// read.
			return !state.isIdUsed(v.Lvalue.Place.Identifier)
		}
		return !state.isIdOrNameUsed(v.Lvalue.Place.Identifier)
	case *Destructure:
		isIdOrNameUsed, isIdUsed := false, false
		for place := range EachPatternOperand(v.Lvalue.Pattern) {
			if state.isIdUsed(place.Identifier) {
				isIdOrNameUsed = true
				isIdUsed = true
			} else if state.isIdOrNameUsed(place.Identifier) {
				isIdOrNameUsed = true
			}
		}
		if v.Lvalue.Kind == InstructionKindReassign {
			return !isIdUsed
		}
		return !isIdOrNameUsed
	case *PostfixUpdate:
		return !state.isIdUsed(v.Lvalue.Identifier)
	case *PrefixUpdate:
		return !state.isIdUsed(v.Lvalue.Identifier)
	case *Debugger:
		// Debugger statements are kept for debugging.
		return false
	case *CallExpression:
		return pruneableCall(state, v.Callee)
	case *MethodCall:
		return pruneableCall(state, v.Property)
	case *Await, *ComputedDelete, *ComputedStore, *PropertyDelete, *PropertyStore, *StoreGlobal:
		// Instructions that mutate are not removed.
		return false
	case *NewExpression, *UnsupportedNode, *TaggedTemplateExpression:
		return false
	case *GetIterator, *NextPropertyOf, *IteratorNext:
		return false
	case *LoadContext, *DeclareContext, *StoreContext:
		return false
	case *StartMemoize, *FinishMemoize:
		// enablePreserveExistingMemoizationGuarantees reads these markers
		// later.
		return false
	case *RegExpLiteral, *MetaProperty, *LoadGlobal, *ArrayExpression, *BinaryExpression, *ComputedLoad,
		*ObjectMethod, *FunctionExpression, *LoadLocal, *JsxExpression, *JsxFragment, *JSXText,
		*ObjectExpression, *Primitive, *PropertyLoad, *TemplateLiteral, *TypeCastExpression, *UnaryExpression:
		// These only read.
		return true
	}
	panic("Unexepcted value kind `" + value.ValueKind() + "`")
}

// pruneableCall: in SSR mode an unused useState, useReducer or useRef call
// can be removed; other calls are kept.
func pruneableCall(state *deadCodeState, callee *Place) bool {
	if state.env.OutputMode == OutputModeSSR {
		switch GetHookKind(state.env, callee.Identifier) {
		case "useState", "useReducer", "useRef":
			return true
		}
	}
	return false
}

// HasBackEdge reports whether the function has a loop.
func HasBackEdge(fn *HIRFunction) bool {
	return FindBlocksWithBackEdges(fn).Len() > 0
}

// FindBlocksWithBackEdges returns the blocks with a predecessor that comes
// after them in block order.
func FindBlocksWithBackEdges(fn *HIRFunction) *JSSet[BlockId] {
	visited := NewJSSet[BlockId]()
	blocks := NewJSSet[BlockId]()
	for blockId, block := range fn.Body.Blocks.All() {
		for predId := range block.Preds.All() {
			if !visited.Has(predId) {
				blocks.Add(blockId)
			}
		}
		visited.Add(blockId)
	}
	return blocks
}
