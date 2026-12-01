package reactcompiler

// This file is HIR/PruneUnusedLabelsHIR.ts.

// PruneUnusedLabelsHIR merges a label terminal whose block only breaks to
// the label's fallthrough with that block and the fallthrough, when all
// three are plain blocks.
func PruneUnusedLabelsHIR(fn *HIRFunction) {
	type mergedLabel struct {
		label, next, fallthroughId BlockId
	}
	var merged []mergedLabel
	rewrites := NewJSMap[BlockId, BlockId]()
	for blockId, block := range fn.Body.Blocks.All() {
		terminal, ok := block.Terminal.(*LabelTerminal)
		if !ok {
			continue
		}
		nextId, fallthroughId := terminal.Block, terminal.Fallthrough
		next, _ := fn.Body.Blocks.Get(nextId)
		fallthroughBlock, _ := fn.Body.Blocks.Get(fallthroughId)
		if gotoTerminal, ok := next.Terminal.(*GotoTerminal); ok && gotoTerminal.Variant == GotoVariantBreak && gotoTerminal.Block == fallthroughId {
			if next.Kind == BlockKindBlock && fallthroughBlock.Kind == BlockKindBlock {
				merged = append(merged, mergedLabel{label: blockId, next: nextId, fallthroughId: fallthroughId})
			}
		}
	}

	for _, m := range merged {
		originalLabelId, nextId, fallthroughId := m.label, m.next, m.fallthroughId
		labelId, ok := rewrites.Get(originalLabelId)
		if !ok {
			labelId = originalLabelId
		}
		label, _ := fn.Body.Blocks.Get(labelId)
		next, _ := fn.Body.Blocks.Get(nextId)
		fallthroughBlock, _ := fn.Body.Blocks.Get(fallthroughId)

		Invariant(next.Phis.Len() == 0 && fallthroughBlock.Phis.Len() == 0, InvariantOptions{
			Reason: "Unexpected phis when merging label blocks",
			Loc:    label.Terminal.GetLoc(),
		})
		Invariant(next.Preds.Len() == 1 && fallthroughBlock.Preds.Len() == 1 && next.Preds.Has(originalLabelId) && fallthroughBlock.Preds.Has(nextId), InvariantOptions{
			Reason: "Unexpected block predecessors when merging label blocks",
			Loc:    label.Terminal.GetLoc(),
		})

		label.Instructions = append(append(label.Instructions, next.Instructions...), fallthroughBlock.Instructions...)
		label.Terminal = fallthroughBlock.Terminal
		fn.Body.Blocks.Delete(nextId)
		fn.Body.Blocks.Delete(fallthroughId)
		rewrites.Set(fallthroughId, labelId)
	}

	for _, block := range fn.Body.Blocks.All() {
		for pred := range block.Preds.All() {
			if rewritten, ok := rewrites.Get(pred); ok {
				block.Preds.Delete(pred)
				block.Preds.Add(rewritten)
			}
		}
	}
}
