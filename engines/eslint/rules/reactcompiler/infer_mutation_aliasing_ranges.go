package reactcompiler

// This file is Inference/InferMutationAliasingRanges.ts.

// InferMutationAliasingRanges builds a graph of the values of the function
// from the effects that InferMutationAliasingEffects stored, with each
// alias and capture edge ordered by when it occurs, and then walks each
// mutation through the graph to find:
//
//   - the mutable range of every identifier;
//   - the effects of the function that are visible outside it: mutations
//     of parameters and context variables, aliasing between them and the
//     return value, and side effects (returned);
//   - the legacy Effect of each place.
//
// A function that may be called, or that a Render effect reaches, is
// checked for mutations of globals and impure calls. For example the
// function expression `(x) => { x.y = true }` gets the effect `Mutate x`.
//
// The returned effects come from simulating a conditional transitive
// mutation of each parameter, context variable and the return value, and
// recording a Capture for every other one that it reaches. The return
// value may alias (or be assigned) a parameter or context variable rather
// than capture it, so it gets an Alias.
func InferMutationAliasingRanges(fn *HIRFunction, isFunctionExpression bool) []AliasingEffect {
	functionEffects := []AliasingEffect{}

	// Part 1: the mutable ranges. Edges and mutations are ordered; the
	// mutations are walked only after every block has been visited and the
	// phis connected, so that a mutation of x reaches both the values that
	// flowed into x and those that x flowed into. A phi is ordered at the
	// place of the phi node.
	state := newAliasingState()
	type pendingPhiOperand struct {
		from, into *Place
		index      int
	}
	pendingPhis := NewJSMap[BlockId, []pendingPhiOperand]()
	type mutation struct {
		index      int
		id         InstructionId
		transitive bool
		kind       mutationKind
		place      *Place
		reason     *MutationReason
	}
	var mutations []mutation
	type render struct {
		index int
		place *Place
	}
	var renders []render

	index := 0
	next := func() int {
		i := index
		index++
		return i
	}

	shouldRecordErrors := !isFunctionExpression && fn.Env.EnableValidations()

	for _, param := range functionPlaces(fn.Params, fn.Context, fn.Returns) {
		state.create(param, aliasingNodeValue{kind: "Object"})
	}
	seenBlocks := NewJSSet[BlockId]()
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			state.create(phi.Place, aliasingNodeValue{kind: "Phi"})
			for pred, operand := range phi.Operands.All() {
				if !seenBlocks.Has(pred) {
					blockPhis := GetOrInsertWith(pendingPhis, pred, func() []pendingPhiOperand { return nil })
					pendingPhis.Set(pred, append(blockPhis, pendingPhiOperand{from: operand, into: phi.Place, index: next()}))
				} else {
					state.assign(next(), operand, phi.Place)
				}
			}
		}
		seenBlocks.Add(block.Id)

		for _, instr := range block.Instructions {
			for _, effect := range instr.Effects {
				switch e := effect.(type) {
				case *CreateEffect:
					state.create(e.Into, aliasingNodeValue{kind: "Object"})
				case *CreateFunctionEffect:
					state.create(e.Into, aliasingNodeValue{kind: "Function", function: loweredFuncOf(e.Function)})
				case *CreateFromEffect:
					state.createFrom(next(), e.From, e.Into)
				case *AssignEffect:
					// InferMutationAliasingEffects gives some Assign effects
					// where Alias is meant, which initialize a value again;
					// the result is correct, so this is not an invariant.
					if _, ok := state.nodes[e.Into.Identifier]; !ok {
						state.create(e.Into, aliasingNodeValue{kind: "Object"})
					}
					state.assign(next(), e.From, e.Into)
				case *AliasEffect:
					state.assign(next(), e.From, e.Into)
				case *MaybeAliasEffect:
					state.maybeAlias(next(), e.From, e.Into)
				case *CaptureEffect:
					state.capture(next(), e.From, e.Into)
				case *MutateTransitiveEffect:
					mutations = append(mutations, mutation{index: next(), id: instr.Id, transitive: true, kind: mutationKindDefinite, place: e.Value})
				case *MutateTransitiveConditionallyEffect:
					mutations = append(mutations, mutation{index: next(), id: instr.Id, transitive: true, kind: mutationKindConditional, place: e.Value})
				case *MutateEffect:
					mutations = append(mutations, mutation{index: next(), id: instr.Id, transitive: false, kind: mutationKindDefinite, reason: e.Reason, place: e.Value})
				case *MutateConditionallyEffect:
					mutations = append(mutations, mutation{index: next(), id: instr.Id, transitive: false, kind: mutationKindConditional, place: e.Value})
				case *MutateFrozenEffect:
					if shouldRecordErrors {
						fn.Env.RecordError(e.Error)
					}
					functionEffects = append(functionEffects, effect)
				case *MutateGlobalEffect:
					if shouldRecordErrors {
						fn.Env.RecordError(e.Error)
					}
					functionEffects = append(functionEffects, effect)
				case *ImpureEffect:
					if shouldRecordErrors {
						fn.Env.RecordError(e.Error)
					}
					functionEffects = append(functionEffects, effect)
				case *RenderEffect:
					renders = append(renders, render{index: next(), place: e.Place})
					functionEffects = append(functionEffects, effect)
				}
			}
		}
		if blockPhis, ok := pendingPhis.Get(block.Id); ok {
			for _, p := range blockPhis {
				state.assign(p.index, p.from, p.into)
			}
		}
		if ret, ok := block.Terminal.(*ReturnTerminal); ok {
			state.assign(next(), ret.Value, fn.Returns)
		}

		var terminalEffects []AliasingEffect
		switch t := block.Terminal.(type) {
		case *MaybeThrowTerminal:
			terminalEffects = t.Effects
		case *ReturnTerminal:
			terminalEffects = t.Effects
		}
		for _, effect := range terminalEffects {
			if alias, ok := effect.(*AliasEffect); ok {
				state.assign(next(), alias.From, alias.Into)
			} else {
				_, isFreeze := effect.(*FreezeEffect)
				Invariant(isFreeze, InvariantOptions{
					Reason: "Unexpected '" + effect.AliasingEffectKind() + "' effect for MaybeThrow terminal",
					Loc:    block.Terminal.GetLoc(),
				})
			}
		}
	}

	var errorEnv *Environment
	if shouldRecordErrors {
		errorEnv = fn.Env
	}
	for _, m := range mutations {
		end := MakeInstructionId(int(m.id) + 1)
		state.mutate(m.index, m.place.Identifier, &end, m.transitive, m.kind, m.place.Loc, m.reason, errorEnv)
	}
	for _, r := range renders {
		state.render(r.index, r.place.Identifier, errorEnv)
	}
	for _, place := range functionPlaces(nil, fn.Context, nil) {
		inferContextOrParamEffects(state, place, &functionEffects)
	}
	for _, place := range functionPlaces(fn.Params, nil, nil) {
		inferContextOrParamEffects(state, place, &functionEffects)
	}

	// Part 2: the legacy effects of the operands, from the instructions'
	// effects and the mutable ranges. A mutated value gets a range that
	// starts after 0, which later passes such as
	// InferReactiveScopeVariables use to tell mutations of globals apart.
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			// These effects are not used yet.
			phi.Place.Effect = EffectStore
			isPhiMutatedAfterCreation := phi.Place.Identifier.MutableRange.End > firstInstructionIdOfBlock(block)
			for _, operand := range phi.Operands.All() {
				if isPhiMutatedAfterCreation {
					operand.Effect = EffectCapture
				} else {
					operand.Effect = EffectRead
				}
			}
			if isPhiMutatedAfterCreation && phi.Place.Identifier.MutableRange.Start == 0 {
				// What matters is that the phi's range looks mutable
				// (end > start + 1), so the start is the instruction
				// before the block rather than a precise one.
				phi.Place.Identifier.MutableRange.Start = MakeInstructionId(int(firstInstructionIdOfBlock(block)) - 1)
			}
		}
		for _, instr := range block.Instructions {
			for lvalue := range EachInstructionLValue(instr) {
				lvalue.Effect = EffectConditionallyMutate
				if lvalue.Identifier.MutableRange.Start == 0 {
					lvalue.Identifier.MutableRange.Start = instr.Id
				}
				if lvalue.Identifier.MutableRange.End == 0 {
					lvalue.Identifier.MutableRange.End = MakeInstructionId(max(int(instr.Id)+1, int(lvalue.Identifier.MutableRange.End)))
				}
			}
			for operand := range EachInstructionValueOperand(instr.Value) {
				operand.Effect = EffectRead
			}
			if instr.Effects == nil {
				continue
			}
			operandEffects := map[IdentifierId]Effect{}
			for _, effect := range instr.Effects {
				switch e := effect.(type) {
				case *AssignEffect:
					setFlowOperandEffects(operandEffects, instr.Id, e.From, e.Into)
				case *AliasEffect:
					setFlowOperandEffects(operandEffects, instr.Id, e.From, e.Into)
				case *CaptureEffect:
					setFlowOperandEffects(operandEffects, instr.Id, e.From, e.Into)
				case *CreateFromEffect:
					setFlowOperandEffects(operandEffects, instr.Id, e.From, e.Into)
				case *MaybeAliasEffect:
					setFlowOperandEffects(operandEffects, instr.Id, e.From, e.Into)
				case *CreateFunctionEffect, *CreateEffect:
				case *MutateEffect:
					operandEffects[e.Value.Identifier.Id] = EffectStore
				case *ApplyEffect:
					Invariant(false, InvariantOptions{
						Reason: "[AnalyzeFunctions] Expected Apply effects to be replaced with more precise effects",
						Loc:    e.Function.Loc,
					})
				case *MutateTransitiveEffect:
					operandEffects[e.Value.Identifier.Id] = EffectConditionallyMutate
				case *MutateConditionallyEffect:
					operandEffects[e.Value.Identifier.Id] = EffectConditionallyMutate
				case *MutateTransitiveConditionallyEffect:
					operandEffects[e.Value.Identifier.Id] = EffectConditionallyMutate
				case *FreezeEffect:
					operandEffects[e.Value.Identifier.Id] = EffectFreeze
				case *ImmutableCaptureEffect:
					// Read is the default.
				case *ImpureEffect, *RenderEffect, *MutateFrozenEffect, *MutateGlobalEffect:
				default:
					panic("Unexpected effect kind " + effect.AliasingEffectKind())
				}
			}
			for lvalue := range EachInstructionLValue(instr) {
				effect, ok := operandEffects[lvalue.Identifier.Id]
				if !ok {
					effect = EffectConditionallyMutate
				}
				lvalue.Effect = effect
			}
			for operand := range EachInstructionValueOperand(instr.Value) {
				if operand.Identifier.MutableRange.End > instr.Id && operand.Identifier.MutableRange.Start == 0 {
					operand.Identifier.MutableRange.Start = instr.Id
				}
				effect, ok := operandEffects[operand.Identifier.Id]
				if !ok {
					effect = EffectRead
				}
				operand.Effect = effect
			}

			// A hoisted function:
			//
			//	x();
			//	function x() { ... }
			//
			// becomes
			//
			//	t0 = DeclareContext HoistedFunction x
			//	t1 = LoadContext x
			//	t2 = CallExpression t1 ( )
			//	t3 = FunctionExpression ...
			//	t4 = StoreContext Function x = t3
			//
			// A function that captures mutable values already has a range
			// that reaches the StoreContext; one that does not is extended
			// to it here, so that it is memoized with the context variable
			// (codegen emits hoisted functions that way).
			if store, ok := instr.Value.(*StoreContext); ok && store.Value.Identifier.MutableRange.End <= instr.Id {
				store.Value.Identifier.MutableRange.End = MakeInstructionId(int(instr.Id) + 1)
			}
		}
		if ret, ok := block.Terminal.(*ReturnTerminal); ok {
			if isFunctionExpression {
				ret.Value.Effect = EffectRead
			} else {
				ret.Value.Effect = EffectFreeze
			}
		} else {
			for operand := range EachTerminalOperand(block.Terminal) {
				operand.Effect = EffectRead
			}
		}
	}

	// Part 3: the rest of the visible effects: the creation of the return
	// value, and the data flow between the parameters, context variables
	// and return value, found by simulating a transitive mutation of each
	// and recording a capture for every other one it reaches.
	returns := fn.Returns.Identifier
	returnKind := ValueKindMutable
	if IsPrimitiveType(returns) {
		returnKind = ValueKindPrimitive
	} else if IsJsxType(returns.Type) {
		returnKind = ValueKindFrozen
	}
	functionEffects = append(functionEffects, &CreateEffect{Into: fn.Returns, Value: returnKind, Reason: ValueReasonKnownReturnSignature})
	tracked := functionPlaces(fn.Params, fn.Context, fn.Returns)
	for _, into := range tracked {
		mutationIndex := next()
		state.mutate(mutationIndex, into.Identifier, nil, true, mutationKindConditional, into.Loc, nil, nil)
		for _, from := range tracked {
			if from.Identifier.Id == into.Identifier.Id || from.Identifier.Id == fn.Returns.Identifier.Id {
				continue
			}
			fromNode := state.nodes[from.Identifier]
			Invariant(fromNode != nil, InvariantOptions{
				Reason: "Expected a node to exist for all parameters and context variables",
				Loc:    into.Loc,
			})
			if fromNode.lastMutated == mutationIndex {
				if into.Identifier.Id == fn.Returns.Identifier.Id {
					// The return value may be any of the parameters or
					// context variables.
					functionEffects = append(functionEffects, &AliasEffect{From: from, Into: into})
				} else {
					// Parameters and context variables can only capture
					// each other.
					functionEffects = append(functionEffects, &CaptureEffect{From: from, Into: into})
				}
			}
		}
	}

	return functionEffects
}

// functionPlaces is [...params, ...context, returns] as places; returns
// may be nil.
func functionPlaces(params []Argument, context []*Place, returns *Place) []*Place {
	var places []*Place
	for _, param := range params {
		places = append(places, argumentPlace(param))
	}
	places = append(places, context...)
	if returns != nil {
		places = append(places, returns)
	}
	return places
}

// inferContextOrParamEffects adds the mutations of a parameter or context
// variable to the function's effects, at the location of the mutation, and
// marks the place as captured if it is mutated.
func inferContextOrParamEffects(state *aliasingState, place *Place, functionEffects *[]AliasingEffect) {
	node := state.nodes[place.Identifier]
	if node == nil {
		return
	}
	withLoc := func(loc *SourceLocation) *Place {
		p := CopyPlace(place)
		p.Loc = loc
		return p
	}
	mutated := false
	if node.local != nil {
		if node.local.kind == mutationKindConditional {
			mutated = true
			*functionEffects = append(*functionEffects, &MutateConditionallyEffect{Value: withLoc(node.local.loc)})
		} else if node.local.kind == mutationKindDefinite {
			mutated = true
			*functionEffects = append(*functionEffects, &MutateEffect{Value: withLoc(node.local.loc), Reason: node.mutationReason})
		}
	}
	if node.transitive != nil {
		if node.transitive.kind == mutationKindConditional {
			mutated = true
			*functionEffects = append(*functionEffects, &MutateTransitiveConditionallyEffect{Value: withLoc(node.transitive.loc)})
		} else if node.transitive.kind == mutationKindDefinite {
			mutated = true
			*functionEffects = append(*functionEffects, &MutateTransitiveEffect{Value: withLoc(node.transitive.loc)})
		}
	}
	if mutated {
		place.Effect = EffectCapture
	}
}

// setFlowOperandEffects sets the effects of the operands of a data-flow
// effect: the destination is stored, and the source is captured if the
// destination is mutated or reassigned later, read otherwise.
func setFlowOperandEffects(operandEffects map[IdentifierId]Effect, id InstructionId, from, into *Place) {
	if into.Identifier.MutableRange.End > id {
		operandEffects[from.Identifier.Id] = EffectCapture
	} else {
		operandEffects[from.Identifier.Id] = EffectRead
	}
	operandEffects[into.Identifier.Id] = EffectStore
}

// appendFunctionErrors records the side-effect errors of a function that
// is called or rendered.
func appendFunctionErrors(env *Environment, fn *HIRFunction) {
	if env == nil {
		return
	}
	for _, effect := range fn.AliasingEffects {
		switch e := effect.(type) {
		case *ImpureEffect:
			env.RecordError(e.Error)
		case *MutateFrozenEffect:
			env.RecordError(e.Error)
		case *MutateGlobalEffect:
			env.RecordError(e.Error)
		}
	}
}

// mutationKind is MutationKind: None, Conditional or Definite, ordered.
type mutationKind int

const (
	mutationKindNone mutationKind = iota
	mutationKindConditional
	mutationKindDefinite
)

type aliasingNodeValue struct {
	// kind is "Object", "Phi" or "Function".
	kind     string
	function *HIRFunction
}

type aliasingEdge struct {
	index int
	node  *Identifier
	// kind is "capture", "alias" or "maybeAlias".
	kind string
}

type aliasingMutation struct {
	kind mutationKind
	loc  *SourceLocation
}

type aliasingNode struct {
	id           *Identifier
	createdFrom  *JSMap[*Identifier, int]
	captures     *JSMap[*Identifier, int]
	aliases      *JSMap[*Identifier, int]
	maybeAliases *JSMap[*Identifier, int]
	edges        []aliasingEdge
	// transitive and local are nil for null.
	transitive     *aliasingMutation
	local          *aliasingMutation
	lastMutated    int
	mutationReason *MutationReason
	value          aliasingNodeValue
}

type aliasingState struct {
	nodes map[*Identifier]*aliasingNode
}

func newAliasingState() *aliasingState {
	return &aliasingState{nodes: map[*Identifier]*aliasingNode{}}
}

func (s *aliasingState) create(place *Place, value aliasingNodeValue) {
	s.nodes[place.Identifier] = &aliasingNode{
		id:           place.Identifier,
		createdFrom:  NewJSMap[*Identifier, int](),
		captures:     NewJSMap[*Identifier, int](),
		aliases:      NewJSMap[*Identifier, int](),
		maybeAliases: NewJSMap[*Identifier, int](),
		value:        value,
	}
}

func (s *aliasingState) createFrom(index int, from, into *Place) {
	s.create(into, aliasingNodeValue{kind: "Object"})
	fromNode := s.nodes[from.Identifier]
	toNode := s.nodes[into.Identifier]
	if fromNode == nil || toNode == nil {
		return
	}
	fromNode.edges = append(fromNode.edges, aliasingEdge{index: index, node: into.Identifier, kind: "alias"})
	if !toNode.createdFrom.Has(from.Identifier) {
		toNode.createdFrom.Set(from.Identifier, index)
	}
}

func (s *aliasingState) capture(index int, from, into *Place) {
	s.addEdge(index, from, into, "capture", func(n *aliasingNode) *JSMap[*Identifier, int] { return n.captures })
}

func (s *aliasingState) assign(index int, from, into *Place) {
	s.addEdge(index, from, into, "alias", func(n *aliasingNode) *JSMap[*Identifier, int] { return n.aliases })
}

func (s *aliasingState) maybeAlias(index int, from, into *Place) {
	s.addEdge(index, from, into, "maybeAlias", func(n *aliasingNode) *JSMap[*Identifier, int] { return n.maybeAliases })
}

func (s *aliasingState) addEdge(index int, from, into *Place, kind string, incoming func(*aliasingNode) *JSMap[*Identifier, int]) {
	fromNode := s.nodes[from.Identifier]
	toNode := s.nodes[into.Identifier]
	if fromNode == nil || toNode == nil {
		return
	}
	fromNode.edges = append(fromNode.edges, aliasingEdge{index: index, node: into.Identifier, kind: kind})
	if m := incoming(toNode); !m.Has(from.Identifier) {
		m.Set(from.Identifier, index)
	}
}

func (s *aliasingState) render(index int, start *Identifier, env *Environment) {
	seen := map[*Identifier]bool{}
	queue := []*Identifier{start}
	for len(queue) != 0 {
		current := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if seen[current] {
			continue
		}
		seen[current] = true
		node := s.nodes[current]
		if node == nil || node.transitive != nil || node.local != nil {
			continue
		}
		if node.value.kind == "Function" {
			appendFunctionErrors(env, node.value.function)
		}
		for _, m := range []*JSMap[*Identifier, int]{node.createdFrom, node.aliases, node.captures} {
			for alias, when := range m.All() {
				if when >= index {
					continue
				}
				queue = append(queue, alias)
			}
		}
	}
}

type aliasingQueueItem struct {
	place      *Identifier
	transitive bool
	// direction is "backwards" or "forwards".
	direction string
	kind      mutationKind
}

// mutate walks a mutation of start through the graph, extending the
// mutable range of each node it reaches to end (nil for a simulated
// mutation, which changes no range).
func (s *aliasingState) mutate(index int, start *Identifier, end *InstructionId, transitive bool, startKind mutationKind, loc *SourceLocation, reason *MutationReason, env *Environment) {
	seen := map[*Identifier]mutationKind{}
	queue := []aliasingQueueItem{{place: start, transitive: transitive, direction: "backwards", kind: startKind}}
	for len(queue) != 0 {
		item := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		current, transitive, direction, kind := item.place, item.transitive, item.direction, item.kind
		if previousKind, ok := seen[current]; ok && previousKind >= kind {
			continue
		}
		seen[current] = kind
		node := s.nodes[current]
		if node == nil {
			continue
		}
		if node.mutationReason == nil {
			node.mutationReason = reason
		}
		node.lastMutated = max(node.lastMutated, index)
		if end != nil {
			node.id.MutableRange.End = MakeInstructionId(max(int(node.id.MutableRange.End), int(*end)))
		}
		if node.value.kind == "Function" && node.transitive == nil && node.local == nil {
			appendFunctionErrors(env, node.value.function)
		}
		if transitive {
			if node.transitive == nil || node.transitive.kind < kind {
				node.transitive = &aliasingMutation{kind: kind, loc: loc}
			}
		} else {
			if node.local == nil || node.local.kind < kind {
				node.local = &aliasingMutation{kind: kind, loc: loc}
			}
		}
		// Every mutation reaches the forward edges: Capture a -> b or
		// Alias a -> b, and mutate(a), mutate b.
		//
		// Upstream stops at the first edge at or after the mutation
		// (break), as if the edges were sorted by index; but the edge from
		// a phi operand that comes from a later block (a loop's back edge)
		// is added at the end of that block with the phi's earlier index.
		// The port skips only the edges at or after the mutation, as the
		// loops over the other edges below do (testdata/differences.json,
		// bug edgeOrder).
		for _, edge := range node.edges {
			if edge.index >= index {
				continue
			}
			edgeKind := kind
			// A mutation through a maybeAlias edge is conditional.
			if edge.kind == "maybeAlias" {
				edgeKind = mutationKindConditional
			}
			queue = append(queue, aliasingQueueItem{place: edge.node, transitive: transitive, direction: "forwards", kind: edgeKind})
		}
		for alias, when := range node.createdFrom.All() {
			if when >= index {
				continue
			}
			queue = append(queue, aliasingQueueItem{place: alias, transitive: true, direction: "backwards", kind: kind})
		}
		if direction == "backwards" || node.value.kind != "Phi" {
			// Every mutation reaches the backward alias edges: Alias a ->
			// b and mutate(b) or mutateTransitive(b) mutate a. But a phi
			// reached forwards from one of its operands was mutated at that
			// operand, and its other operands are not affected.
			for alias, when := range node.aliases.All() {
				if when >= index {
					continue
				}
				queue = append(queue, aliasingQueueItem{place: alias, transitive: transitive, direction: "backwards", kind: kind})
			}
			// MaybeAlias is a possible data flow from an unknown function
			// call, so a mutation through it is conditional: it extends
			// the range but reports no error, since the value may not be
			// aliased.
			for alias, when := range node.maybeAliases.All() {
				if when >= index {
					continue
				}
				queue = append(queue, aliasingQueueItem{place: alias, transitive: transitive, direction: "backwards", kind: mutationKindConditional})
			}
		}
		// Only a transitive mutation reaches captures.
		if transitive {
			for capture, when := range node.captures.All() {
				if when >= index {
					continue
				}
				queue = append(queue, aliasingQueueItem{place: capture, transitive: transitive, direction: "backwards", kind: kind})
			}
		}
	}
}
