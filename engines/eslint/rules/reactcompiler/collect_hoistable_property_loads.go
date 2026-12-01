package reactcompiler

import "strconv"

// This file is HIR/CollectHoistablePropertyLoads.ts.

// BlockInfo is the result of CollectHoistablePropertyLoads for a block:
// the objects that can be assumed to be non-null in it, whose property
// loads can be hoisted.
type BlockInfo struct {
	Block                 *BasicBlock
	AssumedNonNullObjects *JSSet[*PropertyPathNode]
}

// PropertyPathNode is a node of the PropertyPathRegistry: a root
// identifier (Parent nil) or a property load from its parent. A path has
// one node, so nodes are compared by identity.
type PropertyPathNode struct {
	properties         *JSMap[PropertyLiteral, *PropertyPathNode]
	optionalProperties *JSMap[PropertyLiteral, *PropertyPathNode]
	Parent             *PropertyPathNode
	// FullPath is the path from the root, recorded to make later
	// computations simpler.
	FullPath    *ReactiveScopeDependency
	HasOptional bool
	// root is the root's identifier, set on roots only.
	root IdentifierId
}

// propertyPathRegistry dedupes property loads (such as a.b.c), which makes
// the intersections of sets of them simpler.
type propertyPathRegistry struct {
	roots *JSMap[IdentifierId, *PropertyPathNode]
}

func newPropertyPathRegistry() *propertyPathRegistry {
	return &propertyPathRegistry{roots: NewJSMap[IdentifierId, *PropertyPathNode]()}
}

func (r *propertyPathRegistry) getOrCreateIdentifier(identifier *Identifier, reactive bool, loc *SourceLocation) *PropertyPathNode {
	// Reads from a statically scoped variable are always safe in
	// JavaScript, except in the temporal dead zone, which this pass does
	// not handle.
	rootNode, ok := r.roots.Get(identifier.Id)
	if !ok {
		rootNode = &PropertyPathNode{
			root:               identifier.Id,
			properties:         NewJSMap[PropertyLiteral, *PropertyPathNode](),
			optionalProperties: NewJSMap[PropertyLiteral, *PropertyPathNode](),
			FullPath: &ReactiveScopeDependency{
				Identifier: identifier,
				Reactive:   reactive,
				Path:       DependencyPath{},
				Loc:        loc,
			},
		}
		r.roots.Set(identifier.Id, rootNode)
	} else {
		Invariant(reactive == rootNode.FullPath.Reactive, InvariantOptions{
			Reason: "[HoistablePropertyLoads] Found inconsistencies in `reactive` flag when deduping identifier reads within the same scope",
			Loc:    identifier.Loc,
		})
	}
	return rootNode
}

func getOrCreatePropertyEntry(parent *PropertyPathNode, entry DependencyPathEntry) *PropertyPathNode {
	m := parent.properties
	if entry.Optional {
		m = parent.optionalProperties
	}
	child, ok := m.Get(entry.Property)
	if !ok {
		path := make(DependencyPath, len(parent.FullPath.Path), len(parent.FullPath.Path)+1)
		copy(path, parent.FullPath.Path)
		path = append(path, entry)
		child = &PropertyPathNode{
			properties:         NewJSMap[PropertyLiteral, *PropertyPathNode](),
			optionalProperties: NewJSMap[PropertyLiteral, *PropertyPathNode](),
			Parent:             parent,
			FullPath: &ReactiveScopeDependency{
				Identifier: parent.FullPath.Identifier,
				Reactive:   parent.FullPath.Reactive,
				Path:       path,
				Loc:        entry.Loc,
			},
			HasOptional: parent.HasOptional || entry.Optional,
		}
		m.Set(entry.Property, child)
	}
	return child
}

func (r *propertyPathRegistry) getOrCreateProperty(n *ReactiveScopeDependency) *PropertyPathNode {
	// Dependencies are added in the order of the instructions, so every
	// subpath of a PropertyLoad exists already (a.b before a.b.c).
	currNode := r.getOrCreateIdentifier(n.Identifier, n.Reactive, n.Loc)
	if len(n.Path) == 0 {
		return currNode
	}
	for i := 0; i < len(n.Path)-1; i++ {
		currNode = getOrCreatePropertyEntry(currNode, n.Path[i])
	}
	return getOrCreatePropertyEntry(currNode, n.Path[len(n.Path)-1])
}

type collectHoistablePropertyLoadsContext struct {
	temporaries               *JSMap[IdentifierId, *ReactiveScopeDependency]
	knownImmutableIdentifiers *JSSet[IdentifierId]
	hoistableFromOptionals    *JSMap[BlockId, *ReactiveScopeDependency]
	registry                  *propertyPathRegistry
	// nestedFnImmutableContext holds, for an inner function, the context
	// variables (captured from an outer function) that are immutable; nil
	// for null.
	nestedFnImmutableContext *JSSet[IdentifierId]
	// assumedInvokedFns are the functions assumed to be called eventually,
	// unlike, for example, the callback of Array.map.
	assumedInvokedFns *JSSet[*LoweredFunction]
}

// CollectHoistablePropertyLoads finds, by an analysis of the control flow
// graph, the objects that each block can assume to be non-null. It does
// not account for mutable or declaration ranges, so it may assume an
// object non-null before it is constructed; PropagateScopeDependenciesHIR
// only takes dependencies on values constructed before a scope, which
// filters those out.
//
// temporaries maps identifiers to the paths they load (without optional
// chains); hoistableFromOptionals maps optional blocks to the optional
// paths from which non-optional loads are safe (see
// CollectOptionalChainSidemap).
func CollectHoistablePropertyLoads(fn *HIRFunction, temporaries *JSMap[IdentifierId, *ReactiveScopeDependency], hoistableFromOptionals *JSMap[BlockId, *ReactiveScopeDependency]) *JSMap[BlockId, *BlockInfo] {
	registry := newPropertyPathRegistry()
	// Mutable range inference sometimes gives known-immutable values
	// (props, hook parameters) a mutable range and scope, so they are
	// tracked to avoid regressions.
	knownImmutableIdentifiers := NewJSSet[IdentifierId]()
	if fn.FnType == ReactFunctionComponent || fn.FnType == ReactFunctionHook {
		for _, p := range fn.Params {
			if place, ok := p.(*Place); ok {
				knownImmutableIdentifiers.Add(place.Identifier.Id)
			}
		}
	}
	return collectHoistablePropertyLoadsImpl(fn, &collectHoistablePropertyLoadsContext{
		temporaries:               temporaries,
		knownImmutableIdentifiers: knownImmutableIdentifiers,
		hoistableFromOptionals:    hoistableFromOptionals,
		registry:                  registry,
		assumedInvokedFns:         getAssumedInvokedFunctions(fn, nil),
	})
}

// CollectHoistablePropertyLoadsInInnerFn is CollectHoistablePropertyLoads
// for the function of a FunctionExpression instruction.
func CollectHoistablePropertyLoadsInInnerFn(fnInstr *Instruction, temporaries *JSMap[IdentifierId, *ReactiveScopeDependency], hoistableFromOptionals *JSMap[BlockId, *ReactiveScopeDependency]) *JSMap[BlockId, *BlockInfo] {
	fn := fnInstr.Value.(*FunctionExpression).LoweredFunc.Func
	initialContext := &collectHoistablePropertyLoadsContext{
		temporaries:               temporaries,
		knownImmutableIdentifiers: NewJSSet[IdentifierId](),
		hoistableFromOptionals:    hoistableFromOptionals,
		registry:                  newPropertyPathRegistry(),
		assumedInvokedFns:         getAssumedInvokedFunctions(fn, nil),
	}
	nestedFnImmutableContext := NewJSSet[IdentifierId]()
	for _, place := range fn.Context {
		if isImmutableAtInstr(place.Identifier, fnInstr.Id, initialContext) {
			nestedFnImmutableContext.Add(place.Identifier.Id)
		}
	}
	initialContext.nestedFnImmutableContext = nestedFnImmutableContext
	return collectHoistablePropertyLoadsImpl(fn, initialContext)
}

func collectHoistablePropertyLoadsImpl(fn *HIRFunction, context *collectHoistablePropertyLoadsContext) *JSMap[BlockId, *BlockInfo] {
	nodes := collectNonNullsInBlocks(fn, context)
	propagateNonNull(fn, nodes, context.registry)
	return nodes
}

// KeyByScopeId maps the scopes of the function's scope terminals to the
// value of their first block in source.
func KeyByScopeId[T any](fn *HIRFunction, source *JSMap[BlockId, T]) *JSMap[ScopeId, T] {
	keyedByScopeId := NewJSMap[ScopeId, T]()
	for _, block := range fn.Body.Blocks.All() {
		if terminal, ok := block.Terminal.(*ReactiveScopeTerminal); ok {
			value, _ := source.Get(terminal.Block)
			keyedByScopeId.Set(terminal.Scope.Id, value)
		}
	}
	return keyedByScopeId
}

func getMaybeNonNullInInstruction(value InstructionValue, context *collectHoistablePropertyLoadsContext) *PropertyPathNode {
	var path *ReactiveScopeDependency
	switch v := value.(type) {
	case *PropertyLoad:
		path, _ = context.temporaries.Get(v.Object.Identifier.Id)
		if path == nil {
			path = &ReactiveScopeDependency{
				Identifier: v.Object.Identifier,
				Reactive:   v.Object.Reactive,
				Path:       DependencyPath{},
				Loc:        v.Loc,
			}
		}
	case *Destructure:
		path, _ = context.temporaries.Get(v.Value.Identifier.Id)
	case *ComputedLoad:
		path, _ = context.temporaries.Get(v.Object.Identifier.Id)
	}
	if path == nil {
		return nil
	}
	return context.registry.getOrCreateProperty(path)
}

func isImmutableAtInstr(identifier *Identifier, instr InstructionId, context *collectHoistablePropertyLoadsContext) bool {
	if context.nestedFnImmutableContext != nil {
		// Instruction ids of inner and outer functions are numbered
		// separately and cannot be compared.
		return context.nestedFnImmutableContext.Has(identifier.Id)
	}
	// This runs after BuildReactiveScopeTerminalsHIR, so the mutable ranges
	// of identifiers do not match the current instruction ids. The ranges
	// of their scopes stand in for them, which overestimates: scope ranges
	// are merged and aligned to blocks, and passes such as
	// MemoizeFbtAndMacroOperandsInSameScope give scopes to values that are
	// not mutable.
	mutableAtInstr := identifier.MutableRange.End > identifier.MutableRange.Start+1 &&
		identifier.Scope != nil &&
		InRange(instr, identifier.Scope.Range)
	return !mutableAtInstr || context.knownImmutableIdentifiers.Has(identifier.Id)
}

func collectNonNullsInBlocks(fn *HIRFunction, context *collectHoistablePropertyLoadsContext) *JSMap[BlockId, *BlockInfo] {
	// Known non-null objects, such as the props of a component, can be read
	// safely from any block.
	knownNonNullIdentifiers := NewJSSet[*PropertyPathNode]()
	if fn.FnType == ReactFunctionComponent && len(fn.Params) > 0 {
		if param, ok := fn.Params[0].(*Place); ok {
			knownNonNullIdentifiers.Add(context.registry.getOrCreateIdentifier(param.Identifier, true, param.Loc))
		}
	}
	nodes := NewJSMap[BlockId, *BlockInfo]()
	for _, block := range fn.Body.Blocks.All() {
		assumedNonNullObjects := knownNonNullIdentifiers.Clone()

		if maybeOptionalChain, ok := context.hoistableFromOptionals.Get(block.Id); ok {
			assumedNonNullObjects.Add(context.registry.getOrCreateProperty(maybeOptionalChain))
		}
		for _, instr := range block.Instructions {
			maybeNonNull := getMaybeNonNullInInstruction(instr.Value, context)
			if maybeNonNull != nil && isImmutableAtInstr(maybeNonNull.FullPath.Identifier, instr.Id, context) {
				assumedNonNullObjects.Add(maybeNonNull)
			}
			switch value := instr.Value.(type) {
			case *FunctionExpression:
				innerFn := value.LoweredFunc
				if context.assumedInvokedFns.Has(innerFn) {
					innerContext := *context
					if innerContext.nestedFnImmutableContext == nil {
						immutable := NewJSSet[IdentifierId]()
						for _, place := range innerFn.Func.Context {
							if isImmutableAtInstr(place.Identifier, instr.Id, context) {
								immutable.Add(place.Identifier.Id)
							}
						}
						innerContext.nestedFnImmutableContext = immutable
					}
					innerHoistableMap := collectHoistablePropertyLoadsImpl(innerFn.Func, &innerContext)
					innerHoistables := AssertNonNull(innerHoistableMap.Get(innerFn.Func.Body.Entry))
					for entry := range innerHoistables.AssumedNonNullObjects.All() {
						assumedNonNullObjects.Add(entry)
					}
				}
			case *StartMemoize:
				if !fn.Env.Config.EnablePreserveExistingMemoizationGuarantees || value.Deps == nil {
					break
				}
				for _, dep := range value.Deps {
					if dep.Root.Kind != "NamedLocal" {
						continue
					}
					if !isImmutableAtInstr(dep.Root.Value.Identifier, instr.Id, context) {
						continue
					}
					for i := range dep.Path {
						if dep.Path[i].Optional {
							break
						}
						depNode := context.registry.getOrCreateProperty(&ReactiveScopeDependency{
							Identifier: dep.Root.Value.Identifier,
							Path:       dep.Path[:i:i],
							Reactive:   dep.Root.Value.Reactive,
							Loc:        dep.Loc,
						})
						assumedNonNullObjects.Add(depNode)
					}
				}
			}
		}

		nodes.Set(block.Id, &BlockInfo{Block: block, AssumedNonNullObjects: assumedNonNullObjects})
	}
	return nodes
}

type nonNullTraversalState string

const (
	nonNullTraversalActive nonNullTraversalState = "active"
	nonNullTraversalDone   nonNullTraversalState = "done"
)

func propagateNonNull(fn *HIRFunction, nodes *JSMap[BlockId, *BlockInfo], registry *propertyPathRegistry) {
	blockSuccessors := NewJSMap[BlockId, *JSSet[BlockId]]()
	terminalPreds := NewJSSet[BlockId]()

	for blockId, block := range fn.Body.Blocks.All() {
		for pred := range block.Preds.All() {
			GetOrInsertWith(blockSuccessors, pred, func() *JSSet[BlockId] { return NewJSSet[BlockId]() }).Add(blockId)
		}
		switch block.Terminal.(type) {
		case *ThrowTerminal, *ReturnTerminal:
			terminalPreds.Add(blockId)
		}
	}

	// In the control flow graph, the identifiers that a block can assume
	// to be non-null are X = Union(Intersect(X_neighbors), X).
	var recursivelyPropagateNonNull func(nodeId BlockId, direction string, traversalState *JSMap[BlockId, nonNullTraversalState]) bool
	recursivelyPropagateNonNull = func(nodeId BlockId, direction string, traversalState *JSMap[BlockId, nonNullTraversalState]) bool {
		// Nodes that are done or active are not visited again; a back edge
		// leads to them.
		if traversalState.Has(nodeId) {
			return false
		}
		traversalState.Set(nodeId, nonNullTraversalActive)

		node, ok := nodes.Get(nodeId)
		if !ok {
			Invariant(false, InvariantOptions{
				Reason: "Bad node " + strconv.Itoa(int(nodeId)) + ", kind: " + direction,
				Loc:    GeneratedSource,
			})
		}
		var neighbors []BlockId
		if direction == "backward" {
			if successors, ok := blockSuccessors.Get(nodeId); ok {
				neighbors = successors.Values()
			}
		} else {
			neighbors = node.Block.Preds.Values()
		}

		changed := false
		for _, pred := range neighbors {
			if !traversalState.Has(pred) {
				neighborChanged := recursivelyPropagateNonNull(pred, direction, traversalState)
				changed = changed || neighborChanged
			}
		}
		// A neighbor can only be active if it is part of a cycle through
		// this node (a self loop or a longer one), and active neighbors are
		// left out of the intersection. A neighbor that is not active and
		// has no result yet, because of a back edge, cannot be left out.
		var neighborSets []*JSSet[*PropertyPathNode]
		for _, n := range neighbors {
			if state, _ := traversalState.Get(n); state == nonNullTraversalDone {
				neighborSets = append(neighborSets, AssertNonNull(nodes.Get(n)).AssumedNonNullObjects)
			}
		}
		neighborAccesses := SetIntersect(neighborSets)

		prevObjects := AssertNonNull(nodes.Get(nodeId)).AssumedNonNullObjects
		mergedObjects := SetUnion(prevObjects, neighborAccesses)
		reduceMaybeOptionalChains(mergedObjects, registry)

		AssertNonNull(nodes.Get(nodeId)).AssumedNonNullObjects = mergedObjects
		traversalState.Set(nodeId, nonNullTraversalDone)
		// Comparing the sizes of the sets is not enough, since
		// reduceMaybeOptionalChains may replace optional loads with
		// unconditional ones, which can change the blocks downstream and
		// along back edges.
		changed = changed || !SetEqual(prevObjects, mergedObjects)
		return changed
	}
	traversalState := NewJSMap[BlockId, nonNullTraversalState]()
	reversedBlocks := fn.Body.Blocks.Keys()
	for i, j := 0, len(reversedBlocks)-1; i < j; i, j = i+1, j-1 {
		reversedBlocks[i], reversedBlocks[j] = reversedBlocks[j], reversedBlocks[i]
	}

	i := 0
	for {
		Invariant(i < 100, InvariantOptions{
			Reason: "[CollectHoistablePropertyLoads] fixed point iteration did not terminate after 100 loops",
			Loc:    GeneratedSource,
		})
		i++

		changed := false
		for _, blockId := range fn.Body.Blocks.Keys() {
			forwardChanged := recursivelyPropagateNonNull(blockId, "forward", traversalState)
			changed = changed || forwardChanged
		}
		traversalState.Clear()
		for _, blockId := range reversedBlocks {
			backwardChanged := recursivelyPropagateNonNull(blockId, "backward", traversalState)
			changed = changed || backwardChanged
		}
		traversalState.Clear()
		if !changed {
			break
		}
	}
}

// AssertNonNull returns value, or raises an invariant when ok is false
// (upstream's value is null or undefined), as when a map has no entry.
func AssertNonNull[T any](value T, ok bool) T {
	Invariant(ok, InvariantOptions{
		Reason: "Unexpected null",
		Loc:    GeneratedSource,
	})
	return value
}

// reduceMaybeOptionalChains dedupes optional chains that differ only in
// . and ?. for the same properties: if unconditional reads from <base> are
// hoistable, every <base>?.PROPERTY subpath becomes <base>.PROPERTY.
func reduceMaybeOptionalChains(nodes *JSSet[*PropertyPathNode], registry *propertyPathRegistry) {
	optionalChainNodes := SetFilter(nodes, func(n *PropertyPathNode) bool { return n.HasOptional })
	if optionalChainNodes.Len() == 0 {
		return
	}
	for {
		changed := false
		for original := range optionalChainNodes.All() {
			origPath := original.FullPath.Path
			currNode := registry.getOrCreateIdentifier(original.FullPath.Identifier, original.FullPath.Reactive, original.FullPath.Loc)
			for _, entry := range origPath {
				// A load from a base known to be non-null is not optional.
				nextEntry := entry
				if entry.Optional && nodes.Has(currNode) {
					nextEntry = DependencyPathEntry{Property: entry.Property, Optional: false, Loc: entry.Loc}
				}
				currNode = getOrCreatePropertyEntry(currNode, nextEntry)
			}
			if currNode != original {
				changed = true
				optionalChainNodes.Delete(original)
				optionalChainNodes.Add(currNode)
				nodes.Delete(original)
				nodes.Add(currNode)
			}
		}
		if !changed {
			break
		}
	}
}

// assumedInvokedTemporary is a function expression that an identifier
// holds, and the functions it may call.
type assumedInvokedTemporary struct {
	fn        *LoweredFunction
	mayInvoke *JSSet[*LoweredFunction]
}

// getAssumedInvokedFunctions returns the function expressions that are
// assumed to be called: called directly, passed to a hook, passed to JSX or
// returned, and those that such a function may call. temporaries is shared
// with the calls for inner functions; nil starts a new map.
func getAssumedInvokedFunctions(fn *HIRFunction, temporaries *JSMap[IdentifierId, *assumedInvokedTemporary]) *JSSet[*LoweredFunction] {
	if temporaries == nil {
		temporaries = NewJSMap[IdentifierId, *assumedInvokedTemporary]()
	}
	hoistableFunctions := NewJSSet[*LoweredFunction]()
	// Step 1: map identifiers to function expressions, conservatively:
	// only function expressions, which can have guaranteed SSA; object
	// methods and properties cannot.
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *FunctionExpression:
				temporaries.Set(instr.Lvalue.Identifier.Id, &assumedInvokedTemporary{
					fn:        value.LoweredFunc,
					mayInvoke: NewJSSet[*LoweredFunction](),
				})
			case *StoreLocal:
				if maybeLoweredFunc, ok := temporaries.Get(value.Value.Identifier.Id); ok {
					temporaries.Set(value.Lvalue.Place.Identifier.Id, maybeLoweredFunc)
				}
			case *LoadLocal:
				if maybeLoweredFunc, ok := temporaries.Get(value.Place.Identifier.Id); ok {
					temporaries.Set(instr.Lvalue.Identifier.Id, maybeLoweredFunc)
				}
			}
		}
	}
	// Step 2: a forward pass over the calls. It does not count indirect
	// references through containers, such as return {cb: () => {...}}.
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *CallExpression:
				callee := value.Callee
				maybeHook := GetHookKind(fn.Env, callee.Identifier)
				if maybeLoweredFunc, ok := temporaries.Get(callee.Identifier.Id); ok {
					// A direct call.
					hoistableFunctions.Add(maybeLoweredFunc.fn)
				} else if maybeHook != "" {
					// The arguments of every hook are assumed safe to call.
					for _, arg := range value.Args {
						if place, ok := arg.(*Place); ok {
							if maybeLoweredFunc, ok := temporaries.Get(place.Identifier.Id); ok {
								hoistableFunctions.Add(maybeLoweredFunc.fn)
							}
						}
					}
				}
			case *JsxExpression:
				// JSX attributes and children are assumed safe to call.
				for _, attr := range value.Props {
					if attr.Kind == "JsxSpreadAttribute" {
						continue
					}
					if maybeLoweredFunc, ok := temporaries.Get(attr.Place.Identifier.Id); ok {
						hoistableFunctions.Add(maybeLoweredFunc.fn)
					}
				}
				for _, child := range value.Children {
					if maybeLoweredFunc, ok := temporaries.Get(child.Identifier.Id); ok {
						hoistableFunctions.Add(maybeLoweredFunc.fn)
					}
				}
			case *FunctionExpression:
				// Function expressions may call or pass to React functions
				// declared before them. If lambda A calls lambda B, B is
				// assumed safe to call if A is, even if A calls B
				// conditionally.
				lambdasCalled := getAssumedInvokedFunctions(value.LoweredFunc.Func, temporaries)
				if maybeLoweredFunc, ok := temporaries.Get(instr.Lvalue.Identifier.Id); ok {
					for called := range lambdasCalled.All() {
						maybeLoweredFunc.mayInvoke.Add(called)
					}
				}
			}
		}
		if ret, ok := block.Terminal.(*ReturnTerminal); ok && ret.Value != nil {
			// Functions that are returned directly are assumed safe to call.
			if maybeLoweredFunc, ok := temporaries.Get(ret.Value.Identifier.Id); ok {
				hoistableFunctions.Add(maybeLoweredFunc.fn)
			}
		}
	}

	for _, temporary := range temporaries.All() {
		if hoistableFunctions.Has(temporary.fn) {
			for called := range temporary.mayInvoke.All() {
				hoistableFunctions.Add(called)
			}
		}
	}
	return hoistableFunctions
}
