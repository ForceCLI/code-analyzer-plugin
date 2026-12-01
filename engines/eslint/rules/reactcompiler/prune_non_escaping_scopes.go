package reactcompiler

import (
	"slices"
	"strconv"
)

// This file is ReactiveScopes/PruneNonEscapingScopes.ts.

// PruneNonEscapingScopes removes the reactive scopes whose outputs do not
// escape: neither returned, nor passed to a hook, nor reachable from such
// a value through the values that flow into it. It builds a graph of
// which declarations flow into which, walks it from the escaping values,
// and keeps the scopes that declare or reassign a value reached.
func PruneNonEscapingScopes(fn *ReactiveFunction) {
	state := newPruneNonEscapingScopesState(fn.Env)
	for _, param := range fn.Params {
		switch p := param.(type) {
		case *Place:
			state.declare(p.Identifier.DeclarationId)
		case *SpreadPattern:
			state.declare(p.Place.Identifier.DeclarationId)
		}
	}
	collect := newPruneNonEscapingScopesCollector(fn.Env, state)
	VisitReactiveFunction[[]*ReactiveScope](fn, collect, []*ReactiveScope{})

	memoized := pruneNonEscapingScopesComputeMemoized(state)

	prune := &pruneNonEscapingScopesTransform{
		prunedScopes:  NewJSSet[ScopeId](),
		reassignments: NewJSMap[DeclarationId, *JSSet[*Identifier]](),
	}
	prune.SetSelf(prune)
	VisitReactiveFunction[*JSSet[DeclarationId]](fn, prune, memoized)
}

// pruneNonEscapingScopesLevel is MemoizationLevel: how to decide whether a
// value is memoized relative to the values it depends on.
type pruneNonEscapingScopesLevel string

const (
	// The value is memoized if it escapes.
	memoizationLevelMemoized pruneNonEscapingScopesLevel = "Memoized"
	// The value is memoized if its dependencies are (logical and ternary
	// expressions and others that pass their dependencies on).
	memoizationLevelConditional pruneNonEscapingScopesLevel = "Conditional"
	// The value cannot be compared with Object.is but is memoized only when
	// forced.
	memoizationLevelUnmemoized pruneNonEscapingScopesLevel = "Unmemoized"
	// The value is never memoized: it compares cheaply with Object.is.
	memoizationLevelNever pruneNonEscapingScopesLevel = "Never"
)

func pruneNonEscapingScopesJoinAliases(kind1, kind2 pruneNonEscapingScopesLevel) pruneNonEscapingScopesLevel {
	switch {
	case kind1 == memoizationLevelMemoized || kind2 == memoizationLevelMemoized:
		return memoizationLevelMemoized
	case kind1 == memoizationLevelConditional || kind2 == memoizationLevelConditional:
		return memoizationLevelConditional
	case kind1 == memoizationLevelUnmemoized || kind2 == memoizationLevelUnmemoized:
		return memoizationLevelUnmemoized
	}
	return memoizationLevelNever
}

// pruneNonEscapingScopesIdentifierNode is a node of the graph: the
// memoization level of a declaration, the declarations that flow into it
// and the scopes it is part of.
type pruneNonEscapingScopesIdentifierNode struct {
	level        pruneNonEscapingScopesLevel
	memoized     bool
	dependencies *JSSet[DeclarationId]
	scopes       *JSSet[ScopeId]
	seen         bool
}

func newPruneNonEscapingScopesIdentifierNode() *pruneNonEscapingScopesIdentifierNode {
	return &pruneNonEscapingScopesIdentifierNode{
		level:        memoizationLevelNever,
		dependencies: NewJSSet[DeclarationId](),
		scopes:       NewJSSet[ScopeId](),
	}
}

type pruneNonEscapingScopesScopeNode struct {
	dependencies []DeclarationId
	seen         bool
}

// pruneNonEscapingScopesState holds the graphs of declarations and scopes
// and the escaping values. The pass uses declaration ids rather than
// identifier ids: it follows data flow, not control flow, so every value
// that may flow into a variable counts.
type pruneNonEscapingScopesState struct {
	env *Environment
	// definitions maps the lvalue of a LoadLocal to the declaration it
	// loads, to resolve that indirection in later instructions.
	definitions    *JSMap[DeclarationId, DeclarationId]
	identifiers    *JSMap[DeclarationId, *pruneNonEscapingScopesIdentifierNode]
	scopes         *JSMap[ScopeId, *pruneNonEscapingScopesScopeNode]
	escapingValues *JSSet[DeclarationId]
}

func newPruneNonEscapingScopesState(env *Environment) *pruneNonEscapingScopesState {
	return &pruneNonEscapingScopesState{
		env:            env,
		definitions:    NewJSMap[DeclarationId, DeclarationId](),
		identifiers:    NewJSMap[DeclarationId, *pruneNonEscapingScopesIdentifierNode](),
		scopes:         NewJSMap[ScopeId, *pruneNonEscapingScopesScopeNode](),
		escapingValues: NewJSSet[DeclarationId](),
	}
}

// declare adds a node for a declaration (the function's parameters).
func (s *pruneNonEscapingScopesState) declare(id DeclarationId) {
	s.identifiers.Set(id, newPruneNonEscapingScopesIdentifierNode())
}

// visitOperand records the place's scope, if it is active at instruction
// id, and adds it to the scopes of the declaration's node.
func (s *pruneNonEscapingScopesState) visitOperand(id InstructionId, place *Place, identifier DeclarationId) {
	scope := GetPlaceScope(id, place)
	if scope == nil {
		return
	}
	if _, ok := s.scopes.Get(scope.Id); !ok {
		var deps []DeclarationId
		for dep := range scope.Dependencies.All() {
			deps = append(deps, dep.Identifier.DeclarationId)
		}
		s.scopes.Set(scope.Id, &pruneNonEscapingScopesScopeNode{dependencies: deps})
	}
	identifierNode, ok := s.identifiers.Get(identifier)
	Invariant(ok, InvariantOptions{
		Reason:      "Expected identifier to be initialized",
		Description: Str("[" + itoa(int(id)) + "] operand=" + PrintPlace(place) + " for identifier declaration " + strconv.Itoa(int(identifier))),
		Loc:         place.Loc,
	})
	identifierNode.scopes.Add(scope.Id)
}

// pruneNonEscapingScopesComputeMemoized walks the graph from the escaping
// values and returns the declarations that are memoized.
func pruneNonEscapingScopesComputeMemoized(state *pruneNonEscapingScopesState) *JSSet[DeclarationId] {
	memoized := NewJSSet[DeclarationId]()
	var visit func(id DeclarationId, forceMemoize bool) bool
	// forceMemoizeScopeDependencies memoizes every dependency of the scope
	// that can be memoized (whose level is not Never).
	forceMemoizeScopeDependencies := func(id ScopeId) {
		node, ok := state.scopes.Get(id)
		Invariant(ok, InvariantOptions{Reason: "Expected a node for all scopes", Loc: GeneratedSource})
		if node.seen {
			return
		}
		node.seen = true
		for _, dep := range node.dependencies {
			visit(dep, true)
		}
	}
	visit = func(id DeclarationId, forceMemoize bool) bool {
		node, ok := state.identifiers.Get(id)
		Invariant(ok, InvariantOptions{
			Reason: "Expected a node for all identifiers, none found for `" + strconv.Itoa(int(id)) + "`",
			Loc:    GeneratedSource,
		})
		if node.seen {
			return node.memoized
		}
		node.seen = true
		// In a cycle the node counts as not memoized until its
		// dependencies are processed.
		node.memoized = false
		hasMemoizedDependency := false
		for dep := range node.dependencies.All() {
			isDepMemoized := visit(dep, false)
			hasMemoizedDependency = hasMemoizedDependency || isDepMemoized
		}
		if node.level == memoizationLevelMemoized ||
			(node.level == memoizationLevelConditional && (hasMemoizedDependency || forceMemoize)) ||
			(node.level == memoizationLevelUnmemoized && forceMemoize) {
			node.memoized = true
			memoized.Add(id)
			for scope := range node.scopes.All() {
				forceMemoizeScopeDependencies(scope)
			}
		}
		return node.memoized
	}
	for value := range state.escapingValues.All() {
		visit(value, false)
	}
	return memoized
}

type pruneNonEscapingScopesLValue struct {
	place *Place
	level pruneNonEscapingScopesLevel
}

func pruneNonEscapingScopesPatternLValues(pattern Pattern) []pruneNonEscapingScopesLValue {
	var lvalues []pruneNonEscapingScopesLValue
	switch p := pattern.(type) {
	case *ArrayPattern:
		for _, item := range p.Items {
			switch it := item.(type) {
			case *Place:
				lvalues = append(lvalues, pruneNonEscapingScopesLValue{place: it, level: memoizationLevelConditional})
			case *SpreadPattern:
				lvalues = append(lvalues, pruneNonEscapingScopesLValue{place: it.Place, level: memoizationLevelMemoized})
			}
		}
	case *ObjectPattern:
		for _, property := range p.Properties {
			switch prop := property.(type) {
			case *ObjectProperty:
				lvalues = append(lvalues, pruneNonEscapingScopesLValue{place: prop.Place, level: memoizationLevelConditional})
			case *SpreadPattern:
				lvalues = append(lvalues, pruneNonEscapingScopesLValue{place: prop.Place, level: memoizationLevelMemoized})
			}
		}
	default:
		panic("Unexpected pattern kind `" + pattern.PatternKind() + "`")
	}
	return lvalues
}

type pruneNonEscapingScopesCollector struct {
	ReactiveVisitorBase[[]*ReactiveScope]
	env                    *Environment
	state                  *pruneNonEscapingScopesState
	memoizeJsxElements     bool
	forceMemoizePrimitives bool
}

func newPruneNonEscapingScopesCollector(env *Environment, state *pruneNonEscapingScopesState) *pruneNonEscapingScopesCollector {
	v := &pruneNonEscapingScopesCollector{
		env:                    env,
		state:                  state,
		memoizeJsxElements:     !env.Config.EnableForest,
		forceMemoizePrimitives: env.Config.EnableForest || env.Config.EnablePreserveExistingMemoizationGuarantees,
	}
	v.SetSelf(v)
	return v
}

// lvalueIf returns the lvalue with the level, or nothing for a null
// lvalue.
func pruneNonEscapingScopesLValueIf(lvalue *Place, level pruneNonEscapingScopesLevel) []pruneNonEscapingScopesLValue {
	if lvalue == nil {
		return nil
	}
	return []pruneNonEscapingScopesLValue{{place: lvalue, level: level}}
}

func pruneNonEscapingScopesMutableOperands(operands []*Place) []pruneNonEscapingScopesLValue {
	var lvalues []pruneNonEscapingScopesLValue
	for _, operand := range operands {
		if IsMutableEffect(operand.Effect, operand.Loc) {
			lvalues = append(lvalues, pruneNonEscapingScopesLValue{place: operand, level: memoizationLevelMemoized})
		}
	}
	return lvalues
}

// computeMemoizationInputs returns how a value is memoized: the places
// that alias the value with their levels (lvalues), and the places that
// the lvalues alias (rvalues).
func (v *pruneNonEscapingScopesCollector) computeMemoizationInputs(value ReactiveValue, lvalue *Place) ([]pruneNonEscapingScopesLValue, []*Place) {
	env := v.env
	switch val := value.(type) {
	case *ReactiveTernaryValue:
		// A conditional does not alias its test value.
		_, consequent := v.computeMemoizationInputs(val.Consequent, nil)
		_, alternate := v.computeMemoizationInputs(val.Alternate, nil)
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), append(slices.Clone(consequent), alternate...)
	case *ReactiveLogicalValue:
		_, left := v.computeMemoizationInputs(val.Left, nil)
		_, right := v.computeMemoizationInputs(val.Right, nil)
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), append(slices.Clone(left), right...)
	case *ReactiveSequenceValue:
		for _, instr := range val.Instructions {
			v.visitValueForMemoization(instr.Id, instr.Value, instr.Lvalue)
		}
		// Only the sequence's final value is an rvalue; its instructions
		// are nodes of their own.
		_, rvalues := v.computeMemoizationInputs(val.Value, nil)
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), rvalues
	case *JsxExpression:
		var operands []*Place
		if tag, ok := val.Tag.(*Place); ok {
			operands = append(operands, tag)
		}
		for _, prop := range val.Props {
			if prop.Kind == "JsxAttribute" {
				operands = append(operands, prop.Place)
			} else {
				operands = append(operands, prop.Argument)
			}
		}
		if val.Children != nil {
			operands = append(operands, val.Children...)
		}
		level := memoizationLevelUnmemoized
		if v.memoizeJsxElements {
			level = memoizationLevelMemoized
		}
		return pruneNonEscapingScopesLValueIf(lvalue, level), operands
	case *JsxFragment:
		level := memoizationLevelUnmemoized
		if v.memoizeJsxElements {
			level = memoizationLevelMemoized
		}
		return pruneNonEscapingScopesLValueIf(lvalue, level), val.Children
	case *NextPropertyOf, *StartMemoize, *FinishMemoize, *Debugger, *ComputedDelete, *PropertyDelete,
		*LoadGlobal, *MetaProperty, *TemplateLiteral, *Primitive, *JSXText, *BinaryExpression, *UnaryExpression:
		if v.forceMemoizePrimitives {
			// These values are primitives, which copy rather than alias,
			// but when primitives are memoized their operands are walked so
			// that the scopes reachable from them are considered.
			return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), slices.Collect(EachReactiveValueOperand(value))
		}
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelNever), nil
	case *Await:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Value}
	case *TypeCastExpression:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Value}
	case *IteratorNext:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Iterator, val.Collection}
	case *GetIterator:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Collection}
	case *LoadLocal:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Place}
	case *LoadContext:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Place}
	case *DeclareContext:
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Lvalue.Place, level: memoizationLevelMemoized}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelUnmemoized)...), nil
	case *DeclareLocal:
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Lvalue.Place, level: memoizationLevelUnmemoized}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelUnmemoized)...), nil
	case *PrefixUpdate:
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Lvalue, level: memoizationLevelConditional}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional)...), []*Place{val.Value}
	case *PostfixUpdate:
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Lvalue, level: memoizationLevelConditional}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional)...), []*Place{val.Value}
	case *StoreLocal:
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Lvalue.Place, level: memoizationLevelConditional}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional)...), []*Place{val.Value}
	case *StoreContext:
		// A context variable is never pruned.
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Lvalue.Place, level: memoizationLevelMemoized}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional)...), []*Place{val.Value}
	case *StoreGlobal:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelUnmemoized), []*Place{val.Value}
	case *Destructure:
		lvalues := pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional)
		lvalues = append(lvalues, pruneNonEscapingScopesPatternLValues(val.Lvalue.Pattern)...)
		return lvalues, []*Place{val.Value}
	case *ComputedLoad:
		// Only the object is aliased by the result.
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Object}
	case *PropertyLoad:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), []*Place{val.Object}
	case *ComputedStore:
		// The object aliases the stored value; the key is not aliased.
		lvalues := []pruneNonEscapingScopesLValue{{place: val.Object, level: memoizationLevelConditional}}
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional)...), []*Place{val.Value}
	case *ReactiveOptionalCallValue:
		_, rvalues := v.computeMemoizationInputs(val.Value, nil)
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelConditional), slices.Clone(rvalues)
	case *TaggedTemplateExpression:
		return v.callMemoizationInputs(GetFunctionCallSignature(env, val.Tag.Identifier.Type), value, lvalue)
	case *CallExpression:
		return v.callMemoizationInputs(GetFunctionCallSignature(env, val.Callee.Identifier.Type), value, lvalue)
	case *MethodCall:
		return v.callMemoizationInputs(GetFunctionCallSignature(env, val.Property.Identifier.Type), value, lvalue)
	case *RegExpLiteral, *ObjectMethod, *FunctionExpression, *ArrayExpression, *NewExpression, *ObjectExpression, *PropertyStore:
		// These values may be new objects, memoized if a returned value
		// reaches them; a mutable operand may alias any other.
		operands := slices.Collect(EachReactiveValueOperand(value))
		lvalues := pruneNonEscapingScopesMutableOperands(operands)
		return append(lvalues, pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelMemoized)...), operands
	case *UnsupportedNode:
		return pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelNever), nil
	}
	panic("Unexpected value kind `" + value.ValueKind() + "`")
}

func (v *pruneNonEscapingScopesCollector) callMemoizationInputs(signature *FunctionSignature, value ReactiveValue, lvalue *Place) ([]pruneNonEscapingScopesLValue, []*Place) {
	lvalues := pruneNonEscapingScopesLValueIf(lvalue, memoizationLevelMemoized)
	if signature != nil && signature.NoAlias {
		return lvalues, nil
	}
	operands := slices.Collect(EachReactiveValueOperand(value))
	return append(lvalues, pruneNonEscapingScopesMutableOperands(operands)...), operands
}

func (v *pruneNonEscapingScopesCollector) operandId(place *Place) DeclarationId {
	if id, ok := v.state.definitions.Get(place.Identifier.DeclarationId); ok {
		return id
	}
	return place.Identifier.DeclarationId
}

func (v *pruneNonEscapingScopesCollector) visitValueForMemoization(id InstructionId, value ReactiveValue, lvalue *Place) {
	state := v.state
	lvalues, rvalues := v.computeMemoizationInputs(value, lvalue)

	// The rvalues are part of the instruction's scope, if it has one.
	for _, operand := range rvalues {
		state.visitOperand(id, operand, v.operandId(operand))
	}

	// The rvalues are dependencies of every lvalue.
	for _, lv := range lvalues {
		lvalueId := v.operandId(lv.place)
		node, ok := state.identifiers.Get(lvalueId)
		if !ok {
			node = newPruneNonEscapingScopesIdentifierNode()
			state.identifiers.Set(lvalueId, node)
		}
		node.level = pruneNonEscapingScopesJoinAliases(node.level, lv.level)
		for _, operand := range rvalues {
			operandId := v.operandId(operand)
			if operandId == lvalueId {
				continue
			}
			node.dependencies.Add(operandId)
		}
		state.visitOperand(id, lv.place, lvalueId)
	}

	if load, ok := value.(*LoadLocal); ok && lvalue != nil {
		state.definitions.Set(lvalue.Identifier.DeclarationId, load.Place.Identifier.DeclarationId)
		return
	}
	var callee *Place
	var args []Argument
	switch val := value.(type) {
	case *CallExpression:
		callee, args = val.Callee, val.Args
	case *MethodCall:
		callee, args = val.Property, val.Args
	default:
		return
	}
	if GetHookKind(state.env, callee.Identifier) != "" {
		// The arguments of a hook escape, since they can be inputs of the
		// hook's reactive scopes, unless the hook is known not to alias
		// them.
		signature := GetFunctionCallSignature(v.env, callee.Identifier.Type)
		if signature != nil && signature.NoAlias {
			return
		}
		for _, operand := range args {
			place, ok := operand.(*Place)
			if spread, isSpread := operand.(*SpreadPattern); isSpread {
				place, ok = spread.Place, true
			}
			if ok {
				state.escapingValues.Add(place.Identifier.DeclarationId)
			}
		}
	}
}

func (v *pruneNonEscapingScopesCollector) VisitInstruction(instruction *ReactiveInstruction, _ []*ReactiveScope) {
	v.visitValueForMemoization(instruction.Id, instruction.Value, instruction.Lvalue)
}

func (v *pruneNonEscapingScopesCollector) VisitTerminal(stmt *ReactiveTerminalStatement, scopes []*ReactiveScope) {
	v.TraverseTerminal(stmt, scopes)
	ret, ok := stmt.Terminal.(*ReactiveReturnTerminal)
	if !ok {
		return
	}
	v.state.escapingValues.Add(ret.Value.Identifier.DeclarationId)
	// The scopes around a return are evaluated with it, so they are
	// dependencies of the returned value, and their dependencies are
	// memoized too.
	identifierNode, found := v.state.identifiers.Get(ret.Value.Identifier.DeclarationId)
	Invariant(found, InvariantOptions{Reason: "Expected identifier to be initialized", Loc: ret.Loc})
	for _, scope := range scopes {
		identifierNode.scopes.Add(scope.Id)
	}
}

func (v *pruneNonEscapingScopesCollector) VisitScope(scope *ReactiveScopeBlock, scopes []*ReactiveScope) {
	// The active scopes are dependencies of the variables that the scope
	// reassigns, so that if such a variable escapes, the scopes that
	// reassign it and their dependencies are memoized.
	for reassignment := range scope.Scope.Reassignments.All() {
		identifierNode, ok := v.state.identifiers.Get(reassignment.DeclarationId)
		Invariant(ok, InvariantOptions{Reason: "Expected identifier to be initialized", Loc: reassignment.Loc})
		for _, s := range scopes {
			identifierNode.scopes.Add(s.Id)
		}
		identifierNode.scopes.Add(scope.Scope.Id)
	}
	v.TraverseScope(scope, append(slices.Clone(scopes), scope.Scope))
}

// pruneNonEscapingScopesTransform prunes the scopes without a memoized
// output.
type pruneNonEscapingScopesTransform struct {
	ReactiveTransformBase[*JSSet[DeclarationId]]
	prunedScopes *JSSet[ScopeId]
	// reassignments tracks the values assigned to each variable, to mark
	// the FinishMemoize of an inlined useMemo as pruned.
	reassignments *JSMap[DeclarationId, *JSSet[*Identifier]]
}

func (t *pruneNonEscapingScopesTransform) TransformScope(scopeBlock *ReactiveScopeBlock, state *JSSet[DeclarationId]) Transformed {
	t.VisitScope(scopeBlock, state)
	// A scope that looks empty because its value is returned early from
	// inside it is kept here; PruneUnusedScopes prunes it after
	// PropagateEarlyReturns.
	scope := scopeBlock.Scope
	if (scope.Declarations.Len() == 0 && scope.Reassignments.Len() == 0) || scope.EarlyReturnValue != nil {
		return Transformed{Kind: TransformKeep}
	}
	hasMemoizedOutput := false
	for _, decl := range scope.Declarations.All() {
		if state.Has(decl.Identifier.DeclarationId) {
			hasMemoizedOutput = true
			break
		}
	}
	if !hasMemoizedOutput {
		for identifier := range scope.Reassignments.All() {
			if state.Has(identifier.DeclarationId) {
				hasMemoizedOutput = true
				break
			}
		}
	}
	if hasMemoizedOutput {
		return Transformed{Kind: TransformKeep}
	}
	t.prunedScopes.Add(scope.Id)
	return Transformed{Kind: TransformReplaceMany, Values: *scopeBlock.Instructions}
}

// TransformInstruction marks the FinishMemoize of a value whose scopes
// were all pruned as pruned: the value does not need memoization, so
// ValidatePreservedManualMemoization must not report it.
func (t *pruneNonEscapingScopesTransform) TransformInstruction(instruction *ReactiveInstruction, state *JSSet[DeclarationId]) Transformed {
	t.TraverseInstruction(instruction, state)
	switch value := instruction.Value.(type) {
	case *StoreLocal:
		if value.Lvalue.Kind == InstructionKindReassign {
			// An inlined useMemo can give a temporary that is reassigned.
			ids := GetOrInsertDefault(t.reassignments, value.Lvalue.Place.Identifier.DeclarationId, NewJSSet[*Identifier]())
			ids.Add(value.Value.Identifier)
		}
	case *LoadLocal:
		if value.Place.Identifier.Scope != nil && instruction.Lvalue != nil && instruction.Lvalue.Identifier.Scope == nil {
			// A simpler inlined useMemo assigns the original lvalue with a
			// LoadLocal.
			ids := GetOrInsertDefault(t.reassignments, instruction.Lvalue.Identifier.DeclarationId, NewJSSet[*Identifier]())
			ids.Add(value.Place.Identifier)
		}
	case *FinishMemoize:
		var decls []*Identifier
		if value.Decl.Identifier.Scope == nil {
			// An inlined useMemo: every value assigned to the temporary of
			// the IIFE must be memoized.
			if set, ok := t.reassignments.Get(value.Decl.Identifier.DeclarationId); ok {
				decls = set.Values()
			} else {
				decls = []*Identifier{value.Decl.Identifier}
			}
		} else {
			decls = []*Identifier{value.Decl.Identifier}
		}
		all := true
		for _, decl := range decls {
			if !(decl.Scope == nil || t.prunedScopes.Has(decl.Scope.Id)) {
				all = false
				break
			}
		}
		if all {
			value.Pruned = true
		}
	}
	return Transformed{Kind: TransformKeep}
}
