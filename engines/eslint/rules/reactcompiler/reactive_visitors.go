package reactcompiler

import (
	"iter"
	"slices"
)

// This file is ReactiveScopes/visitors.ts.
//
// Upstream's ReactiveFunctionVisitor and ReactiveFunctionTransform are
// classes whose methods subclasses override. Here they are the interfaces
// ReactiveVisitor and ReactiveTransform; ReactiveVisitorBase and
// ReactiveTransformBase hold the default methods and call the other
// methods through Self, so that a visitor that embeds a base and
// overrides a method is called back as upstream's `this` is. A visitor
// sets Self to itself (SetSelf) before it is used.
//
// visitReactiveFunctionValue and transformReactiveFunctionValue are not
// ported: no method of the classes calls them, so overriding them has no
// effect upstream.

// ReactiveVisitor is ReactiveFunctionVisitor<TState>.
type ReactiveVisitor[S any] interface {
	VisitID(id InstructionId, state S)
	VisitParam(place *Place, state S)
	VisitLValue(id InstructionId, lvalue *Place, state S)
	VisitPlace(id InstructionId, place *Place, state S)
	VisitValue(id InstructionId, value ReactiveValue, state S)
	TraverseValue(id InstructionId, value ReactiveValue, state S)
	VisitInstruction(instruction *ReactiveInstruction, state S)
	TraverseInstruction(instruction *ReactiveInstruction, state S)
	VisitTerminal(stmt *ReactiveTerminalStatement, state S)
	TraverseTerminal(stmt *ReactiveTerminalStatement, state S)
	VisitScope(scope *ReactiveScopeBlock, state S)
	TraverseScope(scope *ReactiveScopeBlock, state S)
	VisitPrunedScope(scope *PrunedReactiveScopeBlock, state S)
	TraversePrunedScope(scope *PrunedReactiveScopeBlock, state S)
	VisitBlock(block *ReactiveBlock, state S)
	TraverseBlock(block *ReactiveBlock, state S)
	VisitHirFunction(fn *HIRFunction, state S)
}

// VisitReactiveFunction visits the body of the function.
func VisitReactiveFunction[S any](fn *ReactiveFunction, visitor ReactiveVisitor[S], state S) {
	visitor.VisitBlock(fn.Body, state)
}

// ReactiveVisitorBase holds the methods of ReactiveFunctionVisitor.
type ReactiveVisitorBase[S any] struct {
	Self ReactiveVisitor[S]
}

// SetSelf sets the visitor whose methods the base methods call.
func (b *ReactiveVisitorBase[S]) SetSelf(self ReactiveVisitor[S]) {
	b.Self = self
}

func (b *ReactiveVisitorBase[S]) VisitID(InstructionId, S)             {}
func (b *ReactiveVisitorBase[S]) VisitParam(*Place, S)                 {}
func (b *ReactiveVisitorBase[S]) VisitLValue(InstructionId, *Place, S) {}
func (b *ReactiveVisitorBase[S]) VisitPlace(InstructionId, *Place, S)  {}
func (b *ReactiveVisitorBase[S]) VisitValue(id InstructionId, value ReactiveValue, state S) {
	b.Self.TraverseValue(id, value, state)
}

func (b *ReactiveVisitorBase[S]) TraverseValue(id InstructionId, value ReactiveValue, state S) {
	switch v := value.(type) {
	case *ReactiveOptionalCallValue:
		b.Self.VisitValue(id, v.Value, state)
	case *ReactiveLogicalValue:
		b.Self.VisitValue(id, v.Left, state)
		b.Self.VisitValue(id, v.Right, state)
	case *ReactiveTernaryValue:
		b.Self.VisitValue(id, v.Test, state)
		b.Self.VisitValue(id, v.Consequent, state)
		b.Self.VisitValue(id, v.Alternate, state)
	case *ReactiveSequenceValue:
		for _, instr := range v.Instructions {
			b.Self.VisitInstruction(instr, state)
		}
		b.Self.VisitValue(v.Id, v.Value, state)
	default:
		for place := range EachInstructionValueOperand(value) {
			b.Self.VisitPlace(id, place, state)
		}
	}
}

func (b *ReactiveVisitorBase[S]) VisitInstruction(instruction *ReactiveInstruction, state S) {
	b.Self.TraverseInstruction(instruction, state)
}

func (b *ReactiveVisitorBase[S]) TraverseInstruction(instruction *ReactiveInstruction, state S) {
	b.Self.VisitID(instruction.Id, state)
	for operand := range EachInstructionLValue(instruction) {
		b.Self.VisitLValue(instruction.Id, operand, state)
	}
	b.Self.VisitValue(instruction.Id, instruction.Value, state)
}

func (b *ReactiveVisitorBase[S]) VisitTerminal(stmt *ReactiveTerminalStatement, state S) {
	b.Self.TraverseTerminal(stmt, state)
}

func (b *ReactiveVisitorBase[S]) TraverseTerminal(stmt *ReactiveTerminalStatement, state S) {
	terminal := stmt.Terminal
	b.Self.VisitID(terminal.GetId(), state)
	switch t := terminal.(type) {
	case *ReactiveBreakTerminal, *ReactiveContinueTerminal:
	case *ReactiveReturnTerminal:
		b.Self.VisitPlace(t.Id, t.Value, state)
	case *ReactiveThrowTerminal:
		b.Self.VisitPlace(t.Id, t.Value, state)
	case *ReactiveForTerminal:
		b.Self.VisitValue(t.Id, t.Init, state)
		b.Self.VisitValue(t.Id, t.Test, state)
		b.Self.VisitBlock(t.Loop, state)
		if t.Update != nil {
			b.Self.VisitValue(t.Id, t.Update, state)
		}
	case *ReactiveForOfTerminal:
		b.Self.VisitValue(t.Id, t.Init, state)
		b.Self.VisitValue(t.Id, t.Test, state)
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveForInTerminal:
		b.Self.VisitValue(t.Id, t.Init, state)
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveDoWhileTerminal:
		b.Self.VisitBlock(t.Loop, state)
		b.Self.VisitValue(t.Id, t.Test, state)
	case *ReactiveWhileTerminal:
		b.Self.VisitValue(t.Id, t.Test, state)
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveIfTerminal:
		b.Self.VisitPlace(t.Id, t.Test, state)
		b.Self.VisitBlock(t.Consequent, state)
		if t.Alternate != nil {
			b.Self.VisitBlock(t.Alternate, state)
		}
	case *ReactiveSwitchTerminal:
		b.Self.VisitPlace(t.Id, t.Test, state)
		for _, c := range t.Cases {
			if c.Test != nil {
				b.Self.VisitPlace(t.Id, c.Test, state)
			}
			if c.Block != nil {
				b.Self.VisitBlock(c.Block, state)
			}
		}
	case *ReactiveLabelTerminal:
		b.Self.VisitBlock(t.Block, state)
	case *ReactiveTryTerminal:
		b.Self.VisitBlock(t.Block, state)
		b.Self.VisitBlock(t.Handler, state)
	default:
		panic("Unexpected terminal kind `" + terminal.ReactiveTerminalKind() + "`")
	}
}

func (b *ReactiveVisitorBase[S]) VisitScope(scope *ReactiveScopeBlock, state S) {
	b.Self.TraverseScope(scope, state)
}

func (b *ReactiveVisitorBase[S]) TraverseScope(scope *ReactiveScopeBlock, state S) {
	b.Self.VisitBlock(scope.Instructions, state)
}

func (b *ReactiveVisitorBase[S]) VisitPrunedScope(scope *PrunedReactiveScopeBlock, state S) {
	b.Self.TraversePrunedScope(scope, state)
}

func (b *ReactiveVisitorBase[S]) TraversePrunedScope(scope *PrunedReactiveScopeBlock, state S) {
	b.Self.VisitBlock(scope.Instructions, state)
}

func (b *ReactiveVisitorBase[S]) VisitBlock(block *ReactiveBlock, state S) {
	b.Self.TraverseBlock(block, state)
}

func (b *ReactiveVisitorBase[S]) TraverseBlock(block *ReactiveBlock, state S) {
	for _, stmt := range *block {
		switch s := stmt.(type) {
		case *ReactiveInstructionStatement:
			b.Self.VisitInstruction(s.Instruction, state)
		case *ReactiveScopeBlock:
			b.Self.VisitScope(s, state)
		case *PrunedReactiveScopeBlock:
			b.Self.VisitPrunedScope(s, state)
		case *ReactiveTerminalStatement:
			b.Self.VisitTerminal(s, state)
		default:
			panic("Unexpected instruction kind `" + stmt.ReactiveStatementKind() + "`")
		}
	}
}

func (b *ReactiveVisitorBase[S]) VisitHirFunction(fn *HIRFunction, state S) {
	for _, param := range fn.Params {
		var place *Place
		switch p := param.(type) {
		case *Place:
			place = p
		case *SpreadPattern:
			place = p.Place
		}
		b.Self.VisitParam(place, state)
	}
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			b.Self.VisitInstruction(instr, state)
			switch v := instr.Value.(type) {
			case *FunctionExpression:
				b.Self.VisitHirFunction(v.LoweredFunc.Func, state)
			case *ObjectMethod:
				b.Self.VisitHirFunction(v.LoweredFunc.Func, state)
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			b.Self.VisitPlace(block.Terminal.GetId(), operand, state)
		}
	}
}

// TransformKind is the kind of a Transformed: what to do with a statement.
type TransformKind int

const (
	TransformKeep TransformKind = iota
	TransformRemove
	TransformReplace
	TransformReplaceMany
)

// Transformed is Transformed<ReactiveStatement>: keep or remove the
// statement, or replace it with Value or with Values.
type Transformed struct {
	Kind   TransformKind
	Value  ReactiveStatement
	Values []ReactiveStatement
}

// TransformedValue is keep (Replace false) or replace with Value.
type TransformedValue struct {
	Replace bool
	Value   ReactiveValue
}

// ReactiveTransform is ReactiveFunctionTransform<TState>.
type ReactiveTransform[S any] interface {
	ReactiveVisitor[S]
	TransformInstruction(instruction *ReactiveInstruction, state S) Transformed
	TransformTerminal(stmt *ReactiveTerminalStatement, state S) Transformed
	TransformScope(scope *ReactiveScopeBlock, state S) Transformed
	TransformPrunedScope(scope *PrunedReactiveScopeBlock, state S) Transformed
	TransformValue(id InstructionId, value ReactiveValue, state S) TransformedValue
}

// ReactiveTransformBase holds the methods of ReactiveFunctionTransform.
type ReactiveTransformBase[S any] struct {
	ReactiveVisitorBase[S]
	TSelf ReactiveTransform[S]
}

// SetSelf sets the transform whose methods the base methods call.
func (b *ReactiveTransformBase[S]) SetSelf(self ReactiveTransform[S]) {
	b.Self = self
	b.TSelf = self
}

func (b *ReactiveTransformBase[S]) TraverseBlock(block *ReactiveBlock, state S) {
	var nextBlock *ReactiveBlock
	for i := 0; i < len(*block); i++ {
		instr := (*block)[i]
		var transformed Transformed
		switch s := instr.(type) {
		case *ReactiveInstructionStatement:
			transformed = b.TSelf.TransformInstruction(s.Instruction, state)
		case *ReactiveScopeBlock:
			transformed = b.TSelf.TransformScope(s, state)
		case *PrunedReactiveScopeBlock:
			transformed = b.TSelf.TransformPrunedScope(s, state)
		case *ReactiveTerminalStatement:
			transformed = b.TSelf.TransformTerminal(s, state)
		default:
			panic("Unexpected instruction kind `" + instr.ReactiveStatementKind() + "`")
		}
		switch transformed.Kind {
		case TransformKeep:
			if nextBlock != nil {
				*nextBlock = append(*nextBlock, instr)
			}
		case TransformRemove:
			if nextBlock == nil {
				nextBlock = NewReactiveBlock(slices.Clone((*block)[:i])...)
			}
		case TransformReplace:
			if nextBlock == nil {
				nextBlock = NewReactiveBlock(slices.Clone((*block)[:i])...)
			}
			*nextBlock = append(*nextBlock, transformed.Value)
		case TransformReplaceMany:
			if nextBlock == nil {
				nextBlock = NewReactiveBlock(slices.Clone((*block)[:i])...)
			}
			*nextBlock = append(*nextBlock, transformed.Values...)
		}
	}
	if nextBlock != nil {
		*block = append((*block)[:0:0], *nextBlock...)
	}
}

func (b *ReactiveTransformBase[S]) TransformInstruction(instruction *ReactiveInstruction, state S) Transformed {
	b.Self.VisitInstruction(instruction, state)
	return Transformed{Kind: TransformKeep}
}

func (b *ReactiveTransformBase[S]) TransformTerminal(stmt *ReactiveTerminalStatement, state S) Transformed {
	b.Self.VisitTerminal(stmt, state)
	return Transformed{Kind: TransformKeep}
}

func (b *ReactiveTransformBase[S]) TransformScope(scope *ReactiveScopeBlock, state S) Transformed {
	b.Self.VisitScope(scope, state)
	return Transformed{Kind: TransformKeep}
}

func (b *ReactiveTransformBase[S]) TransformPrunedScope(scope *PrunedReactiveScopeBlock, state S) Transformed {
	b.Self.VisitPrunedScope(scope, state)
	return Transformed{Kind: TransformKeep}
}

func (b *ReactiveTransformBase[S]) TransformValue(id InstructionId, value ReactiveValue, state S) TransformedValue {
	b.Self.VisitValue(id, value, state)
	return TransformedValue{}
}

func (b *ReactiveTransformBase[S]) TraverseValue(id InstructionId, value ReactiveValue, state S) {
	switch v := value.(type) {
	case *ReactiveOptionalCallValue:
		if next := b.TSelf.TransformValue(id, v.Value, state); next.Replace {
			v.Value = next.Value
		}
	case *ReactiveLogicalValue:
		if left := b.TSelf.TransformValue(id, v.Left, state); left.Replace {
			v.Left = left.Value
		}
		if right := b.TSelf.TransformValue(id, v.Right, state); right.Replace {
			v.Right = right.Value
		}
	case *ReactiveTernaryValue:
		if test := b.TSelf.TransformValue(id, v.Test, state); test.Replace {
			v.Test = test.Value
		}
		if consequent := b.TSelf.TransformValue(id, v.Consequent, state); consequent.Replace {
			v.Consequent = consequent.Value
		}
		if alternate := b.TSelf.TransformValue(id, v.Alternate, state); alternate.Replace {
			v.Alternate = alternate.Value
		}
	case *ReactiveSequenceValue:
		for _, instr := range v.Instructions {
			b.Self.VisitInstruction(instr, state)
		}
		if next := b.TSelf.TransformValue(v.Id, v.Value, state); next.Replace {
			v.Value = next.Value
		}
	default:
		for place := range EachInstructionValueOperand(value) {
			b.Self.VisitPlace(id, place, state)
		}
	}
}

func (b *ReactiveTransformBase[S]) TraverseInstruction(instruction *ReactiveInstruction, state S) {
	b.Self.VisitID(instruction.Id, state)
	for operand := range EachInstructionLValue(instruction) {
		b.Self.VisitLValue(instruction.Id, operand, state)
	}
	if next := b.TSelf.TransformValue(instruction.Id, instruction.Value, state); next.Replace {
		instruction.Value = next.Value
	}
}

func (b *ReactiveTransformBase[S]) TraverseTerminal(stmt *ReactiveTerminalStatement, state S) {
	terminal := stmt.Terminal
	b.Self.VisitID(terminal.GetId(), state)
	switch t := terminal.(type) {
	case *ReactiveBreakTerminal, *ReactiveContinueTerminal:
	case *ReactiveReturnTerminal:
		b.Self.VisitPlace(t.Id, t.Value, state)
	case *ReactiveThrowTerminal:
		b.Self.VisitPlace(t.Id, t.Value, state)
	case *ReactiveForTerminal:
		if init := b.TSelf.TransformValue(t.Id, t.Init, state); init.Replace {
			t.Init = init.Value
		}
		if test := b.TSelf.TransformValue(t.Id, t.Test, state); test.Replace {
			t.Test = test.Value
		}
		if t.Update != nil {
			if update := b.TSelf.TransformValue(t.Id, t.Update, state); update.Replace {
				t.Update = update.Value
			}
		}
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveForOfTerminal:
		if init := b.TSelf.TransformValue(t.Id, t.Init, state); init.Replace {
			t.Init = init.Value
		}
		if test := b.TSelf.TransformValue(t.Id, t.Test, state); test.Replace {
			t.Test = test.Value
		}
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveForInTerminal:
		if init := b.TSelf.TransformValue(t.Id, t.Init, state); init.Replace {
			t.Init = init.Value
		}
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveDoWhileTerminal:
		b.Self.VisitBlock(t.Loop, state)
		if test := b.TSelf.TransformValue(t.Id, t.Test, state); test.Replace {
			t.Test = test.Value
		}
	case *ReactiveWhileTerminal:
		if test := b.TSelf.TransformValue(t.Id, t.Test, state); test.Replace {
			t.Test = test.Value
		}
		b.Self.VisitBlock(t.Loop, state)
	case *ReactiveIfTerminal:
		b.Self.VisitPlace(t.Id, t.Test, state)
		b.Self.VisitBlock(t.Consequent, state)
		if t.Alternate != nil {
			b.Self.VisitBlock(t.Alternate, state)
		}
	case *ReactiveSwitchTerminal:
		b.Self.VisitPlace(t.Id, t.Test, state)
		for _, c := range t.Cases {
			if c.Test != nil {
				b.Self.VisitPlace(t.Id, c.Test, state)
			}
			if c.Block != nil {
				b.Self.VisitBlock(c.Block, state)
			}
		}
	case *ReactiveLabelTerminal:
		b.Self.VisitBlock(t.Block, state)
	case *ReactiveTryTerminal:
		b.Self.VisitBlock(t.Block, state)
		if t.HandlerBinding != nil {
			b.Self.VisitPlace(t.Id, t.HandlerBinding, state)
		}
		b.Self.VisitBlock(t.Handler, state)
	default:
		panic("Unexpected terminal kind `" + terminal.ReactiveTerminalKind() + "`")
	}
}

// EachReactiveValueOperand yields the places that a reactive value reads,
// including those of the instructions of its sequences.
func EachReactiveValueOperand(instrValue ReactiveValue) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		eachReactiveValueOperand(instrValue, yield)
	}
}

func eachReactiveValueOperand(instrValue ReactiveValue, yield func(*Place) bool) bool {
	switch v := instrValue.(type) {
	case *ReactiveOptionalCallValue:
		return eachReactiveValueOperand(v.Value, yield)
	case *ReactiveLogicalValue:
		return eachReactiveValueOperand(v.Left, yield) && eachReactiveValueOperand(v.Right, yield)
	case *ReactiveSequenceValue:
		for _, instr := range v.Instructions {
			if !eachReactiveValueOperand(instr.Value, yield) {
				return false
			}
		}
		return eachReactiveValueOperand(v.Value, yield)
	case *ReactiveTernaryValue:
		return eachReactiveValueOperand(v.Test, yield) && eachReactiveValueOperand(v.Consequent, yield) &&
			eachReactiveValueOperand(v.Alternate, yield)
	default:
		for place := range EachInstructionValueOperand(instrValue) {
			if !yield(place) {
				return false
			}
		}
		return true
	}
}

// MapTerminalBlocks replaces each block of the terminal with fn(block).
func MapTerminalBlocks(terminal ReactiveTerminal, fn func(*ReactiveBlock) *ReactiveBlock) {
	switch t := terminal.(type) {
	case *ReactiveBreakTerminal, *ReactiveContinueTerminal, *ReactiveReturnTerminal, *ReactiveThrowTerminal:
	case *ReactiveForTerminal:
		t.Loop = fn(t.Loop)
	case *ReactiveForOfTerminal:
		t.Loop = fn(t.Loop)
	case *ReactiveForInTerminal:
		t.Loop = fn(t.Loop)
	case *ReactiveDoWhileTerminal:
		t.Loop = fn(t.Loop)
	case *ReactiveWhileTerminal:
		t.Loop = fn(t.Loop)
	case *ReactiveIfTerminal:
		t.Consequent = fn(t.Consequent)
		if t.Alternate != nil {
			t.Alternate = fn(t.Alternate)
		}
	case *ReactiveSwitchTerminal:
		for _, c := range t.Cases {
			if c.Block != nil {
				c.Block = fn(c.Block)
			}
		}
	case *ReactiveLabelTerminal:
		t.Block = fn(t.Block)
	case *ReactiveTryTerminal:
		t.Block = fn(t.Block)
		t.Handler = fn(t.Handler)
	default:
		panic("Unexpected terminal kind `" + terminal.ReactiveTerminalKind() + "`")
	}
}
