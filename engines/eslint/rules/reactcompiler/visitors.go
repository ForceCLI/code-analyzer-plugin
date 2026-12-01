package reactcompiler

import "iter"

// This file is HIR/visitors.ts.

// MapTerminalSuccessors returns a copy of the terminal (with id 0) whose
// successors and ft are replaced by fn's results, calling fn in
// upstream's order. Throw, unreachable and unsupported terminals are
// returned as they are.
func MapTerminalSuccessors(terminal Terminal, fn func(BlockId) BlockId) Terminal {
	id := MakeInstructionId(0)
	switch t := terminal.(type) {
	case *GotoTerminal:
		target := fn(t.Block)
		return &GotoTerminal{Block: target, Variant: t.Variant, Id: id, Loc: t.Loc}
	case *IfTerminal:
		consequent := fn(t.Consequent)
		alternate := fn(t.Alternate)
		ft := fn(t.Fallthrough)
		return &IfTerminal{Test: t.Test, Consequent: consequent, Alternate: alternate, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *BranchTerminal:
		consequent := fn(t.Consequent)
		alternate := fn(t.Alternate)
		ft := fn(t.Fallthrough)
		return &BranchTerminal{Test: t.Test, Consequent: consequent, Alternate: alternate, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *SwitchTerminal:
		cases := make([]*Case, len(t.Cases))
		for i, c := range t.Cases {
			cases[i] = &Case{Test: c.Test, Block: fn(c.Block)}
		}
		ft := fn(t.Fallthrough)
		return &SwitchTerminal{Test: t.Test, Cases: cases, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *LogicalTerminal:
		test := fn(t.Test)
		ft := fn(t.Fallthrough)
		return &LogicalTerminal{Test: test, Fallthrough: ft, Operator: t.Operator, Id: id, Loc: t.Loc}
	case *TernaryTerminal:
		test := fn(t.Test)
		ft := fn(t.Fallthrough)
		return &TernaryTerminal{Test: test, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *OptionalTerminal:
		test := fn(t.Test)
		ft := fn(t.Fallthrough)
		return &OptionalTerminal{Optional: t.Optional, Test: test, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *ReturnTerminal:
		return &ReturnTerminal{ReturnVariant: t.ReturnVariant, Loc: t.Loc, Value: t.Value, Id: id, Effects: t.Effects}
	case *ThrowTerminal:
		return t
	case *DoWhileTerminal:
		loop := fn(t.Loop)
		test := fn(t.Test)
		ft := fn(t.Fallthrough)
		return &DoWhileTerminal{Loc: t.Loc, Test: test, Loop: loop, Fallthrough: ft, Id: id}
	case *WhileTerminal:
		test := fn(t.Test)
		loop := fn(t.Loop)
		ft := fn(t.Fallthrough)
		return &WhileTerminal{Loc: t.Loc, Test: test, Loop: loop, Fallthrough: ft, Id: id}
	case *ForTerminal:
		init := fn(t.Init)
		test := fn(t.Test)
		var update *BlockId
		if t.Update != nil {
			u := fn(*t.Update)
			update = &u
		}
		loop := fn(t.Loop)
		ft := fn(t.Fallthrough)
		return &ForTerminal{Loc: t.Loc, Init: init, Test: test, Update: update, Loop: loop, Fallthrough: ft, Id: id}
	case *ForOfTerminal:
		init := fn(t.Init)
		loop := fn(t.Loop)
		test := fn(t.Test)
		ft := fn(t.Fallthrough)
		return &ForOfTerminal{Loc: t.Loc, Init: init, Test: test, Loop: loop, Fallthrough: ft, Id: id}
	case *ForInTerminal:
		init := fn(t.Init)
		loop := fn(t.Loop)
		ft := fn(t.Fallthrough)
		return &ForInTerminal{Loc: t.Loc, Init: init, Loop: loop, Fallthrough: ft, Id: id}
	case *LabelTerminal:
		block := fn(t.Block)
		ft := fn(t.Fallthrough)
		return &LabelTerminal{Block: block, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *SequenceTerminal:
		block := fn(t.Block)
		ft := fn(t.Fallthrough)
		return &SequenceTerminal{Block: block, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *MaybeThrowTerminal:
		continuation := fn(t.Continuation)
		var handler *BlockId
		if t.Handler != nil {
			h := fn(*t.Handler)
			handler = &h
		}
		return &MaybeThrowTerminal{Continuation: continuation, Handler: handler, Id: id, Loc: t.Loc, Effects: t.Effects}
	case *TryTerminal:
		block := fn(t.Block)
		handler := fn(t.Handler)
		ft := fn(t.Fallthrough)
		return &TryTerminal{Block: block, HandlerBinding: t.HandlerBinding, Handler: handler, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *ReactiveScopeTerminal:
		block := fn(t.Block)
		ft := fn(t.Fallthrough)
		return &ReactiveScopeTerminal{Scope: t.Scope, Block: block, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *PrunedScopeTerminal:
		block := fn(t.Block)
		ft := fn(t.Fallthrough)
		return &PrunedScopeTerminal{Scope: t.Scope, Block: block, Fallthrough: ft, Id: id, Loc: t.Loc}
	case *UnreachableTerminal, *UnsupportedTerminal:
		return t
	}
	panic("Unexpected terminal kind `" + terminal.TerminalKind() + "`")
}

// TerminalFallthrough is the terminal's ft block; ok is false for
// the terminals without one (null upstream).
func TerminalFallthrough(terminal Terminal) (BlockId, bool) {
	switch t := terminal.(type) {
	case *BranchTerminal:
		return t.Fallthrough, true
	case *TryTerminal:
		return t.Fallthrough, true
	case *DoWhileTerminal:
		return t.Fallthrough, true
	case *ForOfTerminal:
		return t.Fallthrough, true
	case *ForInTerminal:
		return t.Fallthrough, true
	case *ForTerminal:
		return t.Fallthrough, true
	case *IfTerminal:
		return t.Fallthrough, true
	case *LabelTerminal:
		return t.Fallthrough, true
	case *LogicalTerminal:
		return t.Fallthrough, true
	case *OptionalTerminal:
		return t.Fallthrough, true
	case *SequenceTerminal:
		return t.Fallthrough, true
	case *SwitchTerminal:
		return t.Fallthrough, true
	case *TernaryTerminal:
		return t.Fallthrough, true
	case *WhileTerminal:
		return t.Fallthrough, true
	case *ReactiveScopeTerminal:
		return t.Fallthrough, true
	case *PrunedScopeTerminal:
		return t.Fallthrough, true
	}
	return 0, false
}

// TerminalHasFallthrough reports whether the terminal has a ft
// block.
func TerminalHasFallthrough(terminal Terminal) bool {
	_, ok := TerminalFallthrough(terminal)
	return ok
}

// SetTerminalFallthrough sets the ft of a terminal that has one
// (terminal.ft = block upstream).
func SetTerminalFallthrough(terminal Terminal, block BlockId) {
	switch t := terminal.(type) {
	case *BranchTerminal:
		t.Fallthrough = block
	case *TryTerminal:
		t.Fallthrough = block
	case *DoWhileTerminal:
		t.Fallthrough = block
	case *ForOfTerminal:
		t.Fallthrough = block
	case *ForInTerminal:
		t.Fallthrough = block
	case *ForTerminal:
		t.Fallthrough = block
	case *IfTerminal:
		t.Fallthrough = block
	case *LabelTerminal:
		t.Fallthrough = block
	case *LogicalTerminal:
		t.Fallthrough = block
	case *OptionalTerminal:
		t.Fallthrough = block
	case *SequenceTerminal:
		t.Fallthrough = block
	case *SwitchTerminal:
		t.Fallthrough = block
	case *TernaryTerminal:
		t.Fallthrough = block
	case *WhileTerminal:
		t.Fallthrough = block
	case *ReactiveScopeTerminal:
		t.Fallthrough = block
	case *PrunedScopeTerminal:
		t.Fallthrough = block
	default:
		panic("terminal `" + terminal.TerminalKind() + "` has no ft")
	}
}

// EachTerminalSuccessor returns the successors of the terminal that define
// the control flow (not fallthroughs), in order.
func EachTerminalSuccessor(terminal Terminal) []BlockId {
	switch t := terminal.(type) {
	case *GotoTerminal:
		return []BlockId{t.Block}
	case *IfTerminal:
		return []BlockId{t.Consequent, t.Alternate}
	case *BranchTerminal:
		return []BlockId{t.Consequent, t.Alternate}
	case *SwitchTerminal:
		out := make([]BlockId, len(t.Cases))
		for i, c := range t.Cases {
			out[i] = c.Block
		}
		return out
	case *OptionalTerminal:
		return []BlockId{t.Test}
	case *TernaryTerminal:
		return []BlockId{t.Test}
	case *LogicalTerminal:
		return []BlockId{t.Test}
	case *ReturnTerminal, *ThrowTerminal:
		return nil
	case *DoWhileTerminal:
		return []BlockId{t.Loop}
	case *WhileTerminal:
		return []BlockId{t.Test}
	case *ForTerminal:
		return []BlockId{t.Init}
	case *ForOfTerminal:
		return []BlockId{t.Init}
	case *ForInTerminal:
		return []BlockId{t.Init}
	case *LabelTerminal:
		return []BlockId{t.Block}
	case *SequenceTerminal:
		return []BlockId{t.Block}
	case *MaybeThrowTerminal:
		if t.Handler != nil {
			return []BlockId{t.Continuation, *t.Handler}
		}
		return []BlockId{t.Continuation}
	case *TryTerminal:
		return []BlockId{t.Block}
	case *ReactiveScopeTerminal:
		return []BlockId{t.Block}
	case *PrunedScopeTerminal:
		return []BlockId{t.Block}
	case *UnreachableTerminal, *UnsupportedTerminal:
		return nil
	}
	panic("Unexpected terminal kind `" + terminal.TerminalKind() + "`")
}

// EachInstructionLValue yields the instruction's lvalue and the places that
// its value writes.
func EachInstructionLValue(instr *Instruction) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		if instr.Lvalue != nil {
			if !yield(instr.Lvalue) {
				return
			}
		}
		for p := range EachInstructionValueLValue(instr.Value) {
			if !yield(p) {
				return
			}
		}
	}
}

// EachInstructionLValueWithKind yields the places that the instruction's
// value declares or assigns, with the kind of declaration.
func EachInstructionLValueWithKind(instr *Instruction) iter.Seq2[*Place, InstructionKind] {
	return func(yield func(*Place, InstructionKind) bool) {
		switch v := instr.Value.(type) {
		case *DeclareContext:
			yield(v.Lvalue.Place, v.Lvalue.Kind)
		case *StoreContext:
			yield(v.Lvalue.Place, v.Lvalue.Kind)
		case *DeclareLocal:
			yield(v.Lvalue.Place, v.Lvalue.Kind)
		case *StoreLocal:
			yield(v.Lvalue.Place, v.Lvalue.Kind)
		case *Destructure:
			kind := v.Lvalue.Kind
			for place := range EachPatternOperand(v.Lvalue.Pattern) {
				if !yield(place, kind) {
					return
				}
			}
		case *PostfixUpdate:
			yield(v.Lvalue, InstructionKindReassign)
		case *PrefixUpdate:
			yield(v.Lvalue, InstructionKindReassign)
		}
	}
}

// EachInstructionValueLValue yields the places that a value writes.
func EachInstructionValueLValue(value InstructionValue) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		switch v := value.(type) {
		case *DeclareContext:
			yield(v.Lvalue.Place)
		case *StoreContext:
			yield(v.Lvalue.Place)
		case *DeclareLocal:
			yield(v.Lvalue.Place)
		case *StoreLocal:
			yield(v.Lvalue.Place)
		case *Destructure:
			for p := range EachPatternOperand(v.Lvalue.Pattern) {
				if !yield(p) {
					return
				}
			}
		case *PostfixUpdate:
			yield(v.Lvalue)
		case *PrefixUpdate:
			yield(v.Lvalue)
		}
	}
}

// EachInstructionOperand yields the places that the instruction reads.
func EachInstructionOperand(instr *Instruction) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		for p := range EachInstructionValueOperand(instr.Value) {
			if !yield(p) {
				return
			}
		}
	}
}

// EachInstructionValueOperand yields the places that a value reads, in
// upstream's order. Each field is read when the iteration reaches it.
func EachInstructionValueOperand(instrValue InstructionValue) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		all := func(places []*Place) bool {
			for _, p := range places {
				if !yield(p) {
					return false
				}
			}
			return true
		}
		args := func(a []Argument) bool {
			for p := range EachCallArgument(a) {
				if !yield(p) {
					return false
				}
			}
			return true
		}
		switch v := instrValue.(type) {
		case *NewExpression:
			_ = yield(v.Callee) && args(v.Args)
		case *CallExpression:
			_ = yield(v.Callee) && args(v.Args)
		case *BinaryExpression:
			_ = yield(v.Left) && yield(v.Right)
		case *MethodCall:
			_ = yield(v.Receiver) && yield(v.Property) && args(v.Args)
		case *DeclareContext, *DeclareLocal:
		case *LoadLocal:
			yield(v.Place)
		case *LoadContext:
			yield(v.Place)
		case *StoreLocal:
			yield(v.Value)
		case *StoreContext:
			_ = yield(v.Lvalue.Place) && yield(v.Value)
		case *StoreGlobal:
			yield(v.Value)
		case *Destructure:
			yield(v.Value)
		case *PropertyLoad:
			yield(v.Object)
		case *PropertyDelete:
			yield(v.Object)
		case *PropertyStore:
			_ = yield(v.Object) && yield(v.Value)
		case *ComputedLoad:
			_ = yield(v.Object) && yield(v.Property)
		case *ComputedDelete:
			_ = yield(v.Object) && yield(v.Property)
		case *ComputedStore:
			_ = yield(v.Object) && yield(v.Property) && yield(v.Value)
		case *UnaryExpression:
			yield(v.Value)
		case *JsxExpression:
			if tag, ok := v.Tag.(*Place); ok {
				if !yield(tag) {
					return
				}
			}
			for i := 0; i < len(v.Props); i++ {
				attribute := v.Props[i]
				switch attribute.Kind {
				case "JsxAttribute":
					if !yield(attribute.Place) {
						return
					}
				case "JsxSpreadAttribute":
					if !yield(attribute.Argument) {
						return
					}
				default:
					panic("Unexpected attribute kind `" + attribute.Kind + "`")
				}
			}
			if v.Children != nil {
				all(v.Children)
			}
		case *JsxFragment:
			all(v.Children)
		case *ObjectExpression:
			for i := 0; i < len(v.Properties); i++ {
				switch property := v.Properties[i].(type) {
				case *ObjectProperty:
					if property.Key.Kind == "computed" {
						if !yield(property.Key.Computed) {
							return
						}
					}
					if !yield(property.Place) {
						return
					}
				case *SpreadPattern:
					if !yield(property.Place) {
						return
					}
				}
			}
		case *ArrayExpression:
			for i := 0; i < len(v.Elements); i++ {
				switch element := v.Elements[i].(type) {
				case *Place:
					if !yield(element) {
						return
					}
				case *SpreadPattern:
					if !yield(element.Place) {
						return
					}
				}
			}
		case *ObjectMethod:
			all(v.LoweredFunc.Func.Context)
		case *FunctionExpression:
			all(v.LoweredFunc.Func.Context)
		case *TaggedTemplateExpression:
			yield(v.Tag)
		case *TypeCastExpression:
			yield(v.Value)
		case *TemplateLiteral:
			all(v.Subexprs)
		case *Await:
			yield(v.Value)
		case *GetIterator:
			yield(v.Collection)
		case *IteratorNext:
			_ = yield(v.Iterator) && yield(v.Collection)
		case *NextPropertyOf:
			yield(v.Value)
		case *PostfixUpdate:
			yield(v.Value)
		case *PrefixUpdate:
			yield(v.Value)
		case *StartMemoize:
			if v.Deps != nil {
				for i := 0; i < len(v.Deps); i++ {
					dep := v.Deps[i]
					if dep.Root.Kind == "NamedLocal" {
						if !yield(dep.Root.Value) {
							return
						}
					}
				}
			}
		case *FinishMemoize:
			yield(v.Decl)
		case *Debugger, *RegExpLiteral, *MetaProperty, *LoadGlobal, *UnsupportedNode, *Primitive, *JSXText:
		default:
			// The values of the reactive function (phase 9) are added here.
			panic("Unexpected instruction kind `" + instrValue.ValueKind() + "`")
		}
	}
}

// EachCallArgument yields the place of each argument (the spread's place
// for a spread).
func EachCallArgument(args []Argument) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		for _, arg := range args {
			var p *Place
			switch a := arg.(type) {
			case *Place:
				p = a
			case *SpreadPattern:
				p = a.Place
			default:
				continue
			}
			if !yield(p) {
				return
			}
		}
	}
}

// DoesPatternContainSpreadElement reports whether a pattern has a rest
// element.
func DoesPatternContainSpreadElement(pattern Pattern) bool {
	switch p := pattern.(type) {
	case *ArrayPattern:
		for _, item := range p.Items {
			if _, ok := item.(*SpreadPattern); ok {
				return true
			}
		}
	case *ObjectPattern:
		for _, property := range p.Properties {
			if _, ok := property.(*SpreadPattern); ok {
				return true
			}
		}
	default:
		panic("Unexpected pattern kind `" + pattern.PatternKind() + "`")
	}
	return false
}

// EachPatternOperand yields the places that a pattern writes.
func EachPatternOperand(pattern Pattern) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		switch p := pattern.(type) {
		case *ArrayPattern:
			for i := 0; i < len(p.Items); i++ {
				switch item := p.Items[i].(type) {
				case *Place:
					if !yield(item) {
						return
					}
				case *SpreadPattern:
					if !yield(item.Place) {
						return
					}
				case *Hole:
				default:
					panic("Unexpected item kind `" + item.ArgumentKind() + "`")
				}
			}
		case *ObjectPattern:
			for i := 0; i < len(p.Properties); i++ {
				switch property := p.Properties[i].(type) {
				case *ObjectProperty:
					if !yield(property.Place) {
						return
					}
				case *SpreadPattern:
					if !yield(property.Place) {
						return
					}
				}
			}
		default:
			panic("Unexpected pattern kind `" + pattern.PatternKind() + "`")
		}
	}
}

// EachPatternItem yields the items of a pattern: a *Place for an element
// or property, a *SpreadPattern for a rest element.
func EachPatternItem(pattern Pattern) iter.Seq[Argument] {
	return func(yield func(Argument) bool) {
		switch p := pattern.(type) {
		case *ArrayPattern:
			for i := 0; i < len(p.Items); i++ {
				switch item := p.Items[i].(type) {
				case *Place, *SpreadPattern:
					if !yield(item) {
						return
					}
				case *Hole:
				default:
					panic("Unexpected item kind `" + item.ArgumentKind() + "`")
				}
			}
		case *ObjectPattern:
			for i := 0; i < len(p.Properties); i++ {
				switch property := p.Properties[i].(type) {
				case *ObjectProperty:
					if !yield(property.Place) {
						return
					}
				case *SpreadPattern:
					if !yield(property) {
						return
					}
				}
			}
		default:
			panic("Unexpected pattern kind `" + pattern.PatternKind() + "`")
		}
	}
}

// MapInstructionLValues replaces the places that the instruction writes by
// fn's results (DeclareContext and StoreContext are left alone, as
// upstream does).
func MapInstructionLValues(instr *Instruction, fn func(*Place) *Place) {
	switch v := instr.Value.(type) {
	case *DeclareLocal:
		v.Lvalue.Place = fn(v.Lvalue.Place)
	case *StoreLocal:
		v.Lvalue.Place = fn(v.Lvalue.Place)
	case *Destructure:
		MapPatternOperands(v.Lvalue.Pattern, fn)
	case *PostfixUpdate:
		v.Lvalue = fn(v.Lvalue)
	case *PrefixUpdate:
		v.Lvalue = fn(v.Lvalue)
	}
	if instr.Lvalue != nil {
		instr.Lvalue = fn(instr.Lvalue)
	}
}

// MapInstructionOperands replaces the places that the instruction reads by
// fn's results.
func MapInstructionOperands(instr *Instruction, fn func(*Place) *Place) {
	MapInstructionValueOperands(instr.Value, fn)
}

// MapInstructionValueOperands replaces the places that a value reads by
// fn's results, in upstream's order.
func MapInstructionValueOperands(instrValue InstructionValue, fn func(*Place) *Place) {
	mapPlaces := func(places []*Place) []*Place {
		out := make([]*Place, len(places))
		for i, p := range places {
			out[i] = fn(p)
		}
		return out
	}
	switch v := instrValue.(type) {
	case *BinaryExpression:
		v.Left = fn(v.Left)
		v.Right = fn(v.Right)
	case *PropertyLoad:
		v.Object = fn(v.Object)
	case *PropertyDelete:
		v.Object = fn(v.Object)
	case *PropertyStore:
		v.Object = fn(v.Object)
		v.Value = fn(v.Value)
	case *ComputedLoad:
		v.Object = fn(v.Object)
		v.Property = fn(v.Property)
	case *ComputedDelete:
		v.Object = fn(v.Object)
		v.Property = fn(v.Property)
	case *ComputedStore:
		v.Object = fn(v.Object)
		v.Property = fn(v.Property)
		v.Value = fn(v.Value)
	case *DeclareContext, *DeclareLocal:
	case *LoadLocal:
		v.Place = fn(v.Place)
	case *LoadContext:
		v.Place = fn(v.Place)
	case *StoreLocal:
		v.Value = fn(v.Value)
	case *StoreContext:
		v.Lvalue.Place = fn(v.Lvalue.Place)
		v.Value = fn(v.Value)
	case *StoreGlobal:
		v.Value = fn(v.Value)
	case *Destructure:
		v.Value = fn(v.Value)
	case *NewExpression:
		v.Callee = fn(v.Callee)
		v.Args = MapCallArguments(v.Args, fn)
	case *CallExpression:
		v.Callee = fn(v.Callee)
		v.Args = MapCallArguments(v.Args, fn)
	case *MethodCall:
		v.Receiver = fn(v.Receiver)
		v.Property = fn(v.Property)
		v.Args = MapCallArguments(v.Args, fn)
	case *UnaryExpression:
		v.Value = fn(v.Value)
	case *JsxExpression:
		if tag, ok := v.Tag.(*Place); ok {
			v.Tag = fn(tag)
		}
		for _, attribute := range v.Props {
			switch attribute.Kind {
			case "JsxAttribute":
				attribute.Place = fn(attribute.Place)
			case "JsxSpreadAttribute":
				attribute.Argument = fn(attribute.Argument)
			default:
				panic("Unexpected attribute kind `" + attribute.Kind + "`")
			}
		}
		if v.Children != nil {
			v.Children = mapPlaces(v.Children)
		}
	case *ObjectExpression:
		for _, property := range v.Properties {
			switch p := property.(type) {
			case *ObjectProperty:
				if p.Key.Kind == "computed" {
					p.Key.Computed = fn(p.Key.Computed)
				}
				p.Place = fn(p.Place)
			case *SpreadPattern:
				p.Place = fn(p.Place)
			}
		}
	case *ArrayExpression:
		elements := make([]Argument, len(v.Elements))
		for i, element := range v.Elements {
			switch e := element.(type) {
			case *Place:
				elements[i] = fn(e)
			case *SpreadPattern:
				e.Place = fn(e.Place)
				elements[i] = e
			default:
				elements[i] = e
			}
		}
		v.Elements = elements
	case *JsxFragment:
		v.Children = mapPlaces(v.Children)
	case *ObjectMethod:
		v.LoweredFunc.Func.Context = mapPlaces(v.LoweredFunc.Func.Context)
	case *FunctionExpression:
		v.LoweredFunc.Func.Context = mapPlaces(v.LoweredFunc.Func.Context)
	case *TaggedTemplateExpression:
		v.Tag = fn(v.Tag)
	case *TypeCastExpression:
		v.Value = fn(v.Value)
	case *TemplateLiteral:
		v.Subexprs = mapPlaces(v.Subexprs)
	case *Await:
		v.Value = fn(v.Value)
	case *GetIterator:
		v.Collection = fn(v.Collection)
	case *IteratorNext:
		v.Iterator = fn(v.Iterator)
		v.Collection = fn(v.Collection)
	case *NextPropertyOf:
		v.Value = fn(v.Value)
	case *PostfixUpdate:
		v.Value = fn(v.Value)
	case *PrefixUpdate:
		v.Value = fn(v.Value)
	case *StartMemoize:
		if v.Deps != nil {
			for _, dep := range v.Deps {
				if dep.Root.Kind == "NamedLocal" {
					dep.Root.Value = fn(dep.Root.Value)
				}
			}
		}
	case *FinishMemoize:
		v.Decl = fn(v.Decl)
	case *Debugger, *RegExpLiteral, *MetaProperty, *LoadGlobal, *UnsupportedNode, *Primitive, *JSXText:
	default:
		panic("Unexpected instruction kind")
	}
}

// MapCallArguments returns the arguments with each place replaced by fn's
// result; a spread keeps its object with its place replaced.
func MapCallArguments(args []Argument, fn func(*Place) *Place) []Argument {
	out := make([]Argument, len(args))
	for i, arg := range args {
		switch a := arg.(type) {
		case *Place:
			out[i] = fn(a)
		case *SpreadPattern:
			a.Place = fn(a.Place)
			out[i] = a
		default:
			out[i] = arg
		}
	}
	return out
}

// MapPatternOperands replaces the places that a pattern writes by fn's
// results.
func MapPatternOperands(pattern Pattern, fn func(*Place) *Place) {
	switch p := pattern.(type) {
	case *ArrayPattern:
		items := make([]Argument, len(p.Items))
		for i, item := range p.Items {
			switch it := item.(type) {
			case *Place:
				items[i] = fn(it)
			case *SpreadPattern:
				it.Place = fn(it.Place)
				items[i] = it
			default:
				items[i] = it
			}
		}
		p.Items = items
	case *ObjectPattern:
		for _, property := range p.Properties {
			switch pr := property.(type) {
			case *ObjectProperty:
				pr.Place = fn(pr.Place)
			case *SpreadPattern:
				pr.Place = fn(pr.Place)
			}
		}
	default:
		panic("Unexpected pattern kind `" + pattern.PatternKind() + "`")
	}
}

// MapTerminalOperands replaces the places that a terminal reads by fn's
// results.
func MapTerminalOperands(terminal Terminal, fn func(*Place) *Place) {
	switch t := terminal.(type) {
	case *IfTerminal:
		t.Test = fn(t.Test)
	case *BranchTerminal:
		t.Test = fn(t.Test)
	case *SwitchTerminal:
		t.Test = fn(t.Test)
		for _, c := range t.Cases {
			if c.Test == nil {
				continue
			}
			c.Test = fn(c.Test)
		}
	case *ReturnTerminal:
		t.Value = fn(t.Value)
	case *ThrowTerminal:
		t.Value = fn(t.Value)
	case *TryTerminal:
		if t.HandlerBinding != nil {
			t.HandlerBinding = fn(t.HandlerBinding)
		}
	case *MaybeThrowTerminal, *SequenceTerminal, *LabelTerminal, *OptionalTerminal, *TernaryTerminal,
		*LogicalTerminal, *DoWhileTerminal, *WhileTerminal, *ForTerminal, *ForOfTerminal, *ForInTerminal,
		*GotoTerminal, *UnreachableTerminal, *UnsupportedTerminal, *ReactiveScopeTerminal, *PrunedScopeTerminal:
	default:
		panic("Unexpected terminal kind `" + terminal.TerminalKind() + "`")
	}
}

// EachTerminalOperand yields the places that a terminal reads.
func EachTerminalOperand(terminal Terminal) iter.Seq[*Place] {
	return func(yield func(*Place) bool) {
		switch t := terminal.(type) {
		case *IfTerminal:
			yield(t.Test)
		case *BranchTerminal:
			yield(t.Test)
		case *SwitchTerminal:
			if !yield(t.Test) {
				return
			}
			for i := 0; i < len(t.Cases); i++ {
				if t.Cases[i].Test == nil {
					continue
				}
				if !yield(t.Cases[i].Test) {
					return
				}
			}
		case *ReturnTerminal:
			yield(t.Value)
		case *ThrowTerminal:
			yield(t.Value)
		case *TryTerminal:
			if t.HandlerBinding != nil {
				yield(t.HandlerBinding)
			}
		case *MaybeThrowTerminal, *SequenceTerminal, *LabelTerminal, *OptionalTerminal, *TernaryTerminal,
			*LogicalTerminal, *DoWhileTerminal, *WhileTerminal, *ForTerminal, *ForOfTerminal, *ForInTerminal,
			*GotoTerminal, *UnreachableTerminal, *UnsupportedTerminal, *ReactiveScopeTerminal, *PrunedScopeTerminal:
		default:
			panic("Unexpected terminal kind `" + terminal.TerminalKind() + "`")
		}
	}
}

// ScopeBlockInfo is an entry of ScopeBlockTraversal.BlockInfos: Kind
// "begin" (with Fallthrough) for the first block of a scope, "end" for its
// fallthrough.
type ScopeBlockInfo struct {
	Kind        string
	Scope       *ReactiveScope
	Pruned      bool
	Fallthrough BlockId
}

// ScopeBlockTraversal tracks the reactive scopes that are active while the
// blocks of a function are visited in order.
type ScopeBlockTraversal struct {
	activeScopes []ScopeId
	BlockInfos   *JSMap[BlockId, *ScopeBlockInfo]
}

// NewScopeBlockTraversal returns a traversal with no active scope.
func NewScopeBlockTraversal() *ScopeBlockTraversal {
	return &ScopeBlockTraversal{BlockInfos: NewJSMap[BlockId, *ScopeBlockInfo]()}
}

// RecordScopes updates the active scopes for a block being visited and
// records the begin and end blocks of the scope it starts.
func (s *ScopeBlockTraversal) RecordScopes(block *BasicBlock) {
	blockInfo, _ := s.BlockInfos.Get(block.Id)
	if blockInfo != nil && blockInfo.Kind == "begin" {
		s.activeScopes = append(s.activeScopes, blockInfo.Scope.Id)
	} else if blockInfo != nil && blockInfo.Kind == "end" {
		loc := block.Terminal.GetLoc()
		if len(block.Instructions) > 0 && block.Instructions[0].Loc != nil {
			loc = block.Instructions[0].Loc
		}
		n := len(s.activeScopes)
		Invariant(n > 0 && blockInfo.Scope.Id == s.activeScopes[n-1], InvariantOptions{
			Reason: "Expected traversed block fallthrough to match top-most active scope",
			Loc:    loc,
		})
		s.activeScopes = s.activeScopes[:n-1]
	}
	var scope *ReactiveScope
	var blockId, fallthroughId BlockId
	pruned := false
	switch t := block.Terminal.(type) {
	case *ReactiveScopeTerminal:
		scope, blockId, fallthroughId = t.Scope, t.Block, t.Fallthrough
	case *PrunedScopeTerminal:
		scope, blockId, fallthroughId, pruned = t.Scope, t.Block, t.Fallthrough, true
	default:
		return
	}
	Invariant(!s.BlockInfos.Has(blockId) && !s.BlockInfos.Has(fallthroughId), InvariantOptions{
		Reason: "Expected unique scope blocks and fallthroughs",
		Loc:    block.Terminal.GetLoc(),
	})
	s.BlockInfos.Set(blockId, &ScopeBlockInfo{Kind: "begin", Scope: scope, Pruned: pruned, Fallthrough: fallthroughId})
	s.BlockInfos.Set(fallthroughId, &ScopeBlockInfo{Kind: "end", Scope: scope, Pruned: pruned})
}

// IsScopeActive reports whether the scope's first block but not its
// fallthrough has been recorded.
func (s *ScopeBlockTraversal) IsScopeActive(scopeId ScopeId) bool {
	for _, id := range s.activeScopes {
		if id == scopeId {
			return true
		}
	}
	return false
}

// CurrentScope is the innermost active scope; ok is false when none is
// (null).
func (s *ScopeBlockTraversal) CurrentScope() (ScopeId, bool) {
	if n := len(s.activeScopes); n > 0 {
		return s.activeScopes[n-1], true
	}
	return 0, false
}
