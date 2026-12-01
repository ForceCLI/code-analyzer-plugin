package reactcompiler

import (
	"slices"
	"strings"
)

// This file is HIR/AssertTerminalBlocksExist.ts.

// AssertTerminalSuccessorsExist checks that every successor and
// fallthrough of every terminal is a block of the function.
func AssertTerminalSuccessorsExist(fn *HIRFunction) {
	for _, block := range fn.Body.Blocks.All() {
		MapTerminalSuccessors(block.Terminal, func(successor BlockId) BlockId {
			if !fn.Body.Blocks.Has(successor) {
				loc := block.Terminal.GetLoc()
				if loc == nil {
					loc = GeneratedSource
				}
				Invariant(false, InvariantOptions{
					Reason: "Terminal successor references unknown block",
					// A template literal prints printTerminal's array of lines
					// joined by commas.
					Description: Str("Block bb" + itoa(int(successor)) + " does not exist for terminal '" +
						strings.Join(PrintTerminal(block.Terminal), ",") + "'"),
					Loc: loc,
				})
			}
			return successor
		})
	}
}

// AssertTerminalPredsExist checks that each predecessor of each block
// exists and has the block as a successor.
func AssertTerminalPredsExist(fn *HIRFunction) {
	for _, block := range fn.Body.Blocks.All() {
		for pred := range block.Preds.All() {
			predBlock, _ := fn.Body.Blocks.Get(pred)
			Invariant(predBlock != nil, InvariantOptions{
				Reason:      "Expected predecessor block to exist",
				Description: Str("Block " + itoa(int(block.Id)) + " references non-existent " + itoa(int(pred))),
				Loc:         GeneratedSource,
			})
			Invariant(slices.Contains(EachTerminalSuccessor(predBlock.Terminal), block.Id), InvariantOptions{
				Reason: "Terminal successor does not reference correct predecessor",
				Description: Str("Block bb" + itoa(int(block.Id)) + " has bb" + itoa(int(predBlock.Id)) +
					" as a predecessor, but bb" + itoa(int(predBlock.Id)) + "'s successors do not include bb" + itoa(int(block.Id))),
				Loc: GeneratedSource,
			})
		}
	}
}
