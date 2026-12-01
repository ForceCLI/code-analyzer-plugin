package reactcompiler

import "strconv"

// This file is HIR/CollectOptionalChainDependencies.ts.

// OptionalChainSidemap is what CollectOptionalChainSidemap finds in the
// optional chains of a function and its inner functions.
type OptionalChainSidemap struct {
	// TemporariesReadInOptional maps the temporaries of optional chains to
	// the path they read (a?.b rather than a.b), for dependencies. Nothing
	// is stored for outer phis.
	TemporariesReadInOptional *JSMap[IdentifierId, *ReactiveScopeDependency]
	// ProcessedInstrsInOptional holds the instructions (*Instruction: the
	// StoreLocals) and test terminals (Terminal) of the optional chains
	// that the sidemap describes, which PropagateScopeDependenciesHIR does
	// not take dependencies from. Instruction ids are not unique across
	// inner functions, so they are identified by pointer.
	ProcessedInstrsInOptional *JSSet[any]
	// HoistableObjects maps the block of an optional terminal to the
	// optional chain from which non-optional property loads can be
	// evaluated there: given a?.b.c, loads from a?.b at the optional
	// terminal of the load of c.
	HoistableObjects *JSMap[BlockId, *ReactiveScopeDependency]
}

type optionalTraversalContext struct {
	currFn *HIRFunction
	blocks *JSMap[BlockId, *BasicBlock]
	// seenOptionals keeps the outer traversal from visiting nested
	// optionals again.
	seenOptionals             *JSSet[BlockId]
	processedInstrsInOptional *JSSet[any]
	temporariesReadInOptional *JSMap[IdentifierId, *ReactiveScopeDependency]
	hoistableObjects          *JSMap[BlockId, *ReactiveScopeDependency]
}

// CollectOptionalChainSidemap collects the dependencies read by the
// optional chains of a function and its inner functions.
func CollectOptionalChainSidemap(fn *HIRFunction) *OptionalChainSidemap {
	context := &optionalTraversalContext{
		currFn:                    fn,
		blocks:                    fn.Body.Blocks,
		seenOptionals:             NewJSSet[BlockId](),
		processedInstrsInOptional: NewJSSet[any](),
		temporariesReadInOptional: NewJSMap[IdentifierId, *ReactiveScopeDependency](),
		hoistableObjects:          NewJSMap[BlockId, *ReactiveScopeDependency](),
	}
	optionalTraverseFunction(fn, context)
	return &OptionalChainSidemap{
		TemporariesReadInOptional: context.temporariesReadInOptional,
		ProcessedInstrsInOptional: context.processedInstrsInOptional,
		HoistableObjects:          context.hoistableObjects,
	}
}

func optionalTraverseFunction(fn *HIRFunction, context *optionalTraversalContext) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			var inner *HIRFunction
			switch value := instr.Value.(type) {
			case *FunctionExpression:
				inner = value.LoweredFunc.Func
			case *ObjectMethod:
				inner = value.LoweredFunc.Func
			}
			if inner != nil {
				innerContext := *context
				innerContext.currFn = inner
				innerContext.blocks = inner.Body.Blocks
				optionalTraverseFunction(inner, &innerContext)
			}
		}
		if optional, ok := block.Terminal.(*OptionalTerminal); ok && !context.seenOptionals.Has(block.Id) {
			traverseOptionalBlock(block, optional, context, nil)
		}
	}
}

// optionalTestBlockMatch is what matchOptionalTestBlock finds in the
// consequent block of an optional's test.
type optionalTestBlockMatch struct {
	consequentId    IdentifierId
	property        PropertyLiteral
	propertyId      IdentifierId
	storeLocalInstr *Instruction
	consequentGoto  BlockId
	propertyLoadLoc *SourceLocation
}

// matchOptionalTestBlock matches the consequent and alternate blocks of an
// optional. It returns the property load of the consequent block, or nil
// if the consequent block is not a simple PropertyLoad.
func matchOptionalTestBlock(terminal *BranchTerminal, blocks *JSMap[BlockId, *BasicBlock]) *optionalTestBlockMatch {
	consequentBlock := AssertNonNull(blocks.Get(terminal.Consequent))
	if len(consequentBlock.Instructions) != 2 {
		return nil
	}
	propertyLoadInstr := consequentBlock.Instructions[0]
	propertyLoad, ok := propertyLoadInstr.Value.(*PropertyLoad)
	if !ok {
		return nil
	}
	storeLocalInstr := consequentBlock.Instructions[1]
	storeLocal, ok := storeLocalInstr.Value.(*StoreLocal)
	if !ok {
		return nil
	}
	Invariant(propertyLoad.Object.Identifier.Id == terminal.Test.Identifier.Id, InvariantOptions{
		Reason: "[OptionalChainDeps] Inconsistent optional chaining property load",
		Description: Str("Test=" + PrintIdentifier(terminal.Test.Identifier) +
			" PropertyLoad base=" + PrintIdentifier(propertyLoad.Object.Identifier)),
		Loc: propertyLoadInstr.Loc,
	})
	Invariant(storeLocal.Value.Identifier.Id == propertyLoadInstr.Lvalue.Identifier.Id, InvariantOptions{
		Reason: "[OptionalChainDeps] Unexpected storeLocal",
		Loc:    propertyLoadInstr.Loc,
	})
	consequentGoto, ok := consequentBlock.Terminal.(*GotoTerminal)
	if !ok || consequentGoto.Variant != GotoVariantBreak {
		return nil
	}
	alternate := AssertNonNull(blocks.Get(terminal.Alternate))
	alternateMatches := len(alternate.Instructions) == 2
	if alternateMatches {
		_, isPrimitive := alternate.Instructions[0].Value.(*Primitive)
		_, isStoreLocal := alternate.Instructions[1].Value.(*StoreLocal)
		alternateMatches = isPrimitive && isStoreLocal
	}
	Invariant(alternateMatches, InvariantOptions{
		Reason: "Unexpected alternate structure",
		Loc:    terminal.Loc,
	})
	return &optionalTestBlockMatch{
		consequentId:    storeLocal.Lvalue.Place.Identifier.Id,
		property:        propertyLoad.Property,
		propertyId:      propertyLoadInstr.Lvalue.Identifier.Id,
		storeLocalInstr: storeLocalInstr,
		consequentGoto:  consequentGoto.Block,
		propertyLoadLoc: propertyLoadInstr.Loc,
	}
}

// traverseOptionalBlock visits an optional block and the blocks it refers
// to, transitively, and collects the sidemaps of its dependencies. It
// returns the identifier of the optional's value if the block and every
// optional block it refers to are exactly a chain of property loads, and
// false otherwise. outerAlternate is nil for null.
func traverseOptionalBlock(block *BasicBlock, optional *OptionalTerminal, context *optionalTraversalContext, outerAlternate *BlockId) (IdentifierId, bool) {
	context.seenOptionals.Add(block.Id)
	maybeTest, _ := context.blocks.Get(optional.Test)
	var test *BranchTerminal
	var baseObject *ReactiveScopeDependency
	switch maybeTestTerminal := maybeTest.Terminal.(type) {
	case *BranchTerminal:
		Invariant(optional.Optional, InvariantOptions{
			Reason: "[OptionalChainDeps] Expect base case to be always optional",
			Loc:    optional.Loc,
		})
		// The base expressions of optionals are in value blocks, which
		// scope boundaries cannot interrupt, so the only dependencies that
		// can be hoisted out of optional chains are chains of property
		// loads with no other instructions. Only such base expressions
		// are matched.
		if len(maybeTest.Instructions) == 0 {
			return 0, false
		}
		loadLocal, ok := maybeTest.Instructions[0].Value.(*LoadLocal)
		if !ok {
			return 0, false
		}
		path := DependencyPath{}
		for i := 1; i < len(maybeTest.Instructions); i++ {
			instrVal := maybeTest.Instructions[i].Value
			prevInstr := maybeTest.Instructions[i-1]
			load, ok := instrVal.(*PropertyLoad)
			if !ok || load.Object.Identifier.Id != prevInstr.Lvalue.Identifier.Id {
				return 0, false
			}
			path = append(path, DependencyPathEntry{Property: load.Property, Optional: false, Loc: load.Loc})
		}
		Invariant(maybeTestTerminal.Test.Identifier.Id == maybeTest.Instructions[len(maybeTest.Instructions)-1].Lvalue.Identifier.Id, InvariantOptions{
			Reason: "[OptionalChainDeps] Unexpected test expression",
			Loc:    maybeTestTerminal.Loc,
		})
		baseObject = &ReactiveScopeDependency{
			Identifier: loadLocal.Place.Identifier,
			Reactive:   loadLocal.Place.Reactive,
			Path:       path,
			Loc:        loadLocal.Place.Loc,
		}
		test = maybeTestTerminal
	case *OptionalTerminal:
		// This is <inner optional>?.property (optional), <inner
		// optional>.property (not optional), <inner optional> with another
		// operation, or the base block of an optional with a separate
		// nested optional chain, as in a(c?.d)?.d.
		testBlock, _ := context.blocks.Get(maybeTestTerminal.Fallthrough)
		// The fallthrough of the inner optional should be a block without
		// instructions whose terminal tests the temporary that the
		// StoreLocal wrote.
		testBlockTerminal, ok := testBlock.Terminal.(*BranchTerminal)
		if !ok {
			return 0, false
		}
		// The inner optional chains are collected whether or not the
		// outer one matches a PropertyLoad.
		alternate := testBlockTerminal.Alternate
		innerOptional, ok := traverseOptionalBlock(maybeTest, maybeTestTerminal, context, &alternate)
		if !ok {
			return 0, false
		}
		// The inner optional may not be part of the outer one's chain, as
		// in a(c?.d)?.d, where the outer base calls a with c?.d.
		if testBlockTerminal.Test.Identifier.Id != innerOptional {
			return 0, false
		}
		if !optional.Optional {
			// A non-optional load in an optional chain (the load of c in
			// a?.b.c) makes property loads from the inner optional's value
			// hoistable.
			context.hoistableObjects.Set(block.Id, AssertNonNull(context.temporariesReadInOptional.Get(innerOptional)))
		}
		baseObject = AssertNonNull(context.temporariesReadInOptional.Get(innerOptional))
		test = testBlockTerminal
	default:
		return 0, false
	}

	if outerAlternate != nil && test.Alternate == *outerAlternate {
		Invariant(len(block.Instructions) == 0, InvariantOptions{
			Reason: "[OptionalChainDeps] Unexpected instructions an inner optional block. " +
				"This indicates that the compiler may be incorrectly concatenating two unrelated optional chains",
			Loc: optional.Loc,
		})
	}
	match := matchOptionalTestBlock(test, context.blocks)
	if match == nil {
		// The consequent of the optional chain is not hoistable, as in
		// a?.[computed()].
		return 0, false
	}
	Invariant(match.consequentGoto == optional.Fallthrough, InvariantOptions{
		Reason:      "[OptionalChainDeps] Unexpected optional goto-fallthrough",
		Description: Str(strconv.Itoa(int(match.consequentGoto)) + " != " + strconv.Itoa(int(optional.Fallthrough))),
		Loc:         optional.Loc,
	})
	path := make(DependencyPath, len(baseObject.Path), len(baseObject.Path)+1)
	copy(path, baseObject.Path)
	path = append(path, DependencyPathEntry{
		Property: match.property,
		Optional: optional.Optional,
		Loc:      match.propertyLoadLoc,
	})
	load := &ReactiveScopeDependency{
		Identifier: baseObject.Identifier,
		Reactive:   baseObject.Reactive,
		Path:       path,
		Loc:        match.propertyLoadLoc,
	}
	context.processedInstrsInOptional.Add(match.storeLocalInstr)
	context.processedInstrsInOptional.Add(Terminal(test))
	context.temporariesReadInOptional.Set(match.consequentId, load)
	context.temporariesReadInOptional.Set(match.propertyId, load)
	return match.consequentId, true
}
