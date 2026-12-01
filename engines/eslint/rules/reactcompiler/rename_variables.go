package reactcompiler

import "strconv"

// This file is ReactiveScopes/RenameVariables.ts.

// RenameVariables gives each named variable of the function a name that no
// other variable of the same block scope (the blocks of the reactive
// function, not those of the source) and no referenced global has: its
// original name, or the name followed by $0, $1 and so on. Promoted
// temporaries are named t0, t1, ... and those used as JSX tags T0, T1,
// .... It returns the names of the variables after renaming and of the
// referenced globals.
func RenameVariables(fn *ReactiveFunction) *JSSet[string] {
	globals := CollectReferencedGlobals(fn)
	scopes := newRenameVariablesScopes(globals, fn.Env.ProgramContext)
	v := &renameVariablesVisitor{}
	v.SetSelf(v)
	renameVariablesImpl(fn, v, scopes)
	result := NewJSSet[string]()
	for name := range scopes.names.All() {
		result.Add(name)
	}
	for name := range globals.All() {
		result.Add(name)
	}
	return result
}

func renameVariablesImpl(fn *ReactiveFunction, visitor *renameVariablesVisitor, scopes *renameVariablesScopes) {
	scopes.enter(func() {
		for _, param := range fn.Params {
			switch p := param.(type) {
			case *Place:
				scopes.visit(p.Identifier)
			case *SpreadPattern:
				scopes.visit(p.Place.Identifier)
			}
		}
		VisitReactiveFunction[*renameVariablesScopes](fn, visitor, scopes)
	})
}

type renameVariablesVisitor struct {
	ReactiveVisitorBase[*renameVariablesScopes]
}

func (v *renameVariablesVisitor) VisitParam(place *Place, state *renameVariablesScopes) {
	state.visit(place.Identifier)
}

func (v *renameVariablesVisitor) VisitLValue(_ InstructionId, lvalue *Place, state *renameVariablesScopes) {
	state.visit(lvalue.Identifier)
}

func (v *renameVariablesVisitor) VisitPlace(_ InstructionId, place *Place, state *renameVariablesScopes) {
	state.visit(place.Identifier)
}

func (v *renameVariablesVisitor) VisitBlock(block *ReactiveBlock, state *renameVariablesScopes) {
	state.enter(func() {
		v.TraverseBlock(block, state)
	})
}

func (v *renameVariablesVisitor) VisitPrunedScope(scopeBlock *PrunedReactiveScopeBlock, state *renameVariablesScopes) {
	v.TraverseBlock(scopeBlock.Instructions, state)
}

func (v *renameVariablesVisitor) VisitScope(scope *ReactiveScopeBlock, state *renameVariablesScopes) {
	for _, declaration := range scope.Scope.Declarations.All() {
		state.visit(declaration.Identifier)
	}
	v.TraverseScope(scope, state)
}

func (v *renameVariablesVisitor) VisitValue(id InstructionId, value ReactiveValue, state *renameVariablesScopes) {
	v.TraverseValue(id, value, state)
	switch val := value.(type) {
	case *FunctionExpression:
		v.VisitHirFunction(val.LoweredFunc.Func, state)
	case *ObjectMethod:
		v.VisitHirFunction(val.LoweredFunc.Func, state)
	}
}

// renameVariablesScopes is the Scopes class: the name given to each
// declaration, and a stack of the names declared in each block scope.
type renameVariablesScopes struct {
	seen           map[DeclarationId]*IdentifierName
	stack          []*renameVariablesBlockScope
	globals        *JSSet[string]
	programContext *ProgramContext
	names          *JSSet[string]
}

func newRenameVariablesScopes(globals *JSSet[string], programContext *ProgramContext) *renameVariablesScopes {
	return &renameVariablesScopes{
		seen:           map[DeclarationId]*IdentifierName{},
		stack:          []*renameVariablesBlockScope{{names: map[string]DeclarationId{}}},
		globals:        globals,
		programContext: programContext,
		names:          NewJSSet[string](),
	}
}

// renameVariablesBlockScope holds the names declared in a block scope.
type renameVariablesBlockScope struct {
	names map[string]DeclarationId
}

func (s *renameVariablesScopes) visit(identifier *Identifier) {
	originalName := identifier.Name
	if originalName == nil {
		return
	}
	if mappedName, ok := s.seen[identifier.DeclarationId]; ok {
		identifier.Name = mappedName
		return
	}
	name := originalName.Value
	id := 0
	next := func(prefix string) string {
		n := prefix + strconv.Itoa(id)
		id++
		return n
	}
	if IsPromotedTemporary(originalName.Value) {
		name = next("t")
	} else if IsPromotedJsxTemporary(originalName.Value) {
		name = next("T")
	}
	for {
		if _, found := s.lookup(name); !found && !s.globals.Has(name) {
			break
		}
		if IsPromotedTemporary(originalName.Value) {
			name = next("t")
		} else if IsPromotedJsxTemporary(originalName.Value) {
			name = next("T")
		} else {
			name = next(originalName.Value + "$")
		}
	}
	s.programContext.AddNewReference(name)
	identifierName := MakeIdentifierName(name)
	identifier.Name = identifierName
	s.seen[identifier.DeclarationId] = identifierName
	s.stack[len(s.stack)-1].names[identifierName.Value] = identifier.DeclarationId
	s.names.Add(identifierName.Value)
}

func (s *renameVariablesScopes) lookup(name string) (DeclarationId, bool) {
	for i := len(s.stack) - 1; i >= 0; i-- {
		if entry, ok := s.stack[i].names[name]; ok {
			return entry, true
		}
	}
	return 0, false
}

func (s *renameVariablesScopes) enter(fn func()) {
	next := &renameVariablesBlockScope{names: map[string]DeclarationId{}}
	s.stack = append(s.stack, next)
	fn()
	last := s.stack[len(s.stack)-1]
	s.stack = s.stack[:len(s.stack)-1]
	Invariant(last == next, InvariantOptions{
		Reason: "Mismatch push/pop calls",
		Loc:    GeneratedSource,
	})
}
