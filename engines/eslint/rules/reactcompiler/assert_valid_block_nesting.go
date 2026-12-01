package reactcompiler

import "sort"

// This file is HIR/AssertValidBlockNesting.ts.

// GetScopes returns the reactive scopes with a non-empty range of the
// places of the function's instructions and terminals, in order of first
// use.
func GetScopes(fn *HIRFunction) *JSSet[*ReactiveScope] {
	scopes := NewJSSet[*ReactiveScope]()
	visitPlace := func(place *Place) {
		scope := place.Identifier.Scope
		if scope != nil && scope.Range.Start != scope.Range.End {
			scopes.Add(scope)
		}
	}
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			for operand := range EachInstructionLValue(instr) {
				visitPlace(operand)
			}
			for operand := range EachInstructionOperand(instr) {
				visitPlace(operand)
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			visitPlace(operand)
		}
	}
	return scopes
}

// RangePreOrderComparator orders ranges by start, then by descending end.
func RangePreOrderComparator(a, b MutableRange) int {
	if startDiff := int(a.Start) - int(b.Start); startDiff != 0 {
		return startDiff
	}
	return int(b.End) - int(a.End)
}

// RecursivelyTraverseItems sorts items (stably) by RangePreOrderComparator
// and calls enter and exit for them as for a tree of nested ranges. It
// raises an invariant for two ranges that overlap without nesting.
func RecursivelyTraverseItems[T any, C any](items []T, getRange func(T) MutableRange, context C, enter, exit func(T, C)) {
	sort.SliceStable(items, func(i, j int) bool {
		return RangePreOrderComparator(getRange(items[i]), getRange(items[j])) < 0
	})
	var activeItems []T
	ranges := make([]MutableRange, len(items))
	for i, item := range items {
		ranges[i] = getRange(item)
	}
	for i := 0; i < len(items); i++ {
		curr := items[i]
		currRange := ranges[i]
		for j := len(activeItems) - 1; j >= 0; j-- {
			maybeParent := activeItems[j]
			maybeParentRange := getRange(maybeParent)
			disjoint := currRange.Start >= maybeParentRange.End
			nested := currRange.End <= maybeParentRange.End
			Invariant(disjoint || nested, InvariantOptions{
				Reason: "Invalid nesting in program blocks or scopes",
				Description: Str("Items overlap but are not nested: " + itoa(int(maybeParentRange.Start)) + ":" +
					itoa(int(maybeParentRange.End)) + "(" + itoa(int(currRange.Start)) + ":" + itoa(int(currRange.End)) + ")"),
				Loc: GeneratedSource,
			})
			if disjoint {
				exit(maybeParent, context)
				activeItems = activeItems[:j]
			} else {
				break
			}
		}
		enter(curr, context)
		activeItems = append(activeItems, curr)
	}
	for len(activeItems) > 0 {
		curr := activeItems[len(activeItems)-1]
		activeItems = activeItems[:len(activeItems)-1]
		exit(curr, context)
	}
}

// nestingBlock is a scope or the subtree of a terminal with a fallthrough,
// as a range of instruction ids.
type nestingBlock struct {
	kind  string
	id    int
	start InstructionId
	end   InstructionId
}

// AssertValidBlockNesting checks that the ranges of the reactive scopes
// and of the terminals with a fallthrough nest.
func AssertValidBlockNesting(fn *HIRFunction) {
	scopes := GetScopes(fn)
	var blocks []nestingBlock
	for scope := range scopes.All() {
		blocks = append(blocks, nestingBlock{kind: "Scope", id: int(scope.Id), start: scope.Range.Start, end: scope.Range.End})
	}
	for _, block := range fn.Body.Blocks.All() {
		fallthroughId, ok := TerminalFallthrough(block.Terminal)
		if !ok {
			continue
		}
		ft, _ := fn.Body.Blocks.Get(fallthroughId)
		end := ft.Terminal.GetId()
		if len(ft.Instructions) > 0 {
			end = ft.Instructions[0].Id
		}
		blocks = append(blocks, nestingBlock{kind: "ProgramBlockSubtree", id: int(block.Id), start: block.Terminal.GetId(), end: end})
	}
	noOp := func(nestingBlock, any) {}
	RecursivelyTraverseItems(blocks, func(b nestingBlock) MutableRange {
		return MutableRange{Start: b.start, End: b.end}
	}, any(nil), noOp, noOp)
}
