package reactcompiler

import (
	"reflect"
	"testing"
)

// passTestFunction builds a function whose blocks are given in order, with
// their predecessors computed, in a new environment whose block counter
// starts after the given blocks.
func passTestFunction(t *testing.T, blocks ...*BasicBlock) *HIRFunction {
	t.Helper()
	env := NewEnvironment(ReactFunctionComponent, OutputModeLint, DefaultEnvironmentConfig(), nil, nil, nil)
	body := &HIR{Entry: blocks[0].Id, Blocks: NewJSMap[BlockId, *BasicBlock]()}
	for _, b := range blocks {
		if b.Preds == nil {
			b.Preds = NewJSSet[BlockId]()
		}
		if b.Phis == nil {
			b.Phis = NewJSSet[*Phi]()
		}
		body.Blocks.Set(b.Id, b)
		for env.nextBlock <= int(b.Id) {
			env.NextBlockId()
		}
	}
	MarkPredecessors(body)
	return &HIRFunction{Body: body, Env: env, Loc: GeneratedSource}
}

var passTestNextId IdentifierId = 1000

func passTestPlace() *Place {
	passTestNextId++
	return &Place{Identifier: MakeTemporaryIdentifier(passTestNextId, GeneratedSource), Effect: EffectUnknown, Loc: GeneratedSource}
}

func passTestPrimitive(value any) *Instruction {
	return &Instruction{Lvalue: passTestPlace(), Value: &Primitive{Value: value, Loc: GeneratedSource}, Loc: GeneratedSource}
}

func passTestBlock(id BlockId, terminal Terminal, instrs ...*Instruction) *BasicBlock {
	return &BasicBlock{Kind: BlockKindBlock, Id: id, Instructions: instrs, Terminal: terminal}
}

func blockIds(fn *HIRFunction) []BlockId {
	return fn.Body.Blocks.Keys()
}

func TestMergeConsecutiveBlocks_merges_a_chain_of_gotos_into_the_first_block(t *testing.T) {
	a, b := passTestPrimitive(1.0), passTestPrimitive(2.0)
	ret := &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}
	fn := passTestFunction(t,
		passTestBlock(0, &GotoTerminal{Block: 1, Variant: GotoVariantBreak, Loc: GeneratedSource}, a),
		passTestBlock(1, &GotoTerminal{Block: 2, Variant: GotoVariantBreak, Loc: GeneratedSource}, b),
		passTestBlock(2, ret),
	)
	MergeConsecutiveBlocks(fn)
	if got := blockIds(fn); !reflect.DeepEqual(got, []BlockId{0}) {
		t.Fatalf("blocks = %v, want [0]", got)
	}
	block, _ := fn.Body.Blocks.Get(0)
	if len(block.Instructions) != 2 || block.Instructions[0] != a || block.Instructions[1] != b || block.Terminal != ret {
		t.Fatalf("merged block = %+v", block)
	}
}

func TestMergeConsecutiveBlocks_keeps_fallthrough_blocks_and_blocks_after_other_terminals(t *testing.T) {
	fn := passTestFunction(t,
		passTestBlock(0, &LabelTerminal{Block: 1, Fallthrough: 2, Loc: GeneratedSource}),
		passTestBlock(1, &GotoTerminal{Block: 2, Variant: GotoVariantBreak, Loc: GeneratedSource}, passTestPrimitive(1.0)),
		passTestBlock(2, &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}),
	)
	MergeConsecutiveBlocks(fn)
	if got := blockIds(fn); !reflect.DeepEqual(got, []BlockId{0, 1, 2}) {
		t.Fatalf("blocks = %v, want [0 1 2]", got)
	}
}

func TestMergeConsecutiveBlocks_turns_the_phis_of_a_merged_block_into_loads(t *testing.T) {
	operand := passTestPlace()
	phi := &Phi{Place: passTestPlace(), Operands: NewJSMap[BlockId, *Place]()}
	phi.Operands.Set(0, operand)
	fn := passTestFunction(t,
		passTestBlock(0, &GotoTerminal{Block: 1, Variant: GotoVariantBreak, Loc: GeneratedSource}),
		&BasicBlock{Kind: BlockKindBlock, Id: 1, Phis: NewJSSet(phi), Terminal: &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}},
	)
	MergeConsecutiveBlocks(fn)
	block, _ := fn.Body.Blocks.Get(0)
	if len(block.Instructions) != 1 {
		t.Fatalf("instructions = %d, want 1", len(block.Instructions))
	}
	instr := block.Instructions[0]
	load, ok := instr.Value.(*LoadLocal)
	if !ok || load.Place.Identifier != operand.Identifier || load.Place == operand ||
		instr.Lvalue.Identifier != phi.Place.Identifier || instr.Lvalue.Effect != EffectConditionallyMutate {
		t.Fatalf("instruction = %+v", instr)
	}
	if _, ok := instr.Effects[0].(*AliasEffect); !ok || len(instr.Effects) != 1 {
		t.Fatalf("effects = %v", instr.Effects)
	}
}

func TestPruneMaybeThrows_drops_the_handler_of_blocks_of_primitives(t *testing.T) {
	catchBlock := passTestBlock(3, &GotoTerminal{Block: 4, Variant: GotoVariantBreak, Loc: GeneratedSource})
	catchBlock.Kind = BlockKindCatch
	handler := BlockId(3)
	maybeThrow := &MaybeThrowTerminal{Continuation: 2, Handler: &handler, Loc: GeneratedSource}
	fn := passTestFunction(t,
		passTestBlock(0, &TryTerminal{Block: 1, Handler: 3, Fallthrough: 4, Loc: GeneratedSource}),
		passTestBlock(1, maybeThrow, passTestPrimitive(1.0)),
		passTestBlock(2, &GotoTerminal{Block: 4, Variant: GotoVariantBreak, Loc: GeneratedSource}),
		catchBlock,
		passTestBlock(4, &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}),
	)
	PruneMaybeThrows(fn)
	if maybeThrow.Handler != nil {
		t.Fatalf("handler = %v, want nil", *maybeThrow.Handler)
	}
	if fn.Body.Blocks.Has(3) {
		t.Fatalf("the unreachable handler block is still there: %v", blockIds(fn))
	}
	entry, _ := fn.Body.Blocks.Get(0)
	if _, ok := entry.Terminal.(*MaybeThrowTerminal); !ok {
		t.Fatalf("entry terminal = %T, want the maybe-throw merged into the entry", entry.Terminal)
	}
	if got := blockIds(fn); !reflect.DeepEqual(got, []BlockId{0, 2}) {
		t.Fatalf("blocks = %v, want [0 2]", got)
	}
}

func TestPruneMaybeThrows_keeps_the_handler_of_instructions_that_may_throw(t *testing.T) {
	handler := BlockId(2)
	maybeThrow := &MaybeThrowTerminal{Continuation: 1, Handler: &handler, Loc: GeneratedSource}
	call := &Instruction{Lvalue: passTestPlace(), Value: &CallExpression{Callee: passTestPlace(), Loc: GeneratedSource}, Loc: GeneratedSource}
	fn := passTestFunction(t,
		passTestBlock(0, maybeThrow, call),
		passTestBlock(1, &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}),
		passTestBlock(2, &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}),
	)
	PruneMaybeThrows(fn)
	if maybeThrow.Handler == nil || *maybeThrow.Handler != 2 {
		t.Fatalf("handler was removed")
	}
}
