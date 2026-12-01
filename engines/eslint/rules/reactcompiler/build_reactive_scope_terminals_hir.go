package reactcompiler

// This file is HIR/BuildReactiveScopeTerminalsHIR.ts.

// BuildReactiveScopeTerminalsHIR splits the blocks at the start and end of
// each reactive scope: the instructions of a scope move to a new block
// that a scope terminal enters and that ends with a break to the scope's
// fallthrough block, which holds the instructions after the scope.
//
//	bb0: instr1, instr2, instr3, instr4, [original terminal]
//
// becomes, for a scope of instr2 and instr3,
//
//	bb0: instr1, [scope block=bb1 fallthrough=bb2]
//	bb1: instr2, instr3, [goto bb2]
//	bb2: instr4, [original terminal]
func BuildReactiveScopeTerminalsHIR(fn *HIRFunction) {
	// Step 1: list the rewrites, allocating the block of each scope and its
	// fallthrough, which the start and end terminals both need.
	context := &scopeTraversalContext{
		fallthroughs: NewJSMap[ScopeId, BlockId](),
		env:          fn.Env,
	}
	RecursivelyTraverseItems(GetScopes(fn).Values(), func(scope *ReactiveScope) MutableRange { return *scope.Range },
		context, pushStartScopeTerminal, pushEndScopeTerminal)
	queuedRewrites := context.rewrites

	// Step 2: split the blocks at the rewrites.
	rewrittenFinalBlocks := NewJSMap[BlockId, BlockId]()
	nextBlocks := NewJSMap[BlockId, *BasicBlock]()
	// The rewrites are reversed so that they can be popped off the end as
	// the instructions are visited in ascending order.
	for i, j := 0, len(queuedRewrites)-1; i < j; i, j = i+1, j-1 {
		queuedRewrites[i], queuedRewrites[j] = queuedRewrites[j], queuedRewrites[i]
	}
	for _, block := range fn.Body.Blocks.All() {
		context := &scopeRewriteContext{
			nextBlockId: block.Id,
			nextPreds:   block.Preds,
			source:      block,
		}
		// Several rewrites may map to the same instruction id.
		for i := 0; i < len(block.Instructions)+1; i++ {
			var instrId InstructionId
			if i < len(block.Instructions) {
				instrId = block.Instructions[i].Id
			} else {
				instrId = block.Terminal.GetId()
			}
			for len(queuedRewrites) > 0 && queuedRewrites[len(queuedRewrites)-1].instrId <= instrId {
				handleScopeRewrite(queuedRewrites[len(queuedRewrites)-1], i, context)
				queuedRewrites = queuedRewrites[:len(queuedRewrites)-1]
			}
		}

		if len(context.rewrites) > 0 {
			finalBlock := &BasicBlock{
				Id:           context.nextBlockId,
				Kind:         block.Kind,
				Preds:        context.nextPreds,
				Terminal:     block.Terminal,
				Instructions: sliceInstructions(block.Instructions, context.instrSliceIdx, len(block.Instructions)),
				Phis:         NewJSSet[*Phi](),
			}
			context.rewrites = append(context.rewrites, finalBlock)
			for _, b := range context.rewrites {
				nextBlocks.Set(b.Id, b)
			}
			rewrittenFinalBlocks.Set(block.Id, finalBlock.Id)
		} else {
			nextBlocks.Set(block.Id, block)
		}
	}
	originalBlocks := fn.Body.Blocks
	fn.Body.Blocks = nextBlocks

	// Step 3: point the phi operands of a rewritten block at its final
	// block.
	for _, block := range originalBlocks.All() {
		for phi := range block.Phis.All() {
			for originalId, value := range phi.Operands.All() {
				if newId, ok := rewrittenFinalBlocks.Get(originalId); ok {
					phi.Operands.Delete(originalId)
					phi.Operands.Set(newId, value)
				}
			}
		}
	}

	// Step 4: restore the reverse postorder, the predecessors and the
	// instruction ids. Renumbering the instructions invalidates the ranges
	// of scopes and identifiers, which step 5 fixes.
	ReversePostorderBlocks(fn.Body)
	MarkPredecessors(fn.Body)
	MarkInstructionIds(fn.Body)

	// Step 5.
	FixScopeAndIdentifierRanges(fn.Body)
}

// sliceInstructions is Array.prototype.slice: a new slice of the
// instructions from start to end.
func sliceInstructions(instructions []*Instruction, start, end int) []*Instruction {
	return append([]*Instruction{}, instructions[start:end]...)
}

// terminalRewriteInfo is a StartScope rewrite (start is set, with blockId
// and scope) or an EndScope rewrite.
type terminalRewriteInfo struct {
	start         bool
	blockId       BlockId
	fallthroughId BlockId
	instrId       InstructionId
	scope         *ReactiveScope
}

type scopeTraversalContext struct {
	// fallthroughs caches the fallthrough allocated for the start and end
	// terminals of each scope.
	fallthroughs *JSMap[ScopeId, BlockId]
	rewrites     []*terminalRewriteInfo
	env          *Environment
}

func pushStartScopeTerminal(scope *ReactiveScope, context *scopeTraversalContext) {
	blockId := context.env.NextBlockId()
	fallthroughId := context.env.NextBlockId()
	context.rewrites = append(context.rewrites, &terminalRewriteInfo{
		start:         true,
		blockId:       blockId,
		fallthroughId: fallthroughId,
		instrId:       scope.Range.Start,
		scope:         scope,
	})
	context.fallthroughs.Set(scope.Id, fallthroughId)
}

func pushEndScopeTerminal(scope *ReactiveScope, context *scopeTraversalContext) {
	fallthroughId, ok := context.fallthroughs.Get(scope.Id)
	Invariant(ok, InvariantOptions{
		Reason: "Expected scope to exist",
		Loc:    GeneratedSource,
	})
	context.rewrites = append(context.rewrites, &terminalRewriteInfo{
		fallthroughId: fallthroughId,
		instrId:       scope.Range.End,
	})
}

type scopeRewriteContext struct {
	source        *BasicBlock
	instrSliceIdx int
	nextPreds     *JSSet[BlockId]
	nextBlockId   BlockId
	rewrites      []*BasicBlock
}

// handleScopeRewrite ends the block being built at instruction idx of the
// source block with the rewrite's terminal (a scope terminal or a break
// to the scope's fallthrough) and starts the next block, which the
// terminal reaches.
func handleScopeRewrite(terminalInfo *terminalRewriteInfo, idx int, context *scopeRewriteContext) {
	var terminal Terminal
	if terminalInfo.start {
		terminal = &ReactiveScopeTerminal{
			Fallthrough: terminalInfo.fallthroughId,
			Block:       terminalInfo.blockId,
			Scope:       terminalInfo.scope,
			Id:          terminalInfo.instrId,
			Loc:         GeneratedSource,
		}
	} else {
		terminal = &GotoTerminal{
			Variant: GotoVariantBreak,
			Block:   terminalInfo.fallthroughId,
			Id:      terminalInfo.instrId,
			Loc:     GeneratedSource,
		}
	}

	currBlockId := context.nextBlockId
	// Only the first rewrite keeps the phis of the source block.
	phis := NewJSSet[*Phi]()
	if len(context.rewrites) == 0 {
		phis = context.source.Phis
	}
	context.rewrites = append(context.rewrites, &BasicBlock{
		Kind:         context.source.Kind,
		Id:           currBlockId,
		Instructions: sliceInstructions(context.source.Instructions, context.instrSliceIdx, idx),
		Preds:        context.nextPreds,
		Phis:         phis,
		Terminal:     terminal,
	})
	context.nextPreds = NewJSSet(currBlockId)
	if terminalInfo.start {
		context.nextBlockId = terminalInfo.blockId
	} else {
		context.nextBlockId = terminalInfo.fallthroughId
	}
	context.instrSliceIdx = idx
}
