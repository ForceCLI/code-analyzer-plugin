package reactcompiler

import "slices"

// This file is HIR/PropagateScopeDependenciesHIR.ts.

// PropagateScopeDependenciesHIR computes the dependencies of each reactive
// scope, the values declared in a scope and used after it, and the
// variables declared outside a scope and reassigned in it.
func PropagateScopeDependenciesHIR(fn *HIRFunction) {
	usedOutsideDeclaringScope := FindTemporariesUsedOutsideDeclaringScope(fn)
	temporaries := CollectTemporariesSidemap(fn, usedOutsideDeclaringScope)
	optionalChains := CollectOptionalChainSidemap(fn)

	hoistablePropertyLoads := KeyByScopeId(fn, CollectHoistablePropertyLoads(fn, temporaries, optionalChains.HoistableObjects))

	allTemporaries := temporaries.Clone()
	for id, dep := range optionalChains.TemporariesReadInOptional.All() {
		allTemporaries.Set(id, dep)
	}
	scopeDeps := collectScopeDependencies(fn, usedOutsideDeclaringScope, allTemporaries, optionalChains.ProcessedInstrsInOptional)

	// Derive the minimal set of hoistable dependencies of each scope.
	for scope, deps := range scopeDeps.All() {
		if len(deps) == 0 {
			continue
		}

		// Step 1: find the hoistable accesses at the block where the scope
		// begins.
		hoistables, _ := hoistablePropertyLoads.Get(scope.Id)
		Invariant(hoistables != nil, InvariantOptions{
			Reason: "[PropagateScopeDependencies] Scope not found in tracked blocks",
			Loc:    GeneratedSource,
		})
		// Step 2: compute the hoistable dependencies.
		var hoistableObjects []*ReactiveScopeDependency
		for o := range hoistables.AssumedNonNullObjects.All() {
			hoistableObjects = append(hoistableObjects, o.FullPath)
		}
		tree := NewReactiveScopeDependencyTreeHIR(hoistableObjects)
		for _, dep := range deps {
			copied := *dep
			tree.AddDependency(&copied)
		}

		// Step 3: reduce the dependencies to a minimal set.
		candidates := tree.DeriveMinimalDependencies()
		for candidateDep := range candidates.All() {
			if !IterableSome(scope.Dependencies.All(), func(existingDep *ReactiveScopeDependency) bool {
				return existingDep.Identifier.DeclarationId == candidateDep.Identifier.DeclarationId &&
					AreEqualPaths(existingDep.Path, candidateDep.Path)
			}) {
				scope.Dependencies.Add(candidateDep)
			}
		}
	}
}

// FindTemporariesUsedOutsideDeclaringScope returns the declarations of the
// LoadLocal, LoadContext and PropertyLoad lvalues that are used after the
// scope in which they are declared, unless that scope is pruned.
func FindTemporariesUsedOutsideDeclaringScope(fn *HIRFunction) *JSSet[DeclarationId] {
	// The scope in which each LoadLocal, LoadContext and PropertyLoad lvalue
	// is declared.
	declarations := NewJSMap[DeclarationId, ScopeId]()
	prunedScopes := NewJSSet[ScopeId]()
	scopeTraversal := NewScopeBlockTraversal()
	usedOutsideDeclaringScope := NewJSSet[DeclarationId]()

	handlePlace := func(place *Place) {
		declaringScope, ok := declarations.Get(place.Identifier.DeclarationId)
		if ok && !scopeTraversal.IsScopeActive(declaringScope) && !prunedScopes.Has(declaringScope) {
			// The declaring scope is not active: the place is used outside
			// of it.
			usedOutsideDeclaringScope.Add(place.Identifier.DeclarationId)
		}
	}

	handleInstruction := func(instr *Instruction) {
		scope, ok := scopeTraversal.CurrentScope()
		if !ok || prunedScopes.Has(scope) {
			return
		}
		switch instr.Value.(type) {
		case *LoadLocal, *LoadContext, *PropertyLoad:
			declarations.Set(instr.Lvalue.Identifier.DeclarationId, scope)
		}
	}

	for blockId, block := range fn.Body.Blocks.All() {
		scopeTraversal.RecordScopes(block)
		if scopeStartInfo, ok := scopeTraversal.BlockInfos.Get(blockId); ok && scopeStartInfo.Kind == "begin" && scopeStartInfo.Pruned {
			prunedScopes.Add(scopeStartInfo.Scope.Id)
		}
		for _, instr := range block.Instructions {
			for place := range EachInstructionOperand(instr) {
				handlePlace(place)
			}
			handleInstruction(instr)
		}

		for place := range EachTerminalOperand(block.Terminal) {
			handlePlace(place)
		}
	}
	return usedOutsideDeclaringScope
}

// CollectTemporariesSidemap maps the lvalues of the LoadLocal and
// PropertyLoad instructions of a function and its inner functions to the
// path they load: given
//
//	$0 = LoadLocal 'a'
//	$1 = PropertyLoad $0, 'b'
//
// $0 maps to a and $1 to a.b. A load is only recorded if moving the read
// from where it is loaded to where it is used is valid. A load within the
// reactive scope range (which stands in for the mutable range) of its
// source may be followed by a reassignment or mutation of the source, so
// such loads are not recorded: in
//
//	scope @0 { $0 = arr = [1, 2, 3, ...arg]; $1 = arr.length; $2 = arr.push(0) }
//	scope @1 { $3 = [$1, $2] }
//
// scope @1 must depend on $1 rather than arr.length, which changes between
// $1 and $3.
func CollectTemporariesSidemap(fn *HIRFunction, usedOutsideDeclaringScope *JSSet[DeclarationId]) *JSMap[IdentifierId, *ReactiveScopeDependency] {
	temporaries := NewJSMap[IdentifierId, *ReactiveScopeDependency]()
	collectTemporariesSidemapImpl(fn, usedOutsideDeclaringScope, temporaries, nil)
	return temporaries
}

// isLoadContextMutable reports whether the value is a LoadContext at or
// after the end of the scope of the context variable. Not every context
// variable has a scope, because the mutability analysis of function
// expressions does not replay the mutations of captured context.
func isLoadContextMutable(instrValue InstructionValue, id InstructionId) bool {
	if load, ok := instrValue.(*LoadContext); ok {
		return load.Place.Identifier.Scope != nil && id >= load.Place.Identifier.Scope.Range.End
	}
	return false
}

// collectTemporariesSidemapImpl collects the LoadLocal and PropertyLoad
// instructions of a function and its inner functions into one map, since
// identifier ids are unique across functions. innerFnInstrId is the id of
// the outermost function expression instruction when fn is an inner
// function, nil otherwise.
func collectTemporariesSidemapImpl(fn *HIRFunction, usedOutsideDeclaringScope *JSSet[DeclarationId], temporaries *JSMap[IdentifierId, *ReactiveScopeDependency], innerFnInstrId *InstructionId) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			value, lvalue := instr.Value, instr.Lvalue
			instrId := instr.Id
			if innerFnInstrId != nil {
				instrId = *innerFnInstrId
			}
			usedOutside := usedOutsideDeclaringScope.Has(lvalue.Identifier.DeclarationId)

			if load, ok := value.(*PropertyLoad); ok && !usedOutside {
				// Every dependency of an inner function must have a base
				// identifier of the outermost component or hook, since an
				// inner function cannot be split into several scopes.
				if innerFnInstrId == nil || temporaries.Has(load.Object.Identifier.Id) {
					property := getDependencyProperty(load.Object, load.Property, false, load.Loc, temporaries)
					temporaries.Set(lvalue.Identifier.Id, property)
				}
				continue
			}
			var loadedPlace *Place
			var loadLoc *SourceLocation
			switch v := value.(type) {
			case *LoadLocal:
				loadedPlace, loadLoc = v.Place, v.Loc
			case *LoadContext:
				if isLoadContextMutable(value, instrId) {
					loadedPlace, loadLoc = v.Place, v.Loc
				}
			}
			if loadedPlace != nil && lvalue.Identifier.Name == nil && loadedPlace.Identifier.Name != nil && !usedOutside {
				if innerFnInstrId == nil || slices.ContainsFunc(fn.Context, func(context *Place) bool {
					return context.Identifier.Id == loadedPlace.Identifier.Id
				}) {
					temporaries.Set(lvalue.Identifier.Id, &ReactiveScopeDependency{
						Identifier: loadedPlace.Identifier,
						Reactive:   loadedPlace.Reactive,
						Path:       DependencyPath{},
						Loc:        loadLoc,
					})
				}
				continue
			}
			var inner *HIRFunction
			switch v := value.(type) {
			case *FunctionExpression:
				inner = v.LoweredFunc.Func
			case *ObjectMethod:
				inner = v.LoweredFunc.Func
			}
			if inner != nil {
				innerId := innerFnInstrId
				if innerId == nil {
					id := instrId
					innerId = &id
				}
				collectTemporariesSidemapImpl(inner, usedOutsideDeclaringScope, temporaries, innerId)
			}
		}
	}
}

// getDependencyProperty is getProperty: the dependency for a load of
// propertyName from object, whose base is the path object loads when the
// sidemap has one (x for $0 = LoadLocal x, x.y for $1 = PropertyLoad
// $0.y), or object itself.
func getDependencyProperty(object *Place, propertyName PropertyLiteral, optional bool, loc *SourceLocation, temporaries *JSMap[IdentifierId, *ReactiveScopeDependency]) *ReactiveScopeDependency {
	resolvedDependency, _ := temporaries.Get(object.Identifier.Id)
	entry := DependencyPathEntry{Property: propertyName, Optional: optional, Loc: loc}
	if resolvedDependency == nil {
		return &ReactiveScopeDependency{
			Identifier: object.Identifier,
			Reactive:   object.Reactive,
			Path:       DependencyPath{entry},
			Loc:        loc,
		}
	}
	path := make(DependencyPath, len(resolvedDependency.Path), len(resolvedDependency.Path)+1)
	copy(path, resolvedDependency.Path)
	path = append(path, entry)
	return &ReactiveScopeDependency{
		Identifier: resolvedDependency.Identifier,
		Reactive:   resolvedDependency.Reactive,
		Path:       path,
		Loc:        loc,
	}
}

// scopeDecl is where a value was declared: the instruction and the scopes
// active there.
type scopeDecl struct {
	id    InstructionId
	scope *Stack[*ReactiveScope]
}

// scopeDependencyList is a list of dependencies being collected for a
// scope; the stack holds pointers to it because slices are not comparable.
type scopeDependencyList struct {
	deps []*ReactiveScopeDependency
}

// DependencyCollectionContext collects the dependencies of the reactive
// scopes while the instructions are visited in order.
type DependencyCollectionContext struct {
	declarations  *JSMap[DeclarationId, *scopeDecl]
	reassignments *JSMap[*Identifier, *scopeDecl]

	scopes *Stack[*ReactiveScope]
	// dependencies holds the dependencies used in each active scope.
	dependencies *Stack[*scopeDependencyList]
	Deps         *JSMap[*ReactiveScope, []*ReactiveScopeDependency]

	temporaries                 *JSMap[IdentifierId, *ReactiveScopeDependency]
	temporariesUsedOutsideScope *JSSet[DeclarationId]
	processedInstrsInOptional   *JSSet[any]

	// innerFnOuterInstrId is the id of the outermost function expression
	// instruction while an inner function is visited, nil otherwise (see
	// Declare).
	innerFnOuterInstrId *InstructionId
}

func NewDependencyCollectionContext(temporariesUsedOutsideScope *JSSet[DeclarationId], temporaries *JSMap[IdentifierId, *ReactiveScopeDependency], processedInstrsInOptional *JSSet[any]) *DependencyCollectionContext {
	return &DependencyCollectionContext{
		declarations:                NewJSMap[DeclarationId, *scopeDecl](),
		reassignments:               NewJSMap[*Identifier, *scopeDecl](),
		Deps:                        NewJSMap[*ReactiveScope, []*ReactiveScopeDependency](),
		temporaries:                 temporaries,
		temporariesUsedOutsideScope: temporariesUsedOutsideScope,
		processedInstrsInOptional:   processedInstrsInOptional,
	}
}

func (c *DependencyCollectionContext) EnterScope(scope *ReactiveScope) {
	c.dependencies = c.dependencies.Push(&scopeDependencyList{})
	c.scopes = c.scopes.Push(scope)
}

func (c *DependencyCollectionContext) ExitScope(scope *ReactiveScope, pruned bool) {
	// The dependencies collected for the scope being exited.
	scopedDependencies, ok := c.dependencies.Value()
	Invariant(ok, InvariantOptions{
		Reason: "[PropagateScopeDeps]: Unexpected scope mismatch",
		Loc:    scope.Loc,
	})

	c.scopes = c.scopes.Pop()
	c.dependencies = c.dependencies.Pop()

	// The dependencies of the exiting scope propagate to the outer scope
	// by the rules of the other dependencies: a child scope may depend on
	// values created in the outer scope, which cannot be dependencies of
	// the outer scope.
	for _, dep := range scopedDependencies.deps {
		if c.checkValidDependency(dep) {
			if outer, ok := c.dependencies.Value(); ok {
				outer.deps = append(outer.deps, dep)
			}
		}
	}

	if !pruned {
		c.Deps.Set(scope, scopedDependencies.deps)
	}
}

func (c *DependencyCollectionContext) IsUsedOutsideDeclaringScope(place *Place) bool {
	return c.temporariesUsedOutsideScope.Has(place.Identifier.DeclarationId)
}

// Declare records where a value is declared and the scopes active there,
// which later tells whether a dependency belongs to a scope: a value
// cannot be a dependency of the scope where it originates.
//
// Declarations and reassignments in inner functions are not recorded: an
// inner function cannot be split by scope boundaries and consumes its own
// declarations, its reassignments are context variables whose mutable
// ranges already account for them, and the instruction ids of inner
// functions cannot be compared with those of the outer function.
func (c *DependencyCollectionContext) Declare(identifier *Identifier, id InstructionId, scope *Stack[*ReactiveScope]) {
	if c.innerFnOuterInstrId != nil {
		return
	}
	decl := &scopeDecl{id: id, scope: scope}
	if !c.declarations.Has(identifier.DeclarationId) {
		c.declarations.Set(identifier.DeclarationId, decl)
	}
	c.reassignments.Set(identifier, decl)
}

func (c *DependencyCollectionContext) HasDeclared(identifier *Identifier) bool {
	return c.declarations.Has(identifier.DeclarationId)
}

// checkValidDependency reports whether a value is a valid dependency of
// the current scope: declared before the scope starts, and neither a ref
// value nor an object method, which codegen puts back into its object
// literal.
func (c *DependencyCollectionContext) checkValidDependency(maybeDependency *ReactiveScopeDependency) bool {
	if IsRefValueType(maybeDependency.Identifier) {
		return false
	}
	if IsObjectMethodType(maybeDependency.Identifier) {
		return false
	}
	identifier := maybeDependency.Identifier
	currentDeclaration, ok := c.reassignments.Get(identifier)
	if !ok {
		currentDeclaration, ok = c.declarations.Get(identifier.DeclarationId)
	}
	currentScope, hasScope := c.scopes.Value()
	return hasScope && ok && currentDeclaration.id < currentScope.Range.Start
}

func (c *DependencyCollectionContext) isScopeActive(scope *ReactiveScope) bool {
	return c.scopes.Find(func(s *ReactiveScope) bool { return s == scope })
}

// CurrentScope is the stack of active scopes.
func (c *DependencyCollectionContext) CurrentScope() *Stack[*ReactiveScope] {
	return c.scopes
}

// VisitOperand visits a place, resolved to the path it loads if it is a
// temporary of a property load.
func (c *DependencyCollectionContext) VisitOperand(place *Place) {
	dep, _ := c.temporaries.Get(place.Identifier.Id)
	if dep == nil {
		dep = &ReactiveScopeDependency{
			Identifier: place.Identifier,
			Reactive:   place.Reactive,
			Path:       DependencyPath{},
			Loc:        place.Loc,
		}
	}
	c.VisitDependency(dep)
}

func (c *DependencyCollectionContext) VisitProperty(object *Place, property PropertyLiteral, optional bool, loc *SourceLocation) {
	c.VisitDependency(getDependencyProperty(object, property, optional, loc, c.temporaries))
}

func (c *DependencyCollectionContext) VisitDependency(maybeDependency *ReactiveScopeDependency) {
	// A value used after the scope that defines it has ended must be a
	// declaration of that scope, whether or not it is a const, since later
	// code needs it. A value cannot be a dependency of the scope where it
	// originates.
	//
	// A value without a declaration is not a local variable (BuildHIR
	// initializes every declaration, such as let x;).
	originalDeclaration, ok := c.declarations.Get(maybeDependency.Identifier.DeclarationId)
	if ok {
		if declScope, hasScope := originalDeclaration.scope.Value(); hasScope {
			originalDeclaration.scope.Each(func(scope *ReactiveScope) {
				if !c.isScopeActive(scope) && !scopeDeclaresDeclaration(scope, maybeDependency.Identifier.DeclarationId) {
					scope.Declarations.Set(maybeDependency.Identifier.Id, &ReactiveScopeDeclaration{
						Identifier: maybeDependency.Identifier,
						Scope:      declScope,
					})
				}
			})
		}
	}

	// An access to ref.current is not a valid dependency; the ref is.
	if IsUseRefType(maybeDependency.Identifier) && len(maybeDependency.Path) > 0 &&
		!maybeDependency.Path[0].Property.IsNumber && maybeDependency.Path[0].Property.String == "current" {
		maybeDependency = &ReactiveScopeDependency{
			Identifier: maybeDependency.Identifier,
			Reactive:   maybeDependency.Reactive,
			Path:       DependencyPath{},
			Loc:        maybeDependency.Loc,
		}
	}
	if c.checkValidDependency(maybeDependency) {
		// checkValidDependency requires a current scope, and the stacks of
		// scopes and dependencies are pushed and popped together.
		list, _ := c.dependencies.Value()
		list.deps = append(list.deps, maybeDependency)
	}
}

// scopeDeclaresDeclaration reports whether one of the scope's
// declarations has the declaration id.
func scopeDeclaresDeclaration(scope *ReactiveScope, id DeclarationId) bool {
	for _, decl := range scope.Declarations.All() {
		if decl.Identifier.DeclarationId == id {
			return true
		}
	}
	return false
}

// VisitReassignment records a variable declared outside the current scope
// and reassigned in it as a reassignment of the scope.
func (c *DependencyCollectionContext) VisitReassignment(place *Place) {
	currentScope, ok := c.scopes.Value()
	if ok && !IterableSome(currentScope.Reassignments.All(), func(identifier *Identifier) bool {
		return identifier.DeclarationId == place.Identifier.DeclarationId
	}) && c.checkValidDependency(&ReactiveScopeDependency{
		Identifier: place.Identifier,
		Reactive:   place.Reactive,
		Path:       DependencyPath{},
		Loc:        place.Loc,
	}) {
		currentScope.Reassignments.Add(place.Identifier)
	}
}

// EnterInnerFn calls cb while the inner function of the instruction (a
// FunctionExpression or ObjectMethod) is visited.
func (c *DependencyCollectionContext) EnterInnerFn(innerFn *Instruction, cb func()) {
	prevContext := c.innerFnOuterInstrId
	if c.innerFnOuterInstrId == nil {
		id := innerFn.Id
		c.innerFnOuterInstrId = &id
	}
	cb()
	c.innerFnOuterInstrId = prevContext
}

// IsDeferredDependency reports whether an instruction (*Instruction) or a
// terminal (Terminal) is a subexpression of another dependency, which is
// added where it is used: one that an optional chain covers, or an
// instruction whose lvalue is in the temporaries sidemap.
func (c *DependencyCollectionContext) IsDeferredDependency(value any) bool {
	if c.processedInstrsInOptional.Has(value) {
		return true
	}
	instr, ok := value.(*Instruction)
	return ok && c.temporaries.Has(instr.Lvalue.Identifier.Id)
}

// HandleInstruction records the declarations, reassignments and
// dependencies of an instruction.
func HandleInstruction(instr *Instruction, context *DependencyCollectionContext) {
	id, lvalue := instr.Id, instr.Lvalue
	context.Declare(lvalue.Identifier, id, context.CurrentScope())
	if context.IsDeferredDependency(instr) {
		return
	}
	switch value := instr.Value.(type) {
	case *PropertyLoad:
		context.VisitProperty(value.Object, value.Property, false, value.Loc)
	case *StoreLocal:
		context.VisitOperand(value.Value)
		if value.Lvalue.Kind == InstructionKindReassign {
			context.VisitReassignment(value.Lvalue.Place)
		}
		context.Declare(value.Lvalue.Place.Identifier, id, context.CurrentScope())
	case *DeclareLocal, *DeclareContext:
		// A variable may be declared and never initialized; its declaration
		// must be kept (and hoisted) if it is in a reactive scope, so every
		// DeclareLocal is a declaration. A hoisted context variable only
		// becomes live at its first assignment, so hoisted declarations
		// are not, which avoids dependencies on them.
		var lv LValue
		if d, ok := value.(*DeclareLocal); ok {
			lv = d.Lvalue
		} else {
			lv = value.(*DeclareContext).Lvalue
		}
		if ConvertHoistedLValueKind(lv.Kind) == "" {
			context.Declare(lv.Place.Identifier, id, context.CurrentScope())
		}
	case *Destructure:
		context.VisitOperand(value.Value)
		for place := range EachPatternOperand(value.Lvalue.Pattern) {
			if value.Lvalue.Kind == InstructionKindReassign {
				context.VisitReassignment(place)
			}
			context.Declare(place.Identifier, id, context.CurrentScope())
		}
	case *StoreContext:
		// A StoreContext to a context variable with a hoisted declaration
		// that is not yet declared is the declaration (as in
		// PruneHoistedContexts).
		if !context.HasDeclared(value.Lvalue.Place.Identifier) || value.Lvalue.Kind != InstructionKindReassign {
			context.Declare(value.Lvalue.Place.Identifier, id, context.CurrentScope())
		}
		for operand := range EachInstructionValueOperand(value) {
			context.VisitOperand(operand)
		}
	default:
		for operand := range EachInstructionValueOperand(value) {
			context.VisitOperand(operand)
		}
	}
}

func collectScopeDependencies(fn *HIRFunction, usedOutsideDeclaringScope *JSSet[DeclarationId], temporaries *JSMap[IdentifierId, *ReactiveScopeDependency], processedInstrsInOptional *JSSet[any]) *JSMap[*ReactiveScope, []*ReactiveScopeDependency] {
	context := NewDependencyCollectionContext(usedOutsideDeclaringScope, temporaries, processedInstrsInOptional)

	for _, param := range fn.Params {
		switch p := param.(type) {
		case *Place:
			context.Declare(p.Identifier, MakeInstructionId(0), EmptyStack[*ReactiveScope]())
		case *SpreadPattern:
			context.Declare(p.Place.Identifier, MakeInstructionId(0), EmptyStack[*ReactiveScope]())
		}
	}

	scopeTraversal := NewScopeBlockTraversal()

	var handleFunction func(fn *HIRFunction)
	handleFunction = func(fn *HIRFunction) {
		for blockId, block := range fn.Body.Blocks.All() {
			scopeTraversal.RecordScopes(block)
			if scopeBlockInfo, ok := scopeTraversal.BlockInfos.Get(blockId); ok {
				if scopeBlockInfo.Kind == "begin" {
					context.EnterScope(scopeBlockInfo.Scope)
				} else if scopeBlockInfo.Kind == "end" {
					context.ExitScope(scopeBlockInfo.Scope, scopeBlockInfo.Pruned)
				}
			}
			// The optional chains that phis refer to are dependencies.
			for phi := range block.Phis.All() {
				for _, operand := range phi.Operands.All() {
					if maybeOptionalChain, ok := temporaries.Get(operand.Identifier.Id); ok && maybeOptionalChain != nil {
						context.VisitDependency(maybeOptionalChain)
					}
				}
			}
			for _, instr := range block.Instructions {
				var innerFn *HIRFunction
				switch value := instr.Value.(type) {
				case *FunctionExpression:
					innerFn = value.LoweredFunc.Func
				case *ObjectMethod:
					innerFn = value.LoweredFunc.Func
				}
				if innerFn != nil {
					context.Declare(instr.Lvalue.Identifier, instr.Id, context.CurrentScope())
					// The dependencies of the inner function are those of
					// the instruction.
					context.EnterInnerFn(instr, func() {
						handleFunction(innerFn)
					})
				} else {
					HandleInstruction(instr, context)
				}
			}

			if !context.IsDeferredDependency(block.Terminal) {
				for place := range EachTerminalOperand(block.Terminal) {
					context.VisitOperand(place)
				}
			}
		}
	}

	handleFunction(fn)
	return context.Deps
}
