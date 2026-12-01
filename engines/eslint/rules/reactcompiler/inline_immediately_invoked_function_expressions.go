package reactcompiler

// InlineImmediatelyInvokedFunctionExpressions is
// Inference/InlineImmediatelyInvokedFunctionExpressions.ts: it inlines a
// function expression that is called at once without arguments, such as
// `const x = (() => { ... })();`, into the function that calls it, so that
// the values it produces can be memoized separately.
//
// The block holding the call is split at the call. A function with a single
// exit, a return, is inlined in place: its return becomes an assignment of
// the call's lvalue and a goto to the code after the call. Otherwise the
// block ends in a label terminal whose fallthrough is the code after the
// call, a temporary declared before the label holds the result, and each
// return becomes a store to that temporary and a goto to the fallthrough.
// IIFEs in expression blocks are not inlined, since labels cannot appear
// inside expressions.
func InlineImmediatelyInvokedFunctionExpressions(fn *HIRFunction) {
	// Function expressions assigned to a temporary.
	functions := NewJSMap[IdentifierId, *FunctionExpression]()
	inlinedFunctions := NewJSSet[IdentifierId]()

	// The blocks of the function before inlining; the continuation blocks
	// that splitting creates are appended, so that sequential IIFEs are
	// visited.
	queue := fn.Body.Blocks.Values()
queue:
	for qi := 0; qi < len(queue); qi++ {
		block := queue[qi]
		if !IsStatementBlockKind(block.Kind) {
			continue
		}
		for ii := 0; ii < len(block.Instructions); ii++ {
			instr := block.Instructions[ii]
			switch value := instr.Value.(type) {
			case *FunctionExpression:
				if instr.Lvalue.Identifier.Name == nil {
					functions.Set(instr.Lvalue.Identifier.Id, value)
				}
			case *CallExpression:
				if len(value.Args) != 0 {
					continue
				}
				body, ok := functions.Get(value.Callee.Identifier.Id)
				if !ok {
					continue
				}
				inner := body.LoweredFunc.Func
				if len(inner.Params) > 0 || inner.Async || inner.Generator {
					continue
				}
				inlinedFunctions.Add(value.Callee.Identifier.Id)

				continuationBlockId := fn.Env.NextBlockId()
				continuationBlock := &BasicBlock{
					Id:           continuationBlockId,
					Instructions: append([]*Instruction{}, block.Instructions[ii+1:]...),
					Kind:         block.Kind,
					Phis:         NewJSSet[*Phi](),
					Preds:        NewJSSet[BlockId](),
					Terminal:     block.Terminal,
				}
				fn.Body.Blocks.Set(continuationBlockId, continuationBlock)

				block.Instructions = block.Instructions[:ii:ii]

				if iifeHasSingleExitReturnTerminal(inner) {
					block.Terminal = &GotoTerminal{
						Block:   inner.Body.Entry,
						Id:      block.Terminal.GetId(),
						Loc:     block.Terminal.GetLoc(),
						Variant: GotoVariantBreak,
					}
					for _, innerBlock := range inner.Body.Blocks.Values() {
						if ret, ok := innerBlock.Terminal.(*ReturnTerminal); ok {
							innerBlock.Instructions = append(innerBlock.Instructions, &Instruction{
								Id:     MakeInstructionId(0),
								Loc:    ret.Loc,
								Lvalue: instr.Lvalue,
								Value:  &LoadLocal{Loc: ret.Loc, Place: ret.Value},
							})
							innerBlock.Terminal = &GotoTerminal{
								Block:   continuationBlockId,
								Id:      ret.Id,
								Loc:     ret.Loc,
								Variant: GotoVariantBreak,
							}
						}
					}
					for id, innerBlock := range inner.Body.Blocks.All() {
						innerBlock.Preds.Clear()
						fn.Body.Blocks.Set(id, innerBlock)
					}
				} else {
					block.Terminal = &LabelTerminal{
						Block:       inner.Body.Entry,
						Id:          MakeInstructionId(0),
						Fallthrough: continuationBlockId,
						Loc:         block.Terminal.GetLoc(),
					}
					result := instr.Lvalue
					iifeDeclareTemporary(fn.Env, block, result)
					if result.Identifier.Name == nil {
						PromoteTemporary(result.Identifier)
					}
					for id, innerBlock := range inner.Body.Blocks.All() {
						innerBlock.Preds.Clear()
						iifeRewriteBlock(fn.Env, innerBlock, continuationBlockId, result)
						fn.Body.Blocks.Set(id, innerBlock)
					}
				}

				queue = append(queue, continuationBlock)
				continue queue
			default:
				for place := range EachInstructionValueOperand(instr.Value) {
					// Any other use of a function expression means it is not
					// an IIFE.
					functions.Delete(place.Identifier.Id)
				}
			}
		}
	}

	if inlinedFunctions.Len() != 0 {
		for _, block := range fn.Body.Blocks.Values() {
			RetainWhere(&block.Instructions, func(instr *Instruction, _ int) bool {
				return !inlinedFunctions.Has(instr.Lvalue.Identifier.Id)
			})
		}
		// Changed terminals may leave blocks unreachable.
		ReversePostorderBlocks(fn.Body)
		MarkInstructionIds(fn.Body)
		MarkPredecessors(fn.Body)
		MergeConsecutiveBlocks(fn)
	}
}

// iifeHasSingleExitReturnTerminal reports whether the function has a
// single exit terminal (return or throw), which is a return.
func iifeHasSingleExitReturnTerminal(fn *HIRFunction) bool {
	hasReturn := false
	exitCount := 0
	for _, block := range fn.Body.Blocks.Values() {
		switch block.Terminal.(type) {
		case *ReturnTerminal:
			hasReturn = true
			exitCount++
		case *ThrowTerminal:
			exitCount++
		}
	}
	return exitCount == 1 && hasReturn
}

// iifeRewriteBlock replaces a return terminal of the block with a store of
// the returned value to returnValue and a goto to returnTarget.
func iifeRewriteBlock(env *Environment, block *BasicBlock, returnTarget BlockId, returnValue *Place) {
	terminal, ok := block.Terminal.(*ReturnTerminal)
	if !ok {
		return
	}
	block.Instructions = append(block.Instructions, &Instruction{
		Id:     MakeInstructionId(0),
		Loc:    terminal.Loc,
		Lvalue: CreateTemporaryPlace(env, terminal.Loc),
		Value: &StoreLocal{
			Lvalue: LValue{Kind: InstructionKindReassign, Place: CopyPlace(returnValue)},
			Value:  terminal.Value,
			Loc:    terminal.Loc,
		},
	})
	block.Terminal = &GotoTerminal{
		Block:   returnTarget,
		Id:      MakeInstructionId(0),
		Variant: GotoVariantBreak,
		Loc:     terminal.Loc,
	}
}

// iifeDeclareTemporary declares result with let at the end of block.
func iifeDeclareTemporary(env *Environment, block *BasicBlock, result *Place) {
	block.Instructions = append(block.Instructions, &Instruction{
		Id:     MakeInstructionId(0),
		Loc:    GeneratedSource,
		Lvalue: CreateTemporaryPlace(env, result.Loc),
		Value: &DeclareLocal{
			Lvalue: LValue{Place: result, Kind: InstructionKindLet},
			Loc:    result.Loc,
		},
	})
}
