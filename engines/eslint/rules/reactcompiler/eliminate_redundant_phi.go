package reactcompiler

// This file is SSA/EliminateRedundantPhi.ts. A phi is redundant when all
// its operands are one identifier or the phi itself; it is removed and its
// identifier replaced by that operand everywhere. Blocks are visited in
// reverse postorder, repeating while new phis are removed and the graph
// has a loop.

// EliminateRedundantPhi is eliminateRedundantPhi of
// SSA/EliminateRedundantPhi.ts.
func EliminateRedundantPhi(fn *HIRFunction) {
	eliminateRedundantPhiWithRewrites(fn, map[*Identifier]*Identifier{})
}

// eliminateRedundantPhiWithRewrites is eliminateRedundantPhi with the
// sharedRewrites argument, which nested functions share with the function
// that contains them.
func eliminateRedundantPhiWithRewrites(fn *HIRFunction, rewrites map[*Identifier]*Identifier) {
	ir := fn.Body

	// Blocks are in reverse postorder, so a predecessor not yet visited
	// on the first iteration is a loop's back edge.
	hasBackEdge := false
	visited := map[BlockId]bool{}

	size := len(rewrites)
	for {
		size = len(rewrites)
		for blockId, block := range ir.Blocks.All() {
			if !hasBackEdge {
				for predId := range block.Preds.All() {
					if !visited[predId] {
						hasBackEdge = true
					}
				}
			}
			visited[blockId] = true

		phis:
			for phi := range block.Phis.All() {
				// Operands may come from phis removed before.
				for _, place := range phi.Operands.All() {
					eliminateRedundantPhiRewritePlace(place, rewrites)
				}
				var same *Identifier
				for _, operand := range phi.Operands.All() {
					if same != nil && operand.Identifier.Id == same.Id || operand.Identifier.Id == phi.Place.Identifier.Id {
						continue
					} else if same != nil {
						// Two operands differ from each other and from the
						// phi: the phi stays.
						continue phis
					} else {
						same = operand.Identifier
					}
				}
				Invariant(same != nil, InvariantOptions{
					Reason: "Expected phis to be non-empty",
					Loc:    GeneratedSource,
				})
				rewrites[phi.Place.Identifier] = same
				block.Phis.Delete(phi)
			}

			for _, instr := range block.Instructions {
				for place := range EachInstructionLValue(instr) {
					eliminateRedundantPhiRewritePlace(place, rewrites)
				}
				for place := range EachInstructionOperand(instr) {
					eliminateRedundantPhiRewritePlace(place, rewrites)
				}

				var lowered *HIRFunction
				switch v := instr.Value.(type) {
				case *FunctionExpression:
					lowered = v.LoweredFunc.Func
				case *ObjectMethod:
					lowered = v.LoweredFunc.Func
				}
				if lowered != nil {
					for _, place := range lowered.Context {
						eliminateRedundantPhiRewritePlace(place, rewrites)
					}
					// Removes the nested function's phis and applies the
					// rewrites, which may have changed since the last
					// iteration.
					eliminateRedundantPhiWithRewrites(lowered, rewrites)
				}
			}

			for place := range EachTerminalOperand(block.Terminal) {
				eliminateRedundantPhiRewritePlace(place, rewrites)
			}
		}
		// Without a loop, every rewrite has already reached all later
		// uses, since the blocks are visited in reverse postorder.
		if !(len(rewrites) > size && hasBackEdge) {
			break
		}
	}
}

func eliminateRedundantPhiRewritePlace(place *Place, rewrites map[*Identifier]*Identifier) {
	if rewrite, ok := rewrites[place.Identifier]; ok && rewrite != nil {
		place.Identifier = rewrite
	}
}
