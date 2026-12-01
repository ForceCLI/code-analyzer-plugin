package reactcompiler

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is ReactiveScopes/BuildReactiveFunction.ts.

// BuildReactiveFunction converts the HIR (a control-flow graph) to a
// ReactiveFunction, a tree closer to an AST. It restores the control-flow
// constructs of the source, including break and continue to labeled
// statements, and labels every terminal; PruneUnusedLabels removes the
// labels that are not needed.
func BuildReactiveFunction(fn *HIRFunction) *ReactiveFunction {
	cx := newReactiveBuildContext(fn.Body)
	driver := &reactiveDriver{cx: cx}
	body := driver.traverseBlock(cx.block(fn.Body.Entry))
	return &ReactiveFunction{
		Loc:        fn.Loc,
		Id:         fn.Id,
		NameHint:   fn.NameHint,
		Params:     fn.Params,
		Generator:  fn.Generator,
		Async:      fn.Async,
		Body:       body,
		Env:        fn.Env,
		Directives: fn.Directives,
	}
}

type reactiveDriver struct {
	cx *reactiveBuildContext
}

// valueBlockResult is the result of visiting a value block: the block
// where the value is computed, its value, the place it is stored in and
// the id of the instruction that computes it.
type valueBlockResult struct {
	block BlockId
	value ReactiveValue
	place *Place
	id    InstructionId
}

// wrapWithSequence returns the continuation, with its value wrapped in a
// SequenceExpression after the instructions if there are any.
func (d *reactiveDriver) wrapWithSequence(instructions []*ReactiveInstruction, continuation valueBlockResult, loc *SourceLocation) valueBlockResult {
	if len(instructions) == 0 {
		return continuation
	}
	sequence := &ReactiveSequenceValue{
		Instructions: instructions,
		Id:           continuation.id,
		Value:        continuation.value,
		Loc:          loc,
	}
	return valueBlockResult{block: continuation.block, value: sequence, place: continuation.place, id: continuation.id}
}

// extractValueBlockResult returns the value of the instructions at the end
// of a value block. A value block usually ends in a StoreLocal of a
// temporary, which the reactive function does not need (it has no phis),
// so that store becomes a LoadLocal of the stored value.
func (d *reactiveDriver) extractValueBlockResult(instructions []*Instruction, blockId BlockId, loc *SourceLocation) valueBlockResult {
	Invariant(len(instructions) != 0, InvariantOptions{
		Reason: "Expected non-empty instructions in extractValueBlockResult",
		Loc:    loc,
	})
	instr := instructions[len(instructions)-1]
	place := instr.Lvalue
	var value ReactiveValue = instr.Value
	if store, ok := value.(*StoreLocal); ok && store.Lvalue.Place.Identifier.Name == nil {
		place = store.Lvalue.Place
		value = &LoadLocal{Place: store.Value, Loc: store.Value.Loc}
	}
	if len(instructions) == 1 {
		return valueBlockResult{block: blockId, place: place, value: value, id: instr.Id}
	}
	sequence := &ReactiveSequenceValue{
		Instructions: slices.Clone(instructions[:len(instructions)-1]),
		Id:           instr.Id,
		Value:        value,
		Loc:          loc,
	}
	return valueBlockResult{block: blockId, place: place, value: sequence, id: instr.Id}
}

// valueBlockResultToSequence converts the result of visitValueBlock into a
// SequenceExpression that keeps the instruction with its lvalue, as the
// init and test blocks of for, for-of and for-in loops need. It flattens
// nested SequenceExpressions, which the handling of maybe-throw terminals
// in try blocks can produce.
func (d *reactiveDriver) valueBlockResultToSequence(result valueBlockResult, loc *SourceLocation) *ReactiveSequenceValue {
	var instructions []*ReactiveInstruction
	innerValue := result.value
	for {
		seq, ok := innerValue.(*ReactiveSequenceValue)
		if !ok {
			break
		}
		instructions = append(instructions, seq.Instructions...)
		innerValue = seq.Value
	}
	load, isLoad := innerValue.(*LoadLocal)
	isLoadOfSamePlace := isLoad && load.Place.Identifier.Id == result.place.Identifier.Id
	if !isLoadOfSamePlace {
		instructions = append(instructions, &ReactiveInstruction{
			Id:     result.id,
			Lvalue: result.place,
			Value:  innerValue,
			Loc:    loc,
		})
	}
	if instructions == nil {
		instructions = []*ReactiveInstruction{}
	}
	return &ReactiveSequenceValue{
		Instructions: instructions,
		Id:           result.id,
		Value:        &Primitive{Value: babel.Undefined, Loc: loc},
		Loc:          loc,
	}
}

func (d *reactiveDriver) traverseBlock(block *BasicBlock) *ReactiveBlock {
	blockValue := NewReactiveBlock()
	d.visitBlock(block, blockValue)
	return blockValue
}

func fallthroughLabel(fallthroughId *BlockId) *ReactiveLabel {
	if fallthroughId == nil {
		return nil
	}
	return &ReactiveLabel{Id: *fallthroughId, Implicit: false}
}

func (d *reactiveDriver) push(blockValue *ReactiveBlock, stmt ReactiveStatement) {
	*blockValue = append(*blockValue, stmt)
}

// optionalBlock returns &id, or nil (null) when the condition is false.
func optionalBlock(cond bool, id BlockId) *BlockId {
	if cond {
		return &id
	}
	return nil
}

func (d *reactiveDriver) visitBlock(block *BasicBlock, blockValue *ReactiveBlock) {
	cx := d.cx
	Invariant(!cx.emitted[block.Id], InvariantOptions{
		Reason: "Cannot emit the same block twice: bb" + itoa(int(block.Id)),
		Loc:    GeneratedSource,
	})
	cx.emitted[block.Id] = true
	for _, instruction := range block.Instructions {
		d.push(blockValue, &ReactiveInstructionStatement{Instruction: instruction})
	}

	var scheduleIds []int
	switch terminal := block.Terminal.(type) {
	case *ReturnTerminal:
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveReturnTerminal{Loc: terminal.Loc, Value: terminal.Value, Id: terminal.Id},
		})
	case *ThrowTerminal:
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveThrowTerminal{Loc: terminal.Loc, Value: terminal.Value, Id: terminal.Id},
		})
	case *IfTerminal:
		fallthroughId := optionalBlock(cx.reachable(terminal.Fallthrough) && !cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		alternateId := optionalBlock(terminal.Alternate != terminal.Fallthrough, terminal.Alternate)
		if fallthroughId != nil {
			scheduleIds = append(scheduleIds, cx.schedule(*fallthroughId, "if"))
		}
		var consequent *ReactiveBlock
		if cx.isScheduled(terminal.Consequent) {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'if' where the consequent is already scheduled", Loc: terminal.Loc})
		} else {
			consequent = d.traverseBlock(cx.block(terminal.Consequent))
		}
		var alternate *ReactiveBlock
		if alternateId != nil {
			if cx.isScheduled(*alternateId) {
				Invariant(false, InvariantOptions{Reason: "Unexpected 'if' where the alternate is already scheduled", Loc: terminal.Loc})
			} else {
				alternate = d.traverseBlock(cx.block(*alternateId))
			}
		}
		cx.unscheduleAll(scheduleIds)
		if consequent == nil {
			consequent = d.emptyBlock()
		}
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveIfTerminal{Loc: terminal.Loc, Test: terminal.Test, Consequent: consequent, Alternate: alternate, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *SwitchTerminal:
		fallthroughId := optionalBlock(cx.reachable(terminal.Fallthrough) && !cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		if fallthroughId != nil {
			scheduleIds = append(scheduleIds, cx.schedule(*fallthroughId, "switch"))
		}
		var cases []*ReactiveSwitchCase
		for i := len(terminal.Cases) - 1; i >= 0; i-- {
			c := terminal.Cases[i]
			if cx.isScheduled(c.Block) {
				Invariant(c.Block == terminal.Fallthrough, InvariantOptions{
					Reason: "Unexpected 'switch' where a case is already scheduled and block is not the fallthrough",
					Loc:    terminal.Loc,
				})
				continue
			}
			consequent := d.traverseBlock(cx.block(c.Block))
			scheduleIds = append(scheduleIds, cx.schedule(c.Block, "case"))
			cases = append(cases, &ReactiveSwitchCase{Test: c.Test, Block: consequent})
		}
		slices.Reverse(cases)
		if cases == nil {
			cases = []*ReactiveSwitchCase{}
		}
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveSwitchTerminal{Loc: terminal.Loc, Test: terminal.Test, Cases: cases, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *DoWhileTerminal:
		fallthroughId := optionalBlock(!cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		loopId := optionalBlock(!cx.isScheduled(terminal.Loop) && terminal.Loop != terminal.Fallthrough, terminal.Loop)
		scheduleIds = append(scheduleIds, cx.scheduleLoop(terminal.Fallthrough, terminal.Test, &terminal.Loop))
		var loopBody *ReactiveBlock
		if jsTruthyBlock(loopId) {
			loopBody = d.traverseBlock(cx.block(*loopId))
		} else {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'do-while' where the loop is already scheduled", Loc: terminal.Loc})
		}
		testValue := d.visitValueBlock(terminal.Test, terminal.Loc, nil).value
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveDoWhileTerminal{Loc: terminal.Loc, Test: testValue, Loop: loopBody, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *WhileTerminal:
		fallthroughId := optionalBlock(cx.reachable(terminal.Fallthrough) && !cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		loopId := optionalBlock(!cx.isScheduled(terminal.Loop) && terminal.Loop != terminal.Fallthrough, terminal.Loop)
		scheduleIds = append(scheduleIds, cx.scheduleLoop(terminal.Fallthrough, terminal.Test, &terminal.Loop))
		testValue := d.visitValueBlock(terminal.Test, terminal.Loc, nil).value
		var loopBody *ReactiveBlock
		if jsTruthyBlock(loopId) {
			loopBody = d.traverseBlock(cx.block(*loopId))
		} else {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'while' where the loop is already scheduled", Loc: terminal.Loc})
		}
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveWhileTerminal{Loc: terminal.Loc, Test: testValue, Loop: loopBody, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *ForTerminal:
		loopId := optionalBlock(!cx.isScheduled(terminal.Loop) && terminal.Loop != terminal.Fallthrough, terminal.Loop)
		fallthroughId := optionalBlock(!cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		continueBlock := terminal.Test
		if terminal.Update != nil {
			continueBlock = *terminal.Update
		}
		scheduleIds = append(scheduleIds, cx.scheduleLoop(terminal.Fallthrough, continueBlock, &terminal.Loop))
		init := d.visitValueBlock(terminal.Init, terminal.Loc, nil)
		initValue := d.valueBlockResultToSequence(init, terminal.Loc)
		testValue := d.visitValueBlock(terminal.Test, terminal.Loc, nil).value
		var updateValue ReactiveValue
		if terminal.Update != nil {
			updateValue = d.visitValueBlock(*terminal.Update, terminal.Loc, nil).value
		}
		var loopBody *ReactiveBlock
		if jsTruthyBlock(loopId) {
			loopBody = d.traverseBlock(cx.block(*loopId))
		} else {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'for' where the loop is already scheduled", Loc: terminal.Loc})
		}
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveForTerminal{Loc: terminal.Loc, Init: initValue, Test: testValue, Update: updateValue, Loop: loopBody, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *ForOfTerminal:
		loopId := optionalBlock(!cx.isScheduled(terminal.Loop) && terminal.Loop != terminal.Fallthrough, terminal.Loop)
		fallthroughId := optionalBlock(!cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		scheduleIds = append(scheduleIds, cx.scheduleLoop(terminal.Fallthrough, terminal.Init, &terminal.Loop))
		init := d.visitValueBlock(terminal.Init, terminal.Loc, nil)
		initValue := d.valueBlockResultToSequence(init, terminal.Loc)
		test := d.visitValueBlock(terminal.Test, terminal.Loc, nil)
		testValue := d.valueBlockResultToSequence(test, terminal.Loc)
		var loopBody *ReactiveBlock
		if jsTruthyBlock(loopId) {
			loopBody = d.traverseBlock(cx.block(*loopId))
		} else {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'for-of' where the loop is already scheduled", Loc: terminal.Loc})
		}
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveForOfTerminal{Loc: terminal.Loc, Init: initValue, Test: testValue, Loop: loopBody, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *ForInTerminal:
		loopId := optionalBlock(!cx.isScheduled(terminal.Loop) && terminal.Loop != terminal.Fallthrough, terminal.Loop)
		fallthroughId := optionalBlock(!cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		scheduleIds = append(scheduleIds, cx.scheduleLoop(terminal.Fallthrough, terminal.Init, &terminal.Loop))
		init := d.visitValueBlock(terminal.Init, terminal.Loc, nil)
		initValue := d.valueBlockResultToSequence(init, terminal.Loc)
		var loopBody *ReactiveBlock
		if jsTruthyBlock(loopId) {
			loopBody = d.traverseBlock(cx.block(*loopId))
		} else {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'for-in' where the loop is already scheduled", Loc: terminal.Loc})
		}
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveForInTerminal{Loc: terminal.Loc, Init: initValue, Loop: loopBody, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *BranchTerminal:
		var consequent *ReactiveBlock
		if cx.isScheduled(terminal.Consequent) {
			if break_ := d.visitBreak(terminal.Consequent, terminal.Id, terminal.Loc); break_ != nil {
				consequent = NewReactiveBlock(break_)
			}
		} else {
			consequent = d.traverseBlock(cx.block(terminal.Consequent))
		}
		var alternate *ReactiveBlock
		if cx.isScheduled(terminal.Alternate) {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'branch' where the alternate is already scheduled", Loc: terminal.Loc})
		} else {
			alternate = d.traverseBlock(cx.block(terminal.Alternate))
		}
		if consequent == nil {
			consequent = d.emptyBlock()
		}
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveIfTerminal{Loc: terminal.Loc, Test: terminal.Test, Consequent: consequent, Alternate: alternate, Id: terminal.Id},
		})
	case *LabelTerminal:
		fallthroughId := optionalBlock(cx.reachable(terminal.Fallthrough) && !cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		if fallthroughId != nil {
			scheduleIds = append(scheduleIds, cx.schedule(*fallthroughId, "if"))
		}
		var block *ReactiveBlock
		if cx.isScheduled(terminal.Block) {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'label' where the block is already scheduled", Loc: terminal.Loc})
		} else {
			block = d.traverseBlock(cx.block(terminal.Block))
		}
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Terminal: &ReactiveLabelTerminal{Loc: terminal.Loc, Block: block, Id: terminal.Id},
			Label:    fallthroughLabel(fallthroughId),
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *SequenceTerminal, *OptionalTerminal, *TernaryTerminal, *LogicalTerminal:
		fallthroughBlock, _ := TerminalFallthrough(terminal)
		fallthroughId := optionalBlock(!cx.isScheduled(fallthroughBlock), fallthroughBlock)
		if fallthroughId != nil {
			scheduleIds = append(scheduleIds, cx.schedule(*fallthroughId, "if"))
		}
		result := d.visitValueBlockTerminal(terminal)
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveInstructionStatement{Instruction: &ReactiveInstruction{
			Id:     terminal.GetId(),
			Lvalue: result.place,
			Value:  result.value,
			Loc:    terminal.GetLoc(),
		}})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *GotoTerminal:
		switch terminal.Variant {
		case GotoVariantBreak:
			if break_ := d.visitBreak(terminal.Block, terminal.Id, terminal.Loc); break_ != nil {
				d.push(blockValue, break_)
			}
		case GotoVariantContinue:
			d.push(blockValue, d.visitContinue(terminal.Block, terminal.Id, terminal.Loc))
		case GotoVariantTry:
		default:
			panic("Unexpected goto variant `" + string(terminal.Variant) + "`")
		}
	case *MaybeThrowTerminal:
		// The reactive function does not model maybe-throw terminals; they
		// flatten away.
		if !cx.isScheduled(terminal.Continuation) {
			d.visitBlock(cx.block(terminal.Continuation), blockValue)
		}
	case *TryTerminal:
		fallthroughId := optionalBlock(cx.reachable(terminal.Fallthrough) && !cx.isScheduled(terminal.Fallthrough), terminal.Fallthrough)
		if fallthroughId != nil {
			scheduleIds = append(scheduleIds, cx.schedule(*fallthroughId, "if"))
		}
		cx.scheduleCatchHandler(terminal.Handler)
		block := d.traverseBlock(cx.block(terminal.Block))
		handler := d.traverseBlock(cx.block(terminal.Handler))
		cx.unscheduleAll(scheduleIds)
		d.push(blockValue, &ReactiveTerminalStatement{
			Label:    fallthroughLabel(fallthroughId),
			Terminal: &ReactiveTryTerminal{Loc: terminal.Loc, Block: block, HandlerBinding: terminal.HandlerBinding, Handler: handler, Id: terminal.Id},
		})
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *PrunedScopeTerminal, *ReactiveScopeTerminal:
		var fallthroughBlock, scopeBlock BlockId
		var scope *ReactiveScope
		var loc *SourceLocation
		switch t := terminal.(type) {
		case *PrunedScopeTerminal:
			fallthroughBlock, scopeBlock, scope, loc = t.Fallthrough, t.Block, t.Scope, t.Loc
		case *ReactiveScopeTerminal:
			fallthroughBlock, scopeBlock, scope, loc = t.Fallthrough, t.Block, t.Scope, t.Loc
		}
		fallthroughId := optionalBlock(!cx.isScheduled(fallthroughBlock), fallthroughBlock)
		if fallthroughId != nil {
			scheduleIds = append(scheduleIds, cx.schedule(*fallthroughId, "if"))
			cx.scopeFallthroughs[*fallthroughId] = true
		}
		var block *ReactiveBlock
		if cx.isScheduled(scopeBlock) {
			Invariant(false, InvariantOptions{Reason: "Unexpected 'scope' where the block is already scheduled", Loc: loc})
		} else {
			block = d.traverseBlock(cx.block(scopeBlock))
		}
		cx.unscheduleAll(scheduleIds)
		if _, pruned := terminal.(*PrunedScopeTerminal); pruned {
			d.push(blockValue, &PrunedReactiveScopeBlock{Instructions: block, Scope: scope})
		} else {
			d.push(blockValue, &ReactiveScopeBlock{Instructions: block, Scope: scope})
		}
		if fallthroughId != nil {
			d.visitBlock(cx.block(*fallthroughId), blockValue)
		}
	case *UnreachableTerminal:
	case *UnsupportedTerminal:
		Invariant(false, InvariantOptions{Reason: "Unexpected unsupported terminal", Loc: terminal.Loc})
	default:
		panic("Unexpected terminal")
	}
}

// jsTruthyBlock is the truthiness of a BlockId | null: null and block 0
// are false.
func jsTruthyBlock(id *BlockId) bool {
	return id != nil && *id != 0
}

// visitValueBlock returns the value of the value block blockId: the
// instructions up to the block's branch or goto, following maybe-throw
// terminals and nested value terminals. fallthroughBlock is nil for null.
func (d *reactiveDriver) visitValueBlock(blockId BlockId, loc *SourceLocation, fallthroughBlock *BlockId) valueBlockResult {
	cx := d.cx
	block := cx.block(blockId)
	if fallthroughBlock != nil && blockId == *fallthroughBlock {
		Invariant(false, InvariantOptions{
			Reason:      "Did not expect to reach the fallthrough of a value block",
			Description: Str("Reached bb" + itoa(int(blockId)) + ", which is the fallthrough for this value block"),
			Loc:         loc,
		})
	}
	switch terminal := block.Terminal.(type) {
	case *BranchTerminal:
		if len(block.Instructions) == 0 {
			return valueBlockResult{
				block: block.Id,
				place: terminal.Test,
				value: &LoadLocal{Place: terminal.Test, Loc: terminal.Test.Loc},
				id:    terminal.Id,
			}
		}
		return d.extractValueBlockResult(block.Instructions, block.Id, loc)
	case *GotoTerminal:
		if len(block.Instructions) == 0 {
			Invariant(false, InvariantOptions{
				Reason:      "Unexpected empty block with `goto` terminal",
				Description: Str("Block bb" + itoa(int(block.Id)) + " is empty"),
				Loc:         loc,
			})
		}
		return d.extractValueBlockResult(block.Instructions, block.Id, loc)
	case *MaybeThrowTerminal:
		// If the value block ends in an instruction that may throw, the
		// StoreLocal and goto that end it are split by the maybe-throw:
		// the continuation is an empty block with a goto, and the value is
		// that of this block.
		continuationId := terminal.Continuation
		continuationBlock := cx.block(continuationId)
		if _, isGoto := continuationBlock.Terminal.(*GotoTerminal); len(continuationBlock.Instructions) == 0 && isGoto {
			return d.extractValueBlockResult(block.Instructions, continuationBlock.Id, loc)
		}
		continuation := d.visitValueBlock(continuationId, loc, fallthroughBlock)
		return d.wrapWithSequence(block.Instructions, continuation, loc)
	default:
		// The value block ends in a value terminal: its value and the value
		// of the terminal's fallthroughBlock form a sequence.
		init := d.visitValueBlockTerminal(block.Terminal)
		final := d.visitValueBlock(init.fallthroughBlock, loc, nil)
		instructions := append(slices.Clone(block.Instructions), &ReactiveInstruction{Id: init.id, Loc: loc, Lvalue: init.place, Value: init.value})
		return d.wrapWithSequence(instructions, final, loc)
	}
}

type testBlockBranch struct {
	consequent BlockId
	alternate  BlockId
	loc        *SourceLocation
}

// visitTestBlock visits the test block of a value terminal (optional,
// logical, ternary) and returns its value and the branch that ends it.
func (d *reactiveDriver) visitTestBlock(testBlockId BlockId, loc *SourceLocation, terminalKind string) (valueBlockResult, testBlockBranch) {
	test := d.visitValueBlock(testBlockId, loc, nil)
	testBlock := d.cx.block(test.block)
	branch, ok := testBlock.Terminal.(*BranchTerminal)
	if !ok {
		Invariant(false, InvariantOptions{
			Reason:      "Expected a branch terminal for " + terminalKind + " test block",
			Description: Str("Got `" + testBlock.Terminal.TerminalKind() + "`"),
			Loc:         testBlock.Terminal.GetLoc(),
		})
	}
	return test, testBlockBranch{consequent: branch.Consequent, alternate: branch.Alternate, loc: branch.Loc}
}

type valueTerminalResult struct {
	value            ReactiveValue
	place            *Place
	fallthroughBlock BlockId
	id               InstructionId
}

func (d *reactiveDriver) visitValueBlockTerminal(terminal Terminal) valueTerminalResult {
	switch t := terminal.(type) {
	case *SequenceTerminal:
		block := d.visitValueBlock(t.Block, t.Loc, &t.Fallthrough)
		return valueTerminalResult{value: block.value, place: block.place, fallthroughBlock: t.Fallthrough, id: t.Id}
	case *OptionalTerminal:
		test, branch := d.visitTestBlock(t.Test, t.Loc, "optional")
		consequent := d.visitValueBlock(branch.consequent, t.Loc, &t.Fallthrough)
		call := &ReactiveSequenceValue{
			Instructions: []*ReactiveInstruction{{Id: test.id, Loc: branch.loc, Lvalue: test.place, Value: test.value}},
			Id:           consequent.id,
			Value:        consequent.value,
			Loc:          t.Loc,
		}
		return valueTerminalResult{
			place:            CopyPlace(consequent.place),
			value:            &ReactiveOptionalCallValue{Optional: t.Optional, Value: call, Id: t.Id, Loc: t.Loc},
			fallthroughBlock: t.Fallthrough,
			id:               t.Id,
		}
	case *LogicalTerminal:
		test, branch := d.visitTestBlock(t.Test, t.Loc, "logical")
		leftFinal := d.visitValueBlock(branch.consequent, t.Loc, &t.Fallthrough)
		left := &ReactiveSequenceValue{
			Instructions: []*ReactiveInstruction{{Id: test.id, Loc: t.Loc, Lvalue: test.place, Value: test.value}},
			Id:           leftFinal.id,
			Value:        leftFinal.value,
			Loc:          t.Loc,
		}
		right := d.visitValueBlock(branch.alternate, t.Loc, &t.Fallthrough)
		value := &ReactiveLogicalValue{Operator: t.Operator, Left: left, Right: right.value, Loc: t.Loc}
		return valueTerminalResult{place: CopyPlace(leftFinal.place), value: value, fallthroughBlock: t.Fallthrough, id: t.Id}
	case *TernaryTerminal:
		test, branch := d.visitTestBlock(t.Test, t.Loc, "ternary")
		consequent := d.visitValueBlock(branch.consequent, t.Loc, &t.Fallthrough)
		alternate := d.visitValueBlock(branch.alternate, t.Loc, &t.Fallthrough)
		value := &ReactiveTernaryValue{Test: test.value, Consequent: consequent.value, Alternate: alternate.value, Loc: t.Loc}
		return valueTerminalResult{place: CopyPlace(consequent.place), value: value, fallthroughBlock: t.Fallthrough, id: t.Id}
	case *MaybeThrowTerminal:
		Invariant(false, InvariantOptions{
			Reason: "Unexpected maybe-throw in visitValueBlockTerminal - should be handled in visitValueBlock",
			Loc:    t.Loc,
		})
	case *LabelTerminal:
		ThrowTodo(CompilerErrorDetailOptions{
			Reason: "Support labeled statements combined with value blocks (conditional, logical, optional chaining, etc)",
			Loc:    t.Loc,
		})
	default:
		ThrowTodo(CompilerErrorDetailOptions{
			Reason: "Support `" + terminal.TerminalKind() + "` as a value block terminal (conditional, logical, optional chaining, etc)",
			Loc:    terminal.GetLoc(),
		})
	}
	panic("unreachable")
}

func (d *reactiveDriver) emptyBlock() *ReactiveBlock {
	return NewReactiveBlock()
}

// visitBreak returns the break statement for a goto to block, or nil when
// the goto is the implicit exit of a reactive scope.
func (d *reactiveDriver) visitBreak(block BlockId, id InstructionId, loc *SourceLocation) *ReactiveTerminalStatement {
	target := d.cx.getBreakTarget(block)
	if d.cx.scopeFallthroughs[target.block] {
		Invariant(target.kind == TargetKindImplicit, InvariantOptions{
			Reason: "Expected reactive scope to implicitly break to fallthrough",
			Loc:    loc,
		})
		return nil
	}
	return &ReactiveTerminalStatement{
		Terminal: &ReactiveBreakTerminal{Loc: loc, Target: target.block, Id: id, TargetKind: target.kind},
	}
}

func (d *reactiveDriver) visitContinue(block BlockId, id InstructionId, loc *SourceLocation) *ReactiveTerminalStatement {
	target, ok := d.cx.getContinueTarget(block)
	Invariant(ok, InvariantOptions{
		Reason: "Expected continue target to be scheduled for bb" + itoa(int(block)),
		Loc:    GeneratedSource,
	})
	return &ReactiveTerminalStatement{
		Terminal: &ReactiveContinueTerminal{Loc: loc, Target: target.block, Id: id, TargetKind: target.kind},
	}
}

// controlFlowTarget is a control-flow construct in scope: kind "if",
// "switch", "case" or "loop"; the loop fields are set for "loop".
type controlFlowTarget struct {
	kind          string
	block         BlockId
	id            int
	ownsBlock     bool
	continueBlock BlockId
	loopBlock     *BlockId
	ownsLoop      bool
}

type breakTarget struct {
	block BlockId
	kind  ReactiveTerminalTargetKind
}

type reactiveBuildContext struct {
	ir             *HIR
	nextScheduleId int
	// emitted holds the blocks emitted so far, to catch a block emitted
	// twice.
	emitted           map[BlockId]bool
	scopeFallthroughs map[BlockId]bool
	// scheduled holds the blocks that an enclosing construct will emit,
	// so that nested ones emit a break instead.
	scheduled     map[BlockId]bool
	catchHandlers map[BlockId]bool
	// controlFlowStack holds the control-flow constructs in scope, the
	// innermost last.
	controlFlowStack []*controlFlowTarget
}

func newReactiveBuildContext(ir *HIR) *reactiveBuildContext {
	return &reactiveBuildContext{
		ir:                ir,
		emitted:           map[BlockId]bool{},
		scopeFallthroughs: map[BlockId]bool{},
		scheduled:         map[BlockId]bool{},
		catchHandlers:     map[BlockId]bool{},
	}
}

func (cx *reactiveBuildContext) block(id BlockId) *BasicBlock {
	block, _ := cx.ir.Blocks.Get(id)
	return block
}

func (cx *reactiveBuildContext) scheduleCatchHandler(block BlockId) {
	cx.catchHandlers[block] = true
}

func (cx *reactiveBuildContext) reachable(id BlockId) bool {
	_, unreachable := cx.block(id).Terminal.(*UnreachableTerminal)
	return !unreachable
}

// schedule records that block will be emitted by the construct being
// visited, so that the constructs nested in it do not emit it.
func (cx *reactiveBuildContext) schedule(block BlockId, kind string) int {
	id := cx.nextScheduleId
	cx.nextScheduleId++
	Invariant(!cx.scheduled[block], InvariantOptions{
		Reason: "Break block is already scheduled: bb" + itoa(int(block)),
		Loc:    GeneratedSource,
	})
	cx.scheduled[block] = true
	cx.controlFlowStack = append(cx.controlFlowStack, &controlFlowTarget{block: block, id: id, kind: kind})
	return id
}

func (cx *reactiveBuildContext) scheduleLoop(fallthroughBlock, continueBlock BlockId, loopBlock *BlockId) int {
	id := cx.nextScheduleId
	cx.nextScheduleId++
	ownsBlock := !cx.scheduled[fallthroughBlock]
	cx.scheduled[fallthroughBlock] = true
	Invariant(!cx.scheduled[continueBlock], InvariantOptions{
		Reason: "Continue block is already scheduled: bb" + itoa(int(continueBlock)),
		Loc:    GeneratedSource,
	})
	cx.scheduled[continueBlock] = true
	ownsLoop := false
	if loopBlock != nil {
		ownsLoop = !cx.scheduled[*loopBlock]
		cx.scheduled[*loopBlock] = true
	}
	cx.controlFlowStack = append(cx.controlFlowStack, &controlFlowTarget{
		block:         fallthroughBlock,
		ownsBlock:     ownsBlock,
		id:            id,
		kind:          "loop",
		continueBlock: continueBlock,
		loopBlock:     loopBlock,
		ownsLoop:      ownsLoop,
	})
	return id
}

// unschedule removes the last scheduled target, after its block is
// emitted. A loop unschedules its fallthrough only if it scheduled it.
//
// Upstream tests `last.ownsBlock !== null`, which is true for every loop
// (ownsBlock is a boolean), so a loop would also unschedule a fallthrough
// that an enclosing construct scheduled. The port follows the intent. No
// recorded case has a loop whose fallthrough is already scheduled, so the
// two give the same results there (CHECKLIST.md, phase 9 notes).
func (cx *reactiveBuildContext) unschedule(scheduleId int) {
	n := len(cx.controlFlowStack)
	var last *controlFlowTarget
	if n > 0 {
		last = cx.controlFlowStack[n-1]
		cx.controlFlowStack = cx.controlFlowStack[:n-1]
	}
	Invariant(last != nil && last.id == scheduleId, InvariantOptions{
		Reason: "Can only unschedule the last target",
		Loc:    GeneratedSource,
	})
	if last.kind != "loop" || last.ownsBlock {
		delete(cx.scheduled, last.block)
	}
	if last.kind == "loop" {
		delete(cx.scheduled, last.continueBlock)
		if last.ownsLoop && last.loopBlock != nil {
			delete(cx.scheduled, *last.loopBlock)
		}
	}
}

// unscheduleAll unschedules the targets with the given ids, given in the
// order in which they were scheduled.
func (cx *reactiveBuildContext) unscheduleAll(scheduleIds []int) {
	for i := len(scheduleIds) - 1; i >= 0; i-- {
		cx.unschedule(scheduleIds[i])
	}
}

func (cx *reactiveBuildContext) isScheduled(block BlockId) bool {
	return cx.scheduled[block] || cx.catchHandlers[block]
}

// getBreakTarget returns how a break to block is emitted given the
// constructs in scope: implicit if control reaches the block without a
// break, unlabeled if a plain break reaches it, labeled otherwise.
func (cx *reactiveBuildContext) getBreakTarget(block BlockId) breakTarget {
	hasPrecedingLoop := false
	for i := len(cx.controlFlowStack) - 1; i >= 0; i-- {
		target := cx.controlFlowStack[i]
		if target.block == block {
			var kind ReactiveTerminalTargetKind
			switch {
			case target.kind == "loop":
				// A break out of a loop is explicit, and needs a label only
				// to leave more than the innermost loop.
				if hasPrecedingLoop {
					kind = TargetKindLabeled
				} else {
					kind = TargetKindUnlabeled
				}
			case i == len(cx.controlFlowStack)-1:
				kind = TargetKindImplicit
			default:
				kind = TargetKindLabeled
			}
			return breakTarget{block: target.block, kind: kind}
		}
		hasPrecedingLoop = hasPrecedingLoop || target.kind == "loop"
	}
	Invariant(false, InvariantOptions{Reason: "Expected a break target", Loc: GeneratedSource})
	panic("unreachable")
}

// getContinueTarget returns how a continue to block is emitted, or false
// when no loop in scope continues at block.
func (cx *reactiveBuildContext) getContinueTarget(block BlockId) (breakTarget, bool) {
	hasPrecedingLoop := false
	for i := len(cx.controlFlowStack) - 1; i >= 0; i-- {
		target := cx.controlFlowStack[i]
		if target.kind == "loop" && target.continueBlock == block {
			var kind ReactiveTerminalTargetKind
			switch {
			case hasPrecedingLoop:
				kind = TargetKindLabeled
			case i == len(cx.controlFlowStack)-1:
				kind = TargetKindImplicit
			default:
				kind = TargetKindUnlabeled
			}
			return breakTarget{block: target.block, kind: kind}, true
		}
		hasPrecedingLoop = hasPrecedingLoop || target.kind == "loop"
	}
	return breakTarget{}, false
}
