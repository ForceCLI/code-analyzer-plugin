package reactcompiler

// This file is HIR/ComputeUnconditionalBlocks.ts.

// ComputeUnconditionalBlocks returns the blocks that run whenever the
// function returns: the chain of post-dominators from the entry block.
func ComputeUnconditionalBlocks(fn *HIRFunction) *JSSet[BlockId] {
	unconditionalBlocks := NewJSSet[BlockId]()
	dominators := ComputePostDominatorTree(fn, false)
	exit := dominators.Exit()
	current, ok := fn.Body.Entry, true
	for ok && current != exit {
		Invariant(!unconditionalBlocks.Has(current), InvariantOptions{
			Reason: "Internal error: non-terminating loop in ComputeUnconditionalBlocks",
			Loc:    GeneratedSource,
		})
		unconditionalBlocks.Add(current)
		current, ok = dominators.Get(current)
	}
	return unconditionalBlocks
}
