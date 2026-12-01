package reactcompiler

// This file is HIR/MergeConsecutiveBlocks.ts.

// MergeConsecutiveBlocks merges each block with a single predecessor into
// that predecessor when the predecessor is a "block" block ending in a goto
// and the block is a "block" block that is not a fallthrough. The phis of
// a merged block become LoadLocal instructions. It recurses into function
// expressions and object methods.
func MergeConsecutiveBlocks(fn *HIRFunction) {
	merged := newMergedBlocks()
	fallthroughBlocks := NewJSSet[BlockId]()
	for _, block := range fn.Body.Blocks.All() {
		if ft, ok := TerminalFallthrough(block.Terminal); ok {
			fallthroughBlocks.Add(ft)
		}
		for _, instr := range block.Instructions {
			switch v := instr.Value.(type) {
			case *FunctionExpression:
				MergeConsecutiveBlocks(v.LoweredFunc.Func)
			case *ObjectMethod:
				MergeConsecutiveBlocks(v.LoweredFunc.Func)
			}
		}
		if block.Preds.Len() != 1 || block.Kind != BlockKindBlock || fallthroughBlocks.Has(block.Id) {
			continue
		}
		originalPredecessorId := block.Preds.Values()[0]
		predecessorId := merged.get(originalPredecessorId)
		predecessor, _ := fn.Body.Blocks.Get(predecessorId)
		Invariant(predecessor != nil, InvariantOptions{
			Reason: "Expected predecessor " + itoa(int(predecessorId)) + " to exist",
			Loc:    GeneratedSource,
		})
		if _, ok := predecessor.Terminal.(*GotoTerminal); !ok || predecessor.Kind != BlockKindBlock {
			continue
		}
		for phi := range block.Phis.All() {
			Invariant(phi.Operands.Len() == 1, InvariantOptions{
				Reason: "Found a block with a single predecessor but where a phi has multiple (" + itoa(phi.Operands.Len()) + ") operands",
				Loc:    GeneratedSource,
			})
			operand := phi.Operands.Values()[0]
			lvalue := &Place{
				Identifier: phi.Place.Identifier,
				Effect:     EffectConditionallyMutate,
				Reactive:   false,
				Loc:        GeneratedSource,
			}
			predecessor.Instructions = append(predecessor.Instructions, &Instruction{
				Id:     predecessor.Terminal.GetId(),
				Lvalue: CopyPlace(lvalue),
				Value: &LoadLocal{
					Place: CopyPlace(operand),
					Loc:   GeneratedSource,
				},
				Effects: []AliasingEffect{&AliasEffect{From: CopyPlace(operand), Into: CopyPlace(lvalue)}},
				Loc:     GeneratedSource,
			})
		}
		predecessor.Instructions = append(predecessor.Instructions, block.Instructions...)
		predecessor.Terminal = block.Terminal
		merged.merge(block.Id, predecessorId)
		fn.Body.Blocks.Delete(block.Id)
	}
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			for predecessorId, operand := range phi.Operands.All() {
				mapped := merged.get(predecessorId)
				if mapped != predecessorId {
					phi.Operands.Delete(predecessorId)
					phi.Operands.Set(mapped, operand)
				}
			}
		}
	}
	MarkPredecessors(fn.Body)
	for _, block := range fn.Body.Blocks.All() {
		if ft, ok := TerminalFallthrough(block.Terminal); ok {
			SetTerminalFallthrough(block.Terminal, merged.get(ft))
		}
	}
}

// mergedBlocks maps each merged block to the block it was merged into.
type mergedBlocks struct {
	m map[BlockId]BlockId
}

func newMergedBlocks() *mergedBlocks {
	return &mergedBlocks{m: map[BlockId]BlockId{}}
}

func (b *mergedBlocks) merge(block, into BlockId) {
	b.m[block] = b.get(into)
}

func (b *mergedBlocks) get(block BlockId) BlockId {
	current := block
	for {
		next, ok := b.m[current]
		if !ok {
			return current
		}
		current = next
	}
}
