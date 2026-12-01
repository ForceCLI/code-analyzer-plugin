package reactcompiler

// This file is ReactiveScopes/AlignReactiveScopesToBlockScopesHIR.ts.

// alignValueBlockNode is a ValueBlockNode: the outer block range of a value
// block, to which the scopes inside the value block are aligned. Upstream
// also keeps the node's children, which only its debug printer reads.
type alignValueBlockNode struct {
	valueRange MutableRange
}

type alignFallthroughRange struct {
	rangeStart, rangeEnd InstructionId
	fallthroughId        BlockId
}

// AlignReactiveScopesToBlockScopesHIR extends the range of each reactive
// scope so that it starts and ends in the same block scope: a scope that
// ends inside a block (an if consequent, a loop) is extended to the first
// instruction after that block, since part of a block cannot be memoized.
// Scopes inside value blocks are extended to the range of the nearest
// enclosing block-level instructions.
func AlignReactiveScopesToBlockScopesHIR(fn *HIRFunction) {
	var activeBlockFallthroughRanges []*alignFallthroughRange
	activeScopes := NewJSSet[*ReactiveScope]()
	seen := NewJSSet[*ReactiveScope]()
	valueBlockNodes := NewJSMap[BlockId, *alignValueBlockNode]()

	recordPlace := func(id InstructionId, place *Place, node *alignValueBlockNode) {
		scope := GetPlaceScope(id, place)
		if scope == nil {
			return
		}
		activeScopes.Add(scope)
		if seen.Has(scope) {
			return
		}
		seen.Add(scope)
		if node != nil {
			scope.Range.Start = MakeInstructionId(min(int(node.valueRange.Start), int(scope.Range.Start)))
			scope.Range.End = MakeInstructionId(max(int(node.valueRange.End), int(scope.Range.End)))
		}
	}

	for _, block := range fn.Body.Blocks.All() {
		startingId := firstInstructionIdOfBlock(block)
		RetainWhereSet(activeScopes, func(scope *ReactiveScope) bool { return scope.Range.End > startingId })
		if n := len(activeBlockFallthroughRanges); n > 0 && activeBlockFallthroughRanges[n-1].fallthroughId == block.Id {
			top := activeBlockFallthroughRanges[n-1]
			activeBlockFallthroughRanges = activeBlockFallthroughRanges[:n-1]
			// Every active scope started before or within the last
			// block-fallthrough range, so it overlaps that range and can be
			// extended to its start.
			for scope := range activeScopes.All() {
				scope.Range.Start = MakeInstructionId(min(int(scope.Range.Start), int(top.rangeStart)))
			}
		}

		terminal := block.Terminal
		node, _ := valueBlockNodes.Get(block.Id)
		for _, instr := range block.Instructions {
			for lvalue := range EachInstructionLValue(instr) {
				recordPlace(instr.Id, lvalue, node)
			}
			for operand := range EachInstructionValueOperand(instr.Value) {
				recordPlace(instr.Id, operand, node)
			}
		}
		for operand := range EachTerminalOperand(terminal) {
			recordPlace(terminal.GetId(), operand, node)
		}

		fallthroughId, hasFallthrough := TerminalFallthrough(terminal)
		_, isBranch := terminal.(*BranchTerminal)
		if hasFallthrough && !isBranch {
			// The active scopes that overlap the block-fallthrough range are
			// extended to at least the first instruction of the fallthrough.
			fallthroughBlock, _ := fn.Body.Blocks.Get(fallthroughId)
			nextId := firstInstructionIdOfBlock(fallthroughBlock)
			for scope := range activeScopes.All() {
				if scope.Range.End > terminal.GetId() {
					scope.Range.End = MakeInstructionId(max(int(scope.Range.End), int(nextId)))
				}
			}
			// The range is recorded for the scopes that begin within it later
			// and overlap its end.
			activeBlockFallthroughRanges = append(activeBlockFallthroughRanges, &alignFallthroughRange{
				fallthroughId: fallthroughId,
				rangeStart:    terminal.GetId(),
				rangeEnd:      nextId,
			})

			Invariant(!valueBlockNodes.Has(fallthroughId), InvariantOptions{
				Reason: "Expect hir blocks to have unique fallthroughs",
				Loc:    terminal.GetLoc(),
			})
			if node != nil {
				valueBlockNodes.Set(fallthroughId, node)
			}
		} else if gotoTerminal, ok := terminal.(*GotoTerminal); ok {
			// A goto to a block other than the natural fallthrough of the
			// current block (the top of the stack) is a break to a label.
			// The scopes that extend beyond it are extended to the label and
			// its fallthrough, so that the break does not jump out of a scope.
			start := -1
			for i, r := range activeBlockFallthroughRanges {
				if r.fallthroughId == gotoTerminal.Block {
					start = i
					break
				}
			}
			if start >= 0 && start != len(activeBlockFallthroughRanges)-1 {
				startRange := activeBlockFallthroughRanges[start]
				fallthroughBlock, _ := fn.Body.Blocks.Get(startRange.fallthroughId)
				firstId := firstInstructionIdOfBlock(fallthroughBlock)
				for scope := range activeScopes.All() {
					// activeScopes is only filtered at the start of a block, so
					// some of its scopes may have ended already.
					if scope.Range.End <= terminal.GetId() {
						continue
					}
					scope.Range.Start = MakeInstructionId(min(int(startRange.rangeStart), int(scope.Range.Start)))
					scope.Range.End = MakeInstructionId(max(int(firstId), int(scope.Range.End)))
				}
			}
		}

		// Every successor (not only the direct successors of the control
		// flow) gets a value block node where one is needed to align the
		// start and end of a value block to the outer block scope.
		MapTerminalSuccessors(terminal, func(successor BlockId) BlockId {
			if valueBlockNodes.Has(successor) {
				return successor
			}
			successorBlock, _ := fn.Body.Blocks.Get(successor)
			switch {
			case successorBlock.Kind == BlockKindBlock || successorBlock.Kind == BlockKindCatch:
				// The successor of a do-while is a block, and that of a try is
				// a catch block.
			case node == nil || isTernaryLogicalOrOptional(terminal):
				// A new node starts at each transition from a block to a value
				// block, and, as the earlier merging of scopes on the reactive
				// function did, at each ternary, logical and optional terminal.
				var valueRange MutableRange
				if node == nil {
					// From a block to a value block: the range is that of the
					// outer block.
					Invariant(hasFallthrough, InvariantOptions{
						Reason: "Expected a fallthrough for value block",
						Loc:    terminal.GetLoc(),
					})
					fallthroughBlock, _ := fn.Body.Blocks.Get(fallthroughId)
					valueRange = MutableRange{Start: terminal.GetId(), End: firstInstructionIdOfBlock(fallthroughBlock)}
				} else {
					// From a value block to a value block: the range is reused.
					valueRange = node.valueRange
				}
				valueBlockNodes.Set(successor, &alignValueBlockNode{valueRange: valueRange})
			default:
				// From a value block to a value block: the node is reused.
				valueBlockNodes.Set(successor, node)
			}
			return successor
		})
	}
}

func isTernaryLogicalOrOptional(terminal Terminal) bool {
	switch terminal.(type) {
	case *TernaryTerminal, *LogicalTerminal, *OptionalTerminal:
		return true
	}
	return false
}
