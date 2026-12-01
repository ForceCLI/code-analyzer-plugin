package reactcompiler

// This file is SSA/EnterSSA.ts: it converts a function and the functions
// nested in it to SSA form, giving every definition a new identifier and
// adding phis where control flow joins.

type ssaIncompletePhi struct {
	oldPlace *Place
	newPlace *Place
}

type ssaState struct {
	defs           map[*Identifier]*Identifier
	incompletePhis []ssaIncompletePhi
}

type ssaBuilder struct {
	states        map[*BasicBlock]*ssaState
	current       *BasicBlock
	unsealedPreds map[*BasicBlock]int
	blocks        map[BlockId]*BasicBlock
	env           *Environment
	unknown       map[*Identifier]bool
	context       map[*Identifier]bool
}

func newSSABuilder(env *Environment, blocks *JSMap[BlockId, *BasicBlock]) *ssaBuilder {
	b := &ssaBuilder{
		states:        map[*BasicBlock]*ssaState{},
		unsealedPreds: map[*BasicBlock]int{},
		blocks:        map[BlockId]*BasicBlock{},
		env:           env,
		unknown:       map[*Identifier]bool{},
		context:       map[*Identifier]bool{},
	}
	for id, block := range blocks.All() {
		b.blocks[id] = block
	}
	return b
}

func (b *ssaBuilder) defineFunction(fn *HIRFunction) {
	for id, block := range fn.Body.Blocks.All() {
		b.blocks[id] = block
	}
}

func (b *ssaBuilder) enter(fn func()) {
	current := b.current
	fn()
	b.current = current
}

func (b *ssaBuilder) state() *ssaState {
	Invariant(b.current != nil, InvariantOptions{
		Reason: "we need to be in a block to access state!",
		Loc:    GeneratedSource,
	})
	return b.states[b.current]
}

func (b *ssaBuilder) makeId(oldId *Identifier) *Identifier {
	id := b.env.NextIdentifierId()
	return &Identifier{
		Id:            id,
		DeclarationId: oldId.DeclarationId,
		Name:          oldId.Name,
		MutableRange:  &MutableRange{Start: MakeInstructionId(0), End: MakeInstructionId(0)},
		Scope:         nil,
		Type:          MakeType(),
		Loc:           oldId.Loc,
	}
}

func (b *ssaBuilder) definePlace(oldPlace *Place) *Place {
	oldId := oldPlace.Identifier
	if b.unknown[oldId] {
		ThrowTodo(CompilerErrorDetailOptions{
			Reason:      "[hoisting] EnterSSA: Expected identifier to be defined before being used",
			Description: Str("Identifier " + PrintIdentifier(oldId) + " is undefined"),
			Loc:         oldPlace.Loc,
		})
	}

	// Context references are not redefined.
	if b.context[oldId] {
		return b.getPlace(oldPlace)
	}

	newId := b.makeId(oldId)
	b.state().defs[oldId] = newId
	newPlace := CopyPlace(oldPlace)
	newPlace.Identifier = newId
	return newPlace
}

func (b *ssaBuilder) getPlace(oldPlace *Place) *Place {
	newId := b.getIdAt(oldPlace, b.current.Id)
	newPlace := CopyPlace(oldPlace)
	newPlace.Identifier = newId
	return newPlace
}

func (b *ssaBuilder) getIdAt(oldPlace *Place, blockId BlockId) *Identifier {
	block := b.blocks[blockId]
	state := b.states[block]

	if def, ok := state.defs[oldPlace.Identifier]; ok {
		return def
	}

	if block.Preds.Len() == 0 {
		// The entry block, without a definition: a global.
		b.unknown[oldPlace.Identifier] = true
		return oldPlace.Identifier
	}

	if b.unsealedPreds[block] > 0 {
		// Not all predecessors are visited yet: add an incomplete phi.
		newId := b.makeId(oldPlace.Identifier)
		newPlace := CopyPlace(oldPlace)
		newPlace.Identifier = newId
		state.incompletePhis = append(state.incompletePhis, ssaIncompletePhi{oldPlace: oldPlace, newPlace: newPlace})
		state.defs[oldPlace.Identifier] = newId
		return newId
	}

	if block.Preds.Len() == 1 {
		var pred BlockId
		for p := range block.Preds.All() {
			pred = p
			break
		}
		newId := b.getIdAt(oldPlace, pred)
		state.defs[oldPlace.Identifier] = newId
		return newId
	}

	// Several predecessors: a phi may be needed. The definition is
	// recorded before the phi's operands are looked up, so that a loop back
	// to this block ends the recursion.
	newId := b.makeId(oldPlace.Identifier)
	state.defs[oldPlace.Identifier] = newId
	newPlace := CopyPlace(oldPlace)
	newPlace.Identifier = newId
	return b.addPhi(block, oldPlace, newPlace)
}

func (b *ssaBuilder) addPhi(block *BasicBlock, oldPlace, newPlace *Place) *Identifier {
	predDefs := NewJSMap[BlockId, *Place]()
	for predBlockId := range block.Preds.All() {
		predId := b.getIdAt(oldPlace, predBlockId)
		operand := CopyPlace(oldPlace)
		operand.Identifier = predId
		predDefs.Set(predBlockId, operand)
	}
	block.Phis.Add(&Phi{Place: newPlace, Operands: predDefs})
	return newPlace.Identifier
}

func (b *ssaBuilder) fixIncompletePhis(block *BasicBlock) {
	state := b.states[block]
	for _, phi := range state.incompletePhis {
		b.addPhi(block, phi.oldPlace, phi.newPlace)
	}
}

func (b *ssaBuilder) startBlock(block *BasicBlock) {
	b.current = block
	b.states[block] = &ssaState{defs: map[*Identifier]*Identifier{}}
}

// EnterSSA is enterSSA of SSA/EnterSSA.ts.
func EnterSSA(fn *HIRFunction) {
	builder := newSSABuilder(fn.Env, fn.Body.Blocks)
	enterSSAImpl(fn, builder, fn.Body.Entry)
}

func ssaDefineParams(builder *ssaBuilder, params []Argument) []Argument {
	out := make([]Argument, len(params))
	for i, param := range params {
		switch p := param.(type) {
		case *Place:
			out[i] = builder.definePlace(p)
		case *SpreadPattern:
			out[i] = &SpreadPattern{Place: builder.definePlace(p.Place)}
		default:
			panic("Unexpected param kind `" + param.ArgumentKind() + "`")
		}
	}
	return out
}

func enterSSAImpl(fn *HIRFunction, builder *ssaBuilder, rootEntry BlockId) {
	visitedBlocks := map[*BasicBlock]bool{}
	for blockId, block := range fn.Body.Blocks.All() {
		Invariant(!visitedBlocks[block], InvariantOptions{
			Reason: "found a cycle! visiting bb" + itoa(int(block.Id)) + " again",
			Loc:    GeneratedSource,
		})
		visitedBlocks[block] = true

		builder.startBlock(block)

		if blockId == rootEntry {
			// The context of the outermost function is empty.
			Invariant(len(fn.Context) == 0, InvariantOptions{
				Reason: "Expected function context to be empty for outer function declarations",
				Loc:    fn.Loc,
			})
			fn.Params = ssaDefineParams(builder, fn.Params)
		}

		for _, instr := range block.Instructions {
			MapInstructionOperands(instr, builder.getPlace)
			MapInstructionLValues(instr, builder.definePlace)

			var lowered *HIRFunction
			switch v := instr.Value.(type) {
			case *FunctionExpression:
				lowered = v.LoweredFunc.Func
			case *ObjectMethod:
				lowered = v.LoweredFunc.Func
			}
			if lowered != nil {
				entry, _ := lowered.Body.Blocks.Get(lowered.Body.Entry)
				Invariant(entry.Preds.Len() == 0, InvariantOptions{
					Reason: "Expected function expression entry block to have zero predecessors",
					Loc:    GeneratedSource,
				})
				entry.Preds.Add(blockId)
				builder.defineFunction(lowered)
				builder.enter(func() {
					lowered.Params = ssaDefineParams(builder, lowered.Params)
					enterSSAImpl(lowered, builder, rootEntry)
				})
				entry.Preds.Clear()
			}
		}

		MapTerminalOperands(block.Terminal, builder.getPlace)
		for _, outputId := range EachTerminalSuccessor(block.Terminal) {
			output, _ := fn.Body.Blocks.Get(outputId)
			var count int
			if c, ok := builder.unsealedPreds[output]; ok {
				count = c - 1
			} else {
				count = output.Preds.Len() - 1
			}
			builder.unsealedPreds[output] = count

			if count == 0 && visitedBlocks[output] {
				builder.fixIncompletePhis(output)
			}
		}
	}
}
