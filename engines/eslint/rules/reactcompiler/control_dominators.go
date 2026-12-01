package reactcompiler

// This file is Inference/ControlDominators.ts.

// ControlDominators reports whether a block is controlled by a value of
// interest: whether a block on its post-dominator frontier branches on
// such a value.
type ControlDominators func(id BlockId) bool

// CreateControlDominators returns a ControlDominators that computes the
// post-dominator frontier of each block when it is first asked about it.
// isControlVariable decides which values are of interest.
func CreateControlDominators(fn *HIRFunction, isControlVariable func(place *Place) bool) ControlDominators {
	postDominators := ComputePostDominatorTree(fn, false)
	postDominatorFrontierCache := NewJSMap[BlockId, *JSSet[BlockId]]()

	return func(id BlockId) bool {
		controlBlocks, ok := postDominatorFrontierCache.Get(id)
		if !ok {
			controlBlocks = postDominatorFrontier(fn, postDominators, id)
			postDominatorFrontierCache.Set(id, controlBlocks)
		}
		for blockId := range controlBlocks.All() {
			controlBlock, _ := fn.Body.Blocks.Get(blockId)
			switch terminal := controlBlock.Terminal.(type) {
			case *IfTerminal:
				if isControlVariable(terminal.Test) {
					return true
				}
			case *BranchTerminal:
				if isControlVariable(terminal.Test) {
					return true
				}
			case *SwitchTerminal:
				if isControlVariable(terminal.Test) {
					return true
				}
				for _, case_ := range terminal.Cases {
					if case_.Test != nil && isControlVariable(case_.Test) {
						return true
					}
				}
			}
		}
		return false
	}
}

// postDominatorFrontier computes the post-dominator frontier of a block:
// the immediate predecessors of the blocks that post-dominate it (and of
// the block itself) from which execution may not reach it. These are the
// earliest blocks from which execution branches such that it may or may
// not reach the target block.
func postDominatorFrontier(fn *HIRFunction, postDominators *PostDominator, targetId BlockId) *JSSet[BlockId] {
	visited := NewJSSet[BlockId]()
	frontier := NewJSSet[BlockId]()
	targetPostDominators := postDominatorsOf(fn, postDominators, targetId)
	for _, blockId := range append(targetPostDominators.Values(), targetId) {
		if visited.Has(blockId) {
			continue
		}
		visited.Add(blockId)
		block, _ := fn.Body.Blocks.Get(blockId)
		for pred := range block.Preds.All() {
			if !targetPostDominators.Has(pred) {
				frontier.Add(pred)
			}
		}
	}
	return frontier
}

func postDominatorsOf(fn *HIRFunction, postDominators *PostDominator, targetId BlockId) *JSSet[BlockId] {
	result := NewJSSet[BlockId]()
	visited := NewJSSet[BlockId]()
	queue := []BlockId{targetId}
	for len(queue) > 0 {
		currentId := queue[0]
		queue = queue[1:]
		if visited.Has(currentId) {
			continue
		}
		visited.Add(currentId)
		current, _ := fn.Body.Blocks.Get(currentId)
		for pred := range current.Preds.All() {
			predPostDominator, ok := postDominators.Get(pred)
			if !ok {
				predPostDominator = pred
			}
			if predPostDominator == targetId || result.Has(predPostDominator) {
				result.Add(pred)
			}
			queue = append(queue, pred)
		}
	}
	return result
}
