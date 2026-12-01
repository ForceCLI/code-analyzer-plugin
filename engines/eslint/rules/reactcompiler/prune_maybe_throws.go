package reactcompiler

// This file is Optimization/PruneMaybeThrows.ts.

// PruneMaybeThrows removes the handler of maybe-throw terminals whose
// block has only instructions that cannot throw (primitives, array and
// object literals), then simplifies the graph and remaps the phi operands
// of the blocks whose predecessors changed.
func PruneMaybeThrows(fn *HIRFunction) {
	terminalMapping := pruneMaybeThrowsImpl(fn)
	if terminalMapping == nil {
		return
	}
	ReversePostorderBlocks(fn.Body)
	RemoveUnreachableForUpdates(fn.Body)
	RemoveDeadDoWhileStatements(fn.Body)
	RemoveUnnecessaryTryCatch(fn.Body)
	MarkInstructionIds(fn.Body)
	MergeConsecutiveBlocks(fn)
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			for predecessor, operand := range phi.Operands.All() {
				if block.Preds.Has(predecessor) {
					continue
				}
				mappedTerminal, ok := terminalMapping.Get(predecessor)
				if !ok {
					Invariant(false, InvariantOptions{
						Reason: "Expected non-existing phi operand's predecessor to have been mapped to a new terminal",
						Description: Str("Could not find mapping for predecessor bb" + itoa(int(predecessor)) + " in block bb" +
							itoa(int(block.Id)) + " for phi " + PrintPlace(phi.Place)),
						Loc: GeneratedSource,
					})
				}
				phi.Operands.Delete(predecessor)
				phi.Operands.Set(mappedTerminal, operand)
			}
		}
	}
	AssertConsistentIdentifiers(fn)
	AssertTerminalSuccessorsExist(fn)
}

func pruneMaybeThrowsImpl(fn *HIRFunction) *JSMap[BlockId, BlockId] {
	terminalMapping := NewJSMap[BlockId, BlockId]()
	for _, block := range fn.Body.Blocks.All() {
		terminal, ok := block.Terminal.(*MaybeThrowTerminal)
		if !ok {
			continue
		}
		canThrow := false
		for _, instr := range block.Instructions {
			if instructionMayThrow(instr) {
				canThrow = true
				break
			}
		}
		if !canThrow {
			source, ok := terminalMapping.Get(block.Id)
			if !ok {
				source = block.Id
			}
			terminalMapping.Set(terminal.Continuation, source)
			terminal.Handler = nil
		}
	}
	if terminalMapping.Len() > 0 {
		return terminalMapping
	}
	return nil
}

func instructionMayThrow(instr *Instruction) bool {
	switch instr.Value.(type) {
	case *Primitive, *ArrayExpression, *ObjectExpression:
		return false
	}
	return true
}
