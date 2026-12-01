package reactcompiler

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"

// This file is Inference/InferMutationAliasingEffects.ts.

// InferMutationAliasingEffects infers the aliasing and mutation effects of
// each instruction and terminal and stores them on the HIR, where
// InferMutationAliasingRanges reads them.
//
// It first computes a candidate signature for each instruction from its
// syntax and the inferred types alone (cached the first time the
// instruction is visited). It then interprets the function abstractly
// until a fixed point, tracking the kind of each value (mutable,
// primitive, frozen, ...) and the values each identifier may point to;
// each candidate effect is applied to that state and may be dropped or
// rewritten: a MutateConditionally of a value that is not mutable is
// dropped, a Mutate of a frozen value becomes a MutateFrozen error, and so
// on.
func InferMutationAliasingEffects(fn *HIRFunction, isFunctionExpression bool) {
	initialState := newInferenceState(fn.Env, isFunctionExpression)

	// The last (merged) incoming state processed for each block.
	statesByBlock := map[BlockId]*inferenceState{}

	for _, ref := range fn.Context {
		value := &ObjectExpression{Properties: []ObjectPropertyOrSpread{}, Loc: ref.Loc}
		initialState.initialize(value, newAliasingAbstractValue(ValueKindContext, ValueReasonOther))
		initialState.define(ref, value)
	}

	var paramKind *aliasingAbstractValue
	if isFunctionExpression {
		paramKind = newAliasingAbstractValue(ValueKindMutable, ValueReasonOther)
	} else {
		paramKind = newAliasingAbstractValue(ValueKindFrozen, ValueReasonReactiveFunctionArgument)
	}

	if fn.FnType == ReactFunctionComponent {
		Invariant(len(fn.Params) <= 2, InvariantOptions{
			Reason: "Expected React component to have not more than two parameters: one for props and for ref",
			Loc:    fn.Loc,
		})
		if len(fn.Params) > 0 {
			inferParam(fn.Params[0], initialState, paramKind)
		}
		if len(fn.Params) > 1 {
			place := argumentPlace(fn.Params[1])
			value := &ObjectExpression{Properties: []ObjectPropertyOrSpread{}, Loc: place.Loc}
			initialState.initialize(value, newAliasingAbstractValue(ValueKindMutable, ValueReasonOther))
			initialState.define(place, value)
		}
	} else {
		for _, param := range fn.Params {
			inferParam(param, initialState, paramKind)
		}
	}

	// Several predecessors may be visited before a successor, so the
	// incoming states of each successor are merged as they are queued.
	queuedStates := NewJSMap[BlockId, *inferenceState]()
	queue := func(blockId BlockId, state *inferenceState) {
		if queuedState, ok := queuedStates.Get(blockId); ok {
			if merged := queuedState.merge(state); merged != nil {
				state = merged
			} else {
				state = queuedState
			}
			queuedStates.Set(blockId, state)
		} else {
			// The first state queued for the block: queue it if it changes
			// the state last processed for the block.
			nextState := state
			if prevState, ok := statesByBlock[blockId]; ok {
				nextState = prevState.merge(state)
			}
			if nextState != nil {
				queuedStates.Set(blockId, nextState)
			}
		}
	}
	queue(fn.Body.Entry, initialState)

	hoistedContextDeclarations := findHoistedContextDeclarations(fn)

	context := &inferenceContext{
		internedEffects:             map[string]AliasingEffect{},
		instructionSignatureCache:   map[*Instruction][]AliasingEffect{},
		effectInstructionValueCache: map[AliasingEffect]InstructionValue{},
		applySignatureCache:         map[*AliasingSignature]map[AliasingEffect]appliedSignature{},
		catchHandlers:               map[BlockId]*Place{},
		functionSignatureCache:      map[*FunctionExpression]*AliasingSignature{},
		isFunctionExpression:        isFunctionExpression,
		fn:                          fn,
		hoistedContextDeclarations:  hoistedContextDeclarations,
		nonMutatingSpreads:          findNonMutatedDestructureSpreads(fn),
	}

	iterationCount := 0
	for queuedStates.Len() != 0 {
		iterationCount++
		if iterationCount > 100 {
			Invariant(false, InvariantOptions{
				Reason:      "[InferMutationAliasingEffects] Potential infinite loop",
				Description: Str("A value, temporary place, or effect was not cached properly"),
				Loc:         fn.Loc,
			})
		}
		for blockId, block := range fn.Body.Blocks.All() {
			incomingState, ok := queuedStates.Get(blockId)
			queuedStates.Delete(blockId)
			if !ok {
				continue
			}

			statesByBlock[blockId] = incomingState
			state := incomingState.clone()
			inferBlock(context, state, block)

			for _, nextBlockId := range EachTerminalSuccessor(block.Terminal) {
				queue(nextBlockId, state)
			}
		}
	}
}

// findHoistedContextDeclarations maps the declaration of each hoisted
// context variable to its first use before the declaration, or nil.
func findHoistedContextDeclarations(fn *HIRFunction) map[DeclarationId]*Place {
	hoisted := map[DeclarationId]*Place{}
	visit := func(place *Place) {
		if first, ok := hoisted[place.Identifier.DeclarationId]; ok && first == nil {
			hoisted[place.Identifier.DeclarationId] = place
		}
	}
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			if declare, ok := instr.Value.(*DeclareContext); ok {
				kind := declare.Lvalue.Kind
				if kind == InstructionKindHoistedConst || kind == InstructionKindHoistedFunction || kind == InstructionKindHoistedLet {
					hoisted[declare.Lvalue.Place.Identifier.DeclarationId] = nil
				}
			} else {
				for operand := range EachInstructionValueOperand(instr.Value) {
					visit(operand)
				}
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			visit(operand)
		}
	}
	return hoisted
}

// appliedSignature is a cached result of computeEffectsForSignature; ok is
// false for null.
type appliedSignature struct {
	effects []AliasingEffect
	ok      bool
}

type inferenceContext struct {
	internedEffects             map[string]AliasingEffect
	instructionSignatureCache   map[*Instruction][]AliasingEffect
	effectInstructionValueCache map[AliasingEffect]InstructionValue
	applySignatureCache         map[*AliasingSignature]map[AliasingEffect]appliedSignature
	catchHandlers               map[BlockId]*Place
	functionSignatureCache      map[*FunctionExpression]*AliasingSignature
	isFunctionExpression        bool
	fn                          *HIRFunction
	hoistedContextDeclarations  map[DeclarationId]*Place
	nonMutatingSpreads          map[IdentifierId]bool
}

func (c *inferenceContext) cacheApplySignature(signature *AliasingSignature, effect AliasingEffect, f func() ([]AliasingEffect, bool)) ([]AliasingEffect, bool) {
	inner, ok := c.applySignatureCache[signature]
	if !ok {
		inner = map[AliasingEffect]appliedSignature{}
		c.applySignatureCache[signature] = inner
	}
	if cached, ok := inner[effect]; ok {
		return cached.effects, cached.ok
	}
	effects, ok := f()
	inner[effect] = appliedSignature{effects: effects, ok: ok}
	return effects, ok
}

// internEffect returns the first effect seen with the same hash, so that
// the caches keyed by effects find the effects of earlier iterations.
func (c *inferenceContext) internEffect(effect AliasingEffect) AliasingEffect {
	hash := HashEffect(effect)
	interned, ok := c.internedEffects[hash]
	if !ok {
		c.internedEffects[hash] = effect
		interned = effect
	}
	return interned
}

// findNonMutatedDestructureSpreads finds the objects created by a spread
// in an object pattern (`const {x, ...spread} = ...`) whose value is known
// frozen and that cannot be mutated directly; such an object can be
// treated as frozen. The main case is spreading props:
//
//	function Component({prop, ...otherProps}) {
//	  const transformedProp = transform(prop, otherProps.foo);
//	  return <Foo {...otherProps} prop={transformedProp} />;
//	}
//
// otherProps cannot be mutated, so otherProps.foo reads a value that must
// be frozen and can be treated as frozen too.
func findNonMutatedDestructureSpreads(fn *HIRFunction) map[IdentifierId]bool {
	knownFrozen := map[IdentifierId]bool{}
	if fn.FnType == ReactFunctionComponent {
		if len(fn.Params) > 0 {
			if props, ok := fn.Params[0].(*Place); ok {
				knownFrozen[props.Identifier.Id] = true
			}
		}
	} else {
		for _, param := range fn.Params {
			if p, ok := param.(*Place); ok {
				knownFrozen[p.Identifier.Id] = true
			}
		}
	}

	// Maps temporaries to the identifiers of spread objects.
	candidateNonMutatingSpreads := map[IdentifierId]IdentifierId{}
	removeOperandSpreads := func(value InstructionValue) {
		if len(candidateNonMutatingSpreads) != 0 {
			// Any other reference to the spread object may mutate it.
			for operand := range EachInstructionValueOperand(value) {
				if spread, ok := candidateNonMutatingSpreads[operand.Identifier.Id]; ok {
					delete(candidateNonMutatingSpreads, spread)
				}
			}
		}
	}
	for _, block := range fn.Body.Blocks.All() {
		if len(candidateNonMutatingSpreads) != 0 {
			for phi := range block.Phis.All() {
				for _, operand := range phi.Operands.All() {
					if spread, ok := candidateNonMutatingSpreads[operand.Identifier.Id]; ok {
						delete(candidateNonMutatingSpreads, spread)
					}
				}
			}
		}
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *Destructure:
				pattern, isObject := value.Lvalue.Pattern.(*ObjectPattern)
				if !knownFrozen[value.Value.Identifier.Id] ||
					!(value.Lvalue.Kind == InstructionKindLet || value.Lvalue.Kind == InstructionKindConst) ||
					!isObject {
					continue
				}
				for _, item := range pattern.Properties {
					spread, ok := item.(*SpreadPattern)
					if !ok {
						continue
					}
					candidateNonMutatingSpreads[spread.Place.Identifier.Id] = spread.Place.Identifier.Id
				}
			case *LoadLocal:
				if spread, ok := candidateNonMutatingSpreads[value.Place.Identifier.Id]; ok {
					candidateNonMutatingSpreads[lvalue.Identifier.Id] = spread
				}
			case *StoreLocal:
				if spread, ok := candidateNonMutatingSpreads[value.Value.Identifier.Id]; ok {
					candidateNonMutatingSpreads[lvalue.Identifier.Id] = spread
					candidateNonMutatingSpreads[value.Lvalue.Place.Identifier.Id] = spread
				}
			case *JsxFragment, *JsxExpression:
				// Passing a spread object to JSX cannot mutate it.
			case *PropertyLoad:
				// The properties are frozen, since the original value was.
			case *CallExpression:
				findNonMutatedSpreadsOfCall(fn.Env, value.Callee, value, lvalue, knownFrozen, removeOperandSpreads)
			case *MethodCall:
				findNonMutatedSpreadsOfCall(fn.Env, value.Property, value, lvalue, knownFrozen, removeOperandSpreads)
			default:
				removeOperandSpreads(value)
			}
		}
	}

	nonMutatingSpreads := map[IdentifierId]bool{}
	for key, value := range candidateNonMutatingSpreads {
		if key == value {
			nonMutatingSpreads[key] = true
		}
	}
	return nonMutatingSpreads
}

func findNonMutatedSpreadsOfCall(env *Environment, callee *Place, value InstructionValue, lvalue *Place, knownFrozen map[IdentifierId]bool, removeOperandSpreads func(InstructionValue)) {
	if GetHookKind(env, callee.Identifier) != "" {
		// A hook's arguments are frozen, and so is its result unless it is
		// a ref.
		if !IsRefOrRefValue(lvalue.Identifier) {
			knownFrozen[lvalue.Identifier.Id] = true
		}
	} else {
		// Other calls may mutate their operands.
		removeOperandSpreads(value)
	}
}

func inferParam(param Argument, initialState *inferenceState, paramKind *aliasingAbstractValue) {
	place := argumentPlace(param)
	value := &Primitive{Loc: place.Loc, Value: babel.Undefined}
	initialState.initialize(value, paramKind)
	initialState.define(place, value)
}

func inferBlock(context *inferenceContext, state *inferenceState, block *BasicBlock) {
	for phi := range block.Phis.All() {
		state.inferPhi(phi)
	}

	for _, instr := range block.Instructions {
		instructionSignature, ok := context.instructionSignatureCache[instr]
		if !ok {
			instructionSignature = computeSignatureForInstruction(context, state.env, instr)
			context.instructionSignatureCache[instr] = instructionSignature
		}
		instr.Effects = applySignature(context, state, instructionSignature, instr)
	}
	switch terminal := block.Terminal.(type) {
	case *TryTerminal:
		if terminal.HandlerBinding != nil {
			context.catchHandlers[terminal.Handler] = terminal.HandlerBinding
		}
	case *MaybeThrowTerminal:
		if terminal.Handler == nil {
			break
		}
		handlerParam, ok := context.catchHandlers[*terminal.Handler]
		if !ok {
			break
		}
		Invariant(state.kind(handlerParam) != nil, InvariantOptions{
			Reason: "Expected catch binding to be initialized with a DeclareLocal Catch instruction",
			Loc:    terminal.Loc,
		})
		var effects []AliasingEffect
		for _, instr := range block.Instructions {
			switch instr.Value.(type) {
			case *CallExpression, *MethodCall:
				// Many instructions can throw, but only a call can throw
				// its result as the error (`c = a.b` throws an error that
				// the runtime makes; `throwsInput(x)` can throw x).
				state.appendAlias(handlerParam, instr.Lvalue)
				kind := state.kind(instr.Lvalue).Kind
				if kind == ValueKindMutable || kind == ValueKindContext {
					effects = append(effects, context.internEffect(&AliasEffect{From: instr.Lvalue, Into: handlerParam}))
				}
			}
		}
		terminal.Effects = effects
	case *ReturnTerminal:
		if !context.isFunctionExpression {
			terminal.Effects = []AliasingEffect{context.internEffect(&FreezeEffect{Value: terminal.Value, Reason: ValueReasonJsxCaptured})}
		}
	}
}

// applySignature applies the instruction's candidate effects to the state
// and returns the effects that occur given the inferred kinds of the
// values (nil for none): a conditional mutation of a value that is not
// mutable is dropped, a mutation of a frozen value becomes an error, and
// so on.
func applySignature(context *inferenceContext, state *inferenceState, signature []AliasingEffect, instruction *Instruction) []AliasingEffect {
	var effects []AliasingEffect
	// A function expression is checked at once for mutations of values
	// that are known frozen.
	var lowered *HIRFunction
	switch value := instruction.Value.(type) {
	case *FunctionExpression:
		lowered = value.LoweredFunc.Func
	case *ObjectMethod:
		lowered = value.LoweredFunc.Func
	}
	if lowered != nil {
		contextIds := map[IdentifierId]bool{}
		for _, p := range lowered.Context {
			contextIds[p.Identifier.Id] = true
		}
		for _, effect := range lowered.AliasingEffects {
			var place *Place
			var reason *MutationReason
			switch e := effect.(type) {
			case *MutateEffect:
				place, reason = e.Value, e.Reason
			case *MutateTransitiveEffect:
				place = e.Value
			default:
				continue
			}
			if !contextIds[place.Identifier.Id] {
				continue
			}
			value := state.kind(place)
			if value.Kind == ValueKindFrozen {
				effects = append(effects, &MutateFrozenEffect{Place: place, Error: cannotBeModifiedDiagnostic(value, place, reason)})
			}
		}
	}

	// The identifiers initialized by this instruction so far.
	initialized := map[IdentifierId]bool{}

	for _, effect := range signature {
		applyEffect(context, state, effect, initialized, &effects)
	}
	if !(state.isDefined(instruction.Lvalue) && state.kind(instruction.Lvalue) != nil) {
		Invariant(false, InvariantOptions{Reason: "Expected instruction lvalue to be initialized", Loc: instruction.Loc})
	}
	if len(effects) == 0 {
		return nil
	}
	return effects
}

// cannotBeModifiedDiagnostic is the Immutability error for a mutation of
// a frozen or global value, with a hint about refs for an assignment to
// `.current`.
func cannotBeModifiedDiagnostic(value *aliasingAbstractValue, place *Place, reason *MutationReason) *CompilerDiagnostic {
	variable := "value"
	if place.Identifier.Name != nil && place.Identifier.Name.Kind == "named" {
		variable = "`" + place.Identifier.Name.Value + "`"
	}
	diagnostic := NewCompilerDiagnostic(CompilerDiagnosticOptions{
		Category:    ErrorCategoryImmutability,
		Reason:      "This value cannot be modified",
		Description: Str(getWriteErrorReason(value)),
	}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: place.Loc, Message: Str(variable + " cannot be modified")})
	if reason != nil && reason.Kind == "AssignCurrentProperty" {
		diagnostic.WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailHint,
			Message: Str("Hint: If this value is a Ref (value returned by `useRef()`), rename the variable to end in \"Ref\"."),
		})
	}
	return diagnostic
}

func reinitializedInvariant(initialized map[IdentifierId]bool, into *Place, effect AliasingEffect) {
	Invariant(!initialized[into.Identifier.Id], InvariantOptions{
		Reason:      "Cannot re-initialize variable within an instruction",
		Description: Str("Re-initialized " + PrintPlace(into) + " in " + PrintAliasingEffect(effect)),
		Loc:         into.Loc,
	})
	initialized[into.Identifier.Id] = true
}

// cachedEffectValue returns the abstract value that stands for the value
// an effect creates, creating it with make the first time.
func (c *inferenceContext) cachedEffectValue(effect AliasingEffect, make func() InstructionValue) InstructionValue {
	value, ok := c.effectInstructionValueCache[effect]
	if !ok {
		value = make()
		c.effectInstructionValueCache[effect] = value
	}
	return value
}

func applyEffect(context *inferenceContext, state *inferenceState, effect AliasingEffect, initialized map[IdentifierId]bool, effects *[]AliasingEffect) {
	effect = context.internEffect(effect)
	apply := func(e AliasingEffect) { applyEffect(context, state, e, initialized, effects) }
	switch e := effect.(type) {
	case *FreezeEffect:
		if state.freeze(e.Value, e.Reason) {
			*effects = append(*effects, effect)
		}
	case *CreateEffect:
		reinitializedInvariant(initialized, e.Into, effect)
		value := context.cachedEffectValue(effect, func() InstructionValue {
			return &ObjectExpression{Properties: []ObjectPropertyOrSpread{}, Loc: e.Into.Loc}
		})
		state.initialize(value, newAliasingAbstractValue(e.Value, e.Reason))
		state.define(e.Into, value)
		*effects = append(*effects, effect)
	case *ImmutableCaptureEffect:
		switch state.kind(e.From).Kind {
		case ValueKindGlobal, ValueKindPrimitive:
			// Data flow of copied values does not need tracking.
		default:
			*effects = append(*effects, effect)
		}
	case *CreateFromEffect:
		reinitializedInvariant(initialized, e.Into, effect)
		fromValue := state.kind(e.From)
		value := context.cachedEffectValue(effect, func() InstructionValue {
			return &ObjectExpression{Properties: []ObjectPropertyOrSpread{}, Loc: e.Into.Loc}
		})
		state.initialize(value, &aliasingAbstractValue{Kind: fromValue.Kind, Reason: fromValue.Reason})
		state.define(e.Into, value)
		switch fromValue.Kind {
		case ValueKindPrimitive, ValueKindGlobal:
			*effects = append(*effects, &CreateEffect{Value: fromValue.Kind, Into: e.Into, Reason: fromValue.firstReason()})
		case ValueKindFrozen:
			*effects = append(*effects, &CreateEffect{Value: fromValue.Kind, Into: e.Into, Reason: fromValue.firstReason()})
			apply(&ImmutableCaptureEffect{From: e.From, Into: e.Into})
		default:
			*effects = append(*effects, effect)
		}
	case *CreateFunctionEffect:
		reinitializedInvariant(initialized, e.Into, effect)
		*effects = append(*effects, effect)
		// The function is mutable if it captures a mutable context
		// variable or has side effects that a call must track.
		hasCaptures := false
		for _, capture := range e.Captures {
			switch state.kind(capture).Kind {
			case ValueKindContext, ValueKindMutable:
				hasCaptures = true
			}
			if hasCaptures {
				break
			}
		}
		fn := loweredFuncOf(e.Function)
		hasTrackedSideEffects := false
		for _, fe := range fn.AliasingEffects {
			switch fe.(type) {
			case *MutateFrozenEffect, *MutateGlobalEffect, *ImpureEffect:
				hasTrackedSideEffects = true
			}
			if hasTrackedSideEffects {
				break
			}
		}
		// For compatibility with the earlier inference.
		capturesRef := false
		for _, operand := range fn.Context {
			if IsRefOrRefValue(operand.Identifier) {
				capturesRef = true
				break
			}
		}
		isMutable := hasCaptures || hasTrackedSideEffects || capturesRef
		for _, operand := range fn.Context {
			if operand.Effect != EffectCapture {
				continue
			}
			kind := state.kind(operand).Kind
			if kind == ValueKindPrimitive || kind == ValueKindFrozen || kind == ValueKindGlobal {
				operand.Effect = EffectRead
			}
		}
		kind := ValueKindFrozen
		if isMutable {
			kind = ValueKindMutable
		}
		state.initialize(e.Function, &aliasingAbstractValue{Kind: kind})
		state.define(e.Into, e.Function)
		for _, capture := range e.Captures {
			apply(&CaptureEffect{From: capture, Into: e.Into})
		}
	case *MaybeAliasEffect:
		applyAliasOrCapture(context, state, effect, e.From, e.Into, initialized, effects)
	case *AliasEffect:
		applyAliasOrCapture(context, state, effect, e.From, e.Into, initialized, effects)
	case *CaptureEffect:
		applyAliasOrCapture(context, state, effect, e.From, e.Into, initialized, effects)
	case *AssignEffect:
		reinitializedInvariant(initialized, e.Into, effect)
		// An assignment of a global or a primitive (copied on write) needs
		// no aliasing.
		fromValue := state.kind(e.From)
		fromKind := fromValue.Kind
		switch fromKind {
		case ValueKindFrozen:
			apply(&ImmutableCaptureEffect{From: e.From, Into: e.Into})
			value := context.cachedEffectValue(effect, func() InstructionValue {
				return &Primitive{Value: babel.Undefined, Loc: e.From.Loc}
			})
			state.initialize(value, &aliasingAbstractValue{Kind: fromKind, Reason: fromValue.Reason})
			state.define(e.Into, value)
		case ValueKindGlobal, ValueKindPrimitive:
			value := context.cachedEffectValue(effect, func() InstructionValue {
				return &Primitive{Value: babel.Undefined, Loc: e.From.Loc}
			})
			state.initialize(value, &aliasingAbstractValue{Kind: fromKind, Reason: fromValue.Reason})
			state.define(e.Into, value)
		default:
			state.assign(e.Into, e.From)
			*effects = append(*effects, effect)
		}
	case *ApplyEffect:
		applyApplyEffect(context, state, e, initialized, effects)
	case *MutateEffect:
		applyMutation(context, state, effect, e.Value, e.Reason, initialized, effects)
	case *MutateConditionallyEffect:
		applyMutation(context, state, effect, e.Value, nil, initialized, effects)
	case *MutateTransitiveEffect:
		applyMutation(context, state, effect, e.Value, nil, initialized, effects)
	case *MutateTransitiveConditionallyEffect:
		applyMutation(context, state, effect, e.Value, nil, initialized, effects)
	case *ImpureEffect, *RenderEffect, *MutateFrozenEffect, *MutateGlobalEffect:
		*effects = append(*effects, effect)
	default:
		panic("Unexpected effect kind '" + effect.AliasingEffectKind() + "'")
	}
}

// applyAliasOrCapture applies a MaybeAlias, Alias or Capture effect. A
// Capture stores a reference to one value in another; it is dropped if the
// destination is not mutable or the source is copied on write.
func applyAliasOrCapture(context *inferenceContext, state *inferenceState, effect AliasingEffect, from, into *Place, initialized map[IdentifierId]bool, effects *[]AliasingEffect) {
	kind := effect.AliasingEffectKind()
	Invariant(kind == "Capture" || kind == "MaybeAlias" || initialized[into.Identifier.Id], InvariantOptions{
		Reason:      "Expected destination to already be initialized within this instruction",
		Description: Str("Destination " + PrintPlace(into) + " is not initialized in this instruction for effect " + PrintAliasingEffect(effect)),
		Loc:         into.Loc,
	})
	destinationType := ""
	switch state.kind(into).Kind {
	case ValueKindContext:
		destinationType = "context"
	case ValueKindMutable, ValueKindMaybeFrozen:
		destinationType = "mutable"
	}
	sourceType := ""
	switch state.kind(from).Kind {
	case ValueKindContext:
		sourceType = "context"
	case ValueKindGlobal, ValueKindPrimitive:
	case ValueKindMaybeFrozen, ValueKindFrozen:
		sourceType = "frozen"
	default:
		sourceType = "mutable"
	}

	if sourceType == "frozen" {
		applyEffect(context, state, &ImmutableCaptureEffect{From: from, Into: into}, initialized, effects)
	} else if (sourceType == "mutable" && destinationType == "mutable") || kind == "MaybeAlias" {
		*effects = append(*effects, effect)
	} else if (sourceType == "context" && destinationType != "") || (sourceType == "mutable" && destinationType == "context") {
		applyEffect(context, state, &MaybeAliasEffect{From: from, Into: into}, initialized, effects)
	}
}

func applyApplyEffect(context *inferenceContext, state *inferenceState, effect *ApplyEffect, initialized map[IdentifierId]bool, effects *[]AliasingEffect) {
	apply := func(e AliasingEffect) { applyEffect(context, state, e, initialized, effects) }
	functionValues := state.valuesOf(effect.Function)
	if len(functionValues) == 1 {
		if functionExpr, ok := functionValues[0].(*FunctionExpression); ok && functionExpr.LoweredFunc.Func.AliasingEffects != nil {
			// A call of a function declared here: its effects are known,
			// with the arguments substituted for the parameters.
			signature, ok := context.functionSignatureCache[functionExpr]
			if !ok {
				signature = buildSignatureFromFunctionExpression(state.env, functionExpr)
				context.functionSignatureCache[functionExpr] = signature
			}
			signatureEffects, ok := context.cacheApplySignature(signature, effect, func() ([]AliasingEffect, bool) {
				return computeEffectsForSignature(state.env, signature, effect.Into, effect.Receiver, effect.Args, functionExpr.LoweredFunc.Func.Context, effect.Loc)
			})
			if ok {
				apply(&MutateTransitiveConditionallyEffect{Value: effect.Function})
				for _, signatureEffect := range signatureEffects {
					apply(signatureEffect)
				}
				return
			}
		}
	}
	var signatureEffects []AliasingEffect
	hasSignatureEffects := false
	if effect.Signature != nil && effect.Signature.Aliasing != nil {
		signature := effect.Signature.Aliasing
		signatureEffects, hasSignatureEffects = context.cacheApplySignature(signature, effect, func() ([]AliasingEffect, bool) {
			return computeEffectsForSignature(state.env, signature, effect.Into, effect.Receiver, effect.Args, nil, effect.Loc)
		})
	}
	if hasSignatureEffects {
		for _, signatureEffect := range signatureEffects {
			apply(signatureEffect)
		}
	} else if effect.Signature != nil {
		for _, legacyEffect := range computeEffectsForLegacySignature(state, effect.Signature, effect.Into, effect.Receiver, effect.Args, effect.Loc) {
			apply(legacyEffect)
		}
	} else {
		apply(&CreateEffect{Into: effect.Into, Value: ValueKindMutable, Reason: ValueReasonOther})
		// Without a signature, every operand is conditionally mutated
		// (except the callee where the instruction cannot mutate it, as
		// for `new`), and every operand is captured into every other
		// operand, but not aliased to it.
		all := append([]Argument{effect.Receiver, effect.Function}, effect.Args...)
		for _, arg := range all {
			if _, ok := arg.(*Hole); ok {
				continue
			}
			operand := argumentPlace(arg)
			if operand != effect.Function || effect.MutatesFunction {
				apply(&MutateTransitiveConditionallyEffect{Value: operand})
			}
			if _, ok := arg.(*SpreadPattern); ok {
				if mutateIterator := conditionallyMutateIterator(operand); mutateIterator != nil {
					apply(mutateIterator)
				}
			}
			apply(&MaybeAliasEffect{From: operand, Into: effect.Into})
			for _, otherArg := range all {
				if _, ok := otherArg.(*Hole); ok {
					continue
				}
				other := argumentPlace(otherArg)
				// A spread argument is compared as the spread, which never
				// equals a place, as upstream compares them.
				if Argument(other) == arg {
					continue
				}
				// A function may store one operand in another, but cannot
				// make one alias another.
				apply(&CaptureEffect{From: operand, Into: other})
			}
		}
	}
}

func applyMutation(context *inferenceContext, state *inferenceState, effect AliasingEffect, place *Place, reason *MutationReason, initialized map[IdentifierId]bool, effects *[]AliasingEffect) {
	kind := effect.AliasingEffectKind()
	mutationKind := state.mutate(kind, place)
	switch {
	case mutationKind == "mutate":
		*effects = append(*effects, effect)
	case mutationKind == "mutate-ref":
	case mutationKind != "none" && (kind == "Mutate" || kind == "MutateTransitive"):
		value := state.kind(place)
		declaration := place.Identifier.DeclarationId
		if hoistedAccess, hoisted := context.hoistedContextDeclarations[declaration]; mutationKind == "mutate-frozen" && hoisted {
			var variable *string
			if place.Identifier.Name != nil && place.Identifier.Name.Kind == "named" {
				variable = Str("`" + place.Identifier.Name.Value + "`")
			}
			or := func(s *string, def string) string {
				if s != nil {
					return *s
				}
				return def
			}
			diagnostic := NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category:    ErrorCategoryImmutability,
				Reason:      "Cannot access variable before it is declared",
				Description: Str(or(variable, "This variable") + " is accessed before it is declared, which prevents the earlier access from updating when this value changes over time"),
			})
			if hoistedAccess != nil && hoistedAccess.Loc.Identity() != place.Loc.Identity() {
				diagnostic.WithDetails(CompilerDiagnosticDetail{
					Kind:    DiagnosticDetailError,
					Loc:     hoistedAccess.Loc,
					Message: Str(or(variable, "variable") + " accessed before it is declared"),
				})
			}
			diagnostic.WithDetails(CompilerDiagnosticDetail{
				Kind:    DiagnosticDetailError,
				Loc:     place.Loc,
				Message: Str(or(variable, "variable") + " is declared here"),
			})
			applyEffect(context, state, &MutateFrozenEffect{Place: place, Error: diagnostic}, initialized, effects)
		} else {
			diagnostic := cannotBeModifiedDiagnostic(value, place, reason)
			if value.Kind == ValueKindFrozen {
				applyEffect(context, state, &MutateFrozenEffect{Place: place, Error: diagnostic}, initialized, effects)
			} else {
				applyEffect(context, state, &MutateGlobalEffect{Place: place, Error: diagnostic}, initialized, effects)
			}
		}
	}
}

// aliasingAbstractValue is the abstract value of InferMutationAliasingEffects:
// the kind of a value and the reasons for it, an ordered set. Values are
// never changed after they are made, and merge compares them by identity.
type aliasingAbstractValue struct {
	Kind   ValueKind
	Reason []ValueReason
}

func newAliasingAbstractValue(kind ValueKind, reasons ...ValueReason) *aliasingAbstractValue {
	return &aliasingAbstractValue{Kind: kind, Reason: reasons}
}

func (v *aliasingAbstractValue) hasReason(reason ValueReason) bool {
	for _, r := range v.Reason {
		if r == reason {
			return true
		}
	}
	return false
}

// firstReason is [...reason][0] ?? ValueReason.Other.
func (v *aliasingAbstractValue) firstReason() ValueReason {
	if len(v.Reason) > 0 {
		return v.Reason[0]
	}
	return ValueReasonOther
}

// inferenceState is the abstract state: the kind of each value, keyed by
// the instruction value that stands for its allocation site, and the set
// of values each identifier may point to (a set, for phis). The sets are
// never changed after they are made, so clones share them.
type inferenceState struct {
	env                  *Environment
	isFunctionExpression bool
	values               *JSMap[InstructionValue, *aliasingAbstractValue]
	variables            *JSMap[IdentifierId, *JSSet[InstructionValue]]
}

func newInferenceState(env *Environment, isFunctionExpression bool) *inferenceState {
	return &inferenceState{
		env:                  env,
		isFunctionExpression: isFunctionExpression,
		values:               NewJSMap[InstructionValue, *aliasingAbstractValue](),
		variables:            NewJSMap[IdentifierId, *JSSet[InstructionValue]](),
	}
}

// initialize sets the kind of a value.
func (s *inferenceState) initialize(value InstructionValue, kind *aliasingAbstractValue) {
	_, isLoadLocal := value.(*LoadLocal)
	Invariant(!isLoadLocal, InvariantOptions{
		Reason: "[InferMutationAliasingEffects] Expected all top-level identifiers to be defined as variables, not values",
		Loc:    value.GetLoc(),
	})
	s.values.Set(value, kind)
}

func (s *inferenceState) uninitializedInvariant(values *JSSet[InstructionValue], place *Place) {
	Invariant(values != nil, InvariantOptions{
		Reason:      "[InferMutationAliasingEffects] Expected value kind to be initialized",
		Description: Str(PrintPlace(place)),
		Message:     Str("this is uninitialized"),
		Loc:         place.Loc,
	})
}

// values returns the values the place may point to.
func (s *inferenceState) valuesOf(place *Place) []InstructionValue {
	values, _ := s.variables.Get(place.Identifier.Id)
	s.uninitializedInvariant(values, place)
	return values.Values()
}

func (s *inferenceState) kind(place *Place) *aliasingAbstractValue {
	values, _ := s.variables.Get(place.Identifier.Id)
	s.uninitializedInvariant(values, place)
	var mergedKind *aliasingAbstractValue
	for value := range values.All() {
		kind, _ := s.values.Get(value)
		if mergedKind != nil {
			mergedKind = mergeAliasingAbstractValues(mergedKind, kind)
		} else {
			mergedKind = kind
		}
	}
	Invariant(mergedKind != nil, InvariantOptions{
		Reason:      "[InferMutationAliasingEffects] Expected at least one value",
		Description: Str("No value found at `" + PrintPlace(place) + "`"),
		Loc:         place.Loc,
	})
	return mergedKind
}

// assign makes place point to the values of value.
func (s *inferenceState) assign(place, value *Place) {
	values, _ := s.variables.Get(value.Identifier.Id)
	Invariant(values != nil, InvariantOptions{
		Reason:      "[InferMutationAliasingEffects] Expected value for identifier to be initialized",
		Description: Str(PrintIdentifier(value.Identifier)),
		Message:     Str("Expected value for identifier to be initialized"),
		Loc:         value.Loc,
	})
	s.variables.Set(place.Identifier.Id, values.Clone())
}

func (s *inferenceState) appendAlias(place, value *Place) {
	values, _ := s.variables.Get(value.Identifier.Id)
	Invariant(values != nil, InvariantOptions{
		Reason:      "[InferMutationAliasingEffects] Expected value for identifier to be initialized",
		Description: Str(PrintIdentifier(value.Identifier)),
		Message:     Str("Expected value for identifier to be initialized"),
		Loc:         value.Loc,
	})
	prevValues := s.valuesOf(place)
	next := NewJSSet(prevValues...)
	for v := range values.All() {
		next.Add(v)
	}
	s.variables.Set(place.Identifier.Id, next)
}

// define makes the place point to the value alone.
func (s *inferenceState) define(place *Place, value InstructionValue) {
	Invariant(s.values.Has(value), InvariantOptions{
		Reason:      "[InferMutationAliasingEffects] Expected value to be initialized",
		Description: Str(PrintInstructionValue(value)),
		Loc:         value.GetLoc(),
	})
	s.variables.Set(place.Identifier.Id, NewJSSet(value))
}

func (s *inferenceState) isDefined(place *Place) bool {
	return s.variables.Has(place.Identifier.Id)
}

// freeze marks the place's values as transitively frozen. It returns false
// if the value was already frozen or immutable.
func (s *inferenceState) freeze(place *Place, reason ValueReason) bool {
	value := s.kind(place)
	switch value.Kind {
	case ValueKindContext, ValueKindMutable, ValueKindMaybeFrozen:
		for _, instrValue := range s.valuesOf(place) {
			s.freezeValue(instrValue, reason)
		}
		return true
	case ValueKindFrozen, ValueKindGlobal, ValueKindPrimitive:
		return false
	}
	panic("Unexpected value kind '" + string(value.Kind) + "'")
}

func (s *inferenceState) freezeValue(value InstructionValue, reason ValueReason) {
	s.values.Set(value, newAliasingAbstractValue(ValueKindFrozen, reason))
	if fn, ok := value.(*FunctionExpression); ok &&
		(s.env.Config.EnablePreserveExistingMemoizationGuarantees || s.env.Config.EnableTransitivelyFreezeFunctionExpressions) {
		for _, place := range fn.LoweredFunc.Func.Context {
			s.freeze(place, reason)
		}
	}
}

// mutate returns what a mutation of the given variant does to the place:
// "none", "mutate", "mutate-frozen", "mutate-global" or "mutate-ref".
func (s *inferenceState) mutate(variant string, place *Place) string {
	if IsRefOrRefValue(place.Identifier) {
		return "mutate-ref"
	}
	kind := s.kind(place).Kind
	switch variant {
	case "MutateConditionally", "MutateTransitiveConditionally":
		switch kind {
		case ValueKindMutable, ValueKindContext:
			return "mutate"
		default:
			return "none"
		}
	case "Mutate", "MutateTransitive":
		switch kind {
		case ValueKindMutable, ValueKindContext:
			return "mutate"
		case ValueKindPrimitive:
			// An error, but not one specific to React.
			return "none"
		case ValueKindFrozen:
			return "mutate-frozen"
		case ValueKindGlobal:
			return "mutate-global"
		case ValueKindMaybeFrozen:
			return "mutate-frozen"
		}
		panic("Unexpected kind " + string(kind))
	}
	panic("Unexpected mutation variant " + variant)
}

// merge returns a state that combines this state with other, or nil if
// other adds nothing: no new entries, and no entries whose joined value
// differs from this state's. Values are joined in a lattice, so the
// iteration terminates.
func (s *inferenceState) merge(other *inferenceState) *inferenceState {
	var nextValues *JSMap[InstructionValue, *aliasingAbstractValue]
	var nextVariables *JSMap[IdentifierId, *JSSet[InstructionValue]]

	for id, thisValue := range s.values.All() {
		if otherValue, ok := other.values.Get(id); ok {
			mergedValue := mergeAliasingAbstractValues(thisValue, otherValue)
			if mergedValue != thisValue {
				if nextValues == nil {
					nextValues = s.values.Clone()
				}
				nextValues.Set(id, mergedValue)
			}
		}
	}
	for id, otherValue := range other.values.All() {
		if s.values.Has(id) {
			continue
		}
		if nextValues == nil {
			nextValues = s.values.Clone()
		}
		nextValues.Set(id, otherValue)
	}

	for id, thisValues := range s.variables.All() {
		if otherValues, ok := other.variables.Get(id); ok {
			var mergedValues *JSSet[InstructionValue]
			for otherValue := range otherValues.All() {
				if !thisValues.Has(otherValue) {
					if mergedValues == nil {
						mergedValues = thisValues.Clone()
					}
					mergedValues.Add(otherValue)
				}
			}
			if mergedValues != nil {
				if nextVariables == nil {
					nextVariables = s.variables.Clone()
				}
				nextVariables.Set(id, mergedValues)
			}
		}
	}
	for id, otherValues := range other.variables.All() {
		if s.variables.Has(id) {
			continue
		}
		if nextVariables == nil {
			nextVariables = s.variables.Clone()
		}
		nextVariables.Set(id, otherValues.Clone())
	}

	if nextVariables == nil && nextValues == nil {
		return nil
	}
	if nextValues == nil {
		nextValues = s.values.Clone()
	}
	if nextVariables == nil {
		nextVariables = s.variables.Clone()
	}
	return &inferenceState{env: s.env, isFunctionExpression: s.isFunctionExpression, values: nextValues, variables: nextVariables}
}

func (s *inferenceState) clone() *inferenceState {
	return &inferenceState{env: s.env, isFunctionExpression: s.isFunctionExpression, values: s.values.Clone(), variables: s.variables.Clone()}
}

func (s *inferenceState) inferPhi(phi *Phi) {
	values := NewJSSet[InstructionValue]()
	for _, operand := range phi.Operands.All() {
		operandValues, ok := s.variables.Get(operand.Identifier.Id)
		// A back edge, which merge handles later.
		if !ok {
			continue
		}
		for v := range operandValues.All() {
			values.Add(v)
		}
	}
	if values.Len() > 0 {
		s.variables.Set(phi.Place.Identifier.Id, values)
	}
}

// mergeAliasingAbstractValues joins two values; it returns a itself when
// the join is equivalent to a.
func mergeAliasingAbstractValues(a, b *aliasingAbstractValue) *aliasingAbstractValue {
	kind := mergeValueKinds(a.Kind, b.Kind)
	if kind == a.Kind && kind == b.Kind && isReasonSuperset(a, b) {
		return a
	}
	reason := append([]ValueReason{}, a.Reason...)
	for _, r := range b.Reason {
		if !containsReason(reason, r) {
			reason = append(reason, r)
		}
	}
	return &aliasingAbstractValue{Kind: kind, Reason: reason}
}

func isReasonSuperset(a, b *aliasingAbstractValue) bool {
	for _, r := range b.Reason {
		if !a.hasReason(r) {
			return false
		}
	}
	return true
}

func containsReason(reasons []ValueReason, reason ValueReason) bool {
	for _, r := range reasons {
		if r == reason {
			return true
		}
	}
	return false
}

func conditionallyMutateIterator(place *Place) AliasingEffect {
	if !(IsArrayType(place.Identifier) || IsSetType(place.Identifier) || IsMapType(place.Identifier)) {
		return &MutateTransitiveConditionallyEffect{Value: place}
	}
	return nil
}

func createEffect(into *Place, kind ValueKind) *CreateEffect {
	return &CreateEffect{Into: into, Value: kind, Reason: ValueReasonOther}
}

// computeSignatureForInstruction computes the candidate effects of an
// instruction from its syntax and the inferred types, without the
// inference state; applySignature then refines them with the state. The
// result is cached the first time the instruction is visited.
func computeSignatureForInstruction(context *inferenceContext, env *Environment, instr *Instruction) []AliasingEffect {
	lvalue := instr.Lvalue
	effects := []AliasingEffect{}
	push := func(e AliasingEffect) { effects = append(effects, e) }
	switch value := instr.Value.(type) {
	case *ArrayExpression:
		push(createEffect(lvalue, ValueKindMutable))
		// Each element is captured into the array.
		for _, element := range value.Elements {
			switch el := element.(type) {
			case *Place:
				push(&CaptureEffect{From: el, Into: lvalue})
			case *SpreadPattern:
				if mutateIterator := conditionallyMutateIterator(el.Place); mutateIterator != nil {
					push(mutateIterator)
				}
				push(&CaptureEffect{From: el.Place, Into: lvalue})
			}
		}
	case *ObjectExpression:
		push(createEffect(lvalue, ValueKindMutable))
		for _, property := range value.Properties {
			switch p := property.(type) {
			case *ObjectProperty:
				push(&CaptureEffect{From: p.Place, Into: lvalue})
			case *SpreadPattern:
				push(&CaptureEffect{From: p.Place, Into: lvalue})
			}
		}
	case *Await:
		push(createEffect(lvalue, ValueKindMutable))
		// Awaiting may change the promise's state and run side effects.
		push(&MutateTransitiveConditionallyEffect{Value: value.Value})
		// The result may hold data of the promise, but is not the promise.
		push(&CaptureEffect{From: value.Value, Into: lvalue})
	case *NewExpression:
		push(applyEffectOfCall(env, value.Callee, value.Callee, false, value.Args, lvalue, value.Loc))
	case *CallExpression:
		push(applyEffectOfCall(env, value.Callee, value.Callee, true, value.Args, lvalue, value.Loc))
	case *MethodCall:
		push(applyEffectOfCall(env, value.Property, value.Receiver, false, value.Args, lvalue, value.Loc))
	case *PropertyDelete:
		push(createEffect(lvalue, ValueKindPrimitive))
		// Removing the property mutates the object, without aliasing.
		push(&MutateEffect{Value: value.Object})
	case *ComputedDelete:
		push(createEffect(lvalue, ValueKindPrimitive))
		push(&MutateEffect{Value: value.Object})
	case *PropertyLoad:
		push(propertyLoadEffect(lvalue, value.Object))
	case *ComputedLoad:
		push(propertyLoadEffect(lvalue, value.Object))
	case *PropertyStore:
		// The hint about naming a ref "ref" or "-Ref" is given only if no
		// type was inferred for the object: a variable named like a ref
		// can also be a ref callback, inferred as a function.
		var mutationReason *MutationReason
		if !value.Property.IsNumber && value.Property.String == "current" {
			if _, ok := value.Object.Identifier.Type.(*TypeVar); ok {
				mutationReason = &MutationReason{Kind: "AssignCurrentProperty"}
			}
		}
		push(&MutateEffect{Value: value.Object, Reason: mutationReason})
		push(&CaptureEffect{From: value.Value, Into: value.Object})
		push(createEffect(lvalue, ValueKindPrimitive))
	case *ComputedStore:
		push(&MutateEffect{Value: value.Object})
		push(&CaptureEffect{From: value.Value, Into: value.Object})
		push(createEffect(lvalue, ValueKindPrimitive))
	case *ObjectMethod:
		push(createFunctionEffect(value, lvalue))
	case *FunctionExpression:
		push(createFunctionEffect(value, lvalue))
	case *GetIterator:
		push(createEffect(lvalue, ValueKindMutable))
		if IsArrayType(value.Collection.Identifier) || IsMapType(value.Collection.Identifier) || IsSetType(value.Collection.Identifier) {
			// The built-in collections return a new iterator for each call,
			// which does not alias the collection.
			push(&CaptureEffect{From: value.Collection, Into: lvalue})
		} else {
			// Another object may return itself as its iterator, and the
			// method that returns the iterator may mutate it.
			push(&AliasEffect{From: value.Collection, Into: lvalue})
			push(&MutateTransitiveConditionallyEffect{Value: value.Collection})
		}
	case *IteratorNext:
		// Advancing an iterator mutates it, but the iterator may alias a
		// frozen collection (see GetIterator), which may be iterated, so
		// the mutation is conditional.
		push(&MutateConditionallyEffect{Value: value.Iterator})
		// The result is part of the collection.
		push(&CreateFromEffect{From: value.Collection, Into: lvalue})
	case *NextPropertyOf:
		push(createEffect(lvalue, ValueKindPrimitive))
	case *JsxExpression:
		jsxEffects(&effects, value, lvalue)
		if tag, ok := value.Tag.(*Place); ok {
			// A tag is a render function, called during render.
			push(&RenderEffect{Place: tag})
		}
		if value.Children != nil {
			// Children are usually called during render, not used as
			// event or effect callbacks.
			for _, child := range value.Children {
				push(&RenderEffect{Place: child})
			}
		}
		for _, prop := range value.Props {
			if prop.Kind != "JsxAttribute" {
				continue
			}
			// A prop that returns JSX is assumed to be called during
			// render.
			if ft, ok := prop.Place.Identifier.Type.(*FunctionType); ok && returnsJsx(ft.Return) {
				push(&RenderEffect{Place: prop.Place})
			}
		}
	case *JsxFragment:
		jsxEffects(&effects, value, lvalue)
	case *DeclareLocal:
		push(createEffect(value.Lvalue.Place, ValueKindPrimitive))
		push(createEffect(lvalue, ValueKindPrimitive))
	case *Destructure:
		for patternItem := range EachPatternItem(value.Lvalue.Pattern) {
			place := argumentPlace(patternItem)
			if IsPrimitiveType(place.Identifier) {
				push(createEffect(place, ValueKindPrimitive))
			} else if _, ok := patternItem.(*Place); ok {
				push(&CreateFromEffect{From: value.Value, Into: place})
			} else {
				// A spread creates an object or array that captures the
				// value.
				kind := ValueKindMutable
				if context.nonMutatingSpreads[place.Identifier.Id] {
					kind = ValueKindFrozen
				}
				push(&CreateEffect{Into: place, Reason: ValueReasonOther, Value: kind})
				push(&CaptureEffect{From: value.Value, Into: place})
			}
		}
		push(&AssignEffect{From: value.Value, Into: lvalue})
	case *LoadContext:
		// A context variable is a mutable box; loading from it is like a
		// PropertyLoad from the box.
		push(&CreateFromEffect{From: value.Place, Into: lvalue})
	case *DeclareContext:
		kind := value.Lvalue.Kind
		if _, hoisted := context.hoistedContextDeclarations[value.Lvalue.Place.Identifier.DeclarationId]; !hoisted ||
			kind == InstructionKindHoistedConst || kind == InstructionKindHoistedFunction || kind == InstructionKindHoistedLet {
			// A context variable that is not hoisted, or the declaration
			// that hoists it, creates the box.
			push(createEffect(value.Lvalue.Place, ValueKindMutable))
		} else {
			// A later declaration of a hoisted variable mutates the box.
			push(&MutateEffect{Value: value.Lvalue.Place})
		}
		// The result cannot be referenced, so its kind does not matter.
		push(createEffect(lvalue, ValueKindPrimitive))
	case *StoreContext:
		// A declaration creates the box, a reassignment mutates it, and
		// the value is captured into it.
		if _, hoisted := context.hoistedContextDeclarations[value.Lvalue.Place.Identifier.DeclarationId]; value.Lvalue.Kind == InstructionKindReassign || hoisted {
			push(&MutateEffect{Value: value.Lvalue.Place})
		} else {
			push(createEffect(value.Lvalue.Place, ValueKindMutable))
		}
		push(&CaptureEffect{From: value.Value, Into: value.Lvalue.Place})
		push(&AssignEffect{From: value.Value, Into: lvalue})
	case *LoadLocal:
		push(&AssignEffect{From: value.Place, Into: lvalue})
	case *StoreLocal:
		push(&AssignEffect{From: value.Value, Into: value.Lvalue.Place})
		push(&AssignEffect{From: value.Value, Into: lvalue})
	case *PostfixUpdate:
		push(createEffect(lvalue, ValueKindPrimitive))
		push(createEffect(value.Lvalue, ValueKindPrimitive))
	case *PrefixUpdate:
		push(createEffect(lvalue, ValueKindPrimitive))
		push(createEffect(value.Lvalue, ValueKindPrimitive))
	case *StoreGlobal:
		variable := "`" + value.Name + "`"
		push(&MutateGlobalEffect{
			Place: value.Value,
			Error: NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category: ErrorCategoryGlobals,
				Reason:   "Cannot reassign variables declared outside of the component/hook",
				Description: Str("Variable " + variable + " is declared outside of the component/hook. Reassigning this value during render is a form of side effect, " +
					"which can cause unpredictable behavior depending on when the component happens to re-render. If this variable is used in rendering, " +
					"use useState instead. Otherwise, consider updating it in an effect. " +
					"(https://react.dev/reference/rules/components-and-hooks-must-be-pure#side-effects-must-run-outside-of-render)"),
			}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: instr.Loc, Message: Str(variable + " cannot be reassigned")}),
		})
		push(&AssignEffect{From: value.Value, Into: lvalue})
	case *TypeCastExpression:
		push(&AssignEffect{From: value.Value, Into: lvalue})
	case *LoadGlobal:
		push(&CreateEffect{Into: lvalue, Value: ValueKindGlobal, Reason: ValueReasonGlobal})
	case *StartMemoize, *FinishMemoize:
		if env.Config.EnablePreserveExistingMemoizationGuarantees {
			for operand := range EachInstructionValueOperand(value) {
				push(&FreezeEffect{Value: operand, Reason: ValueReasonHookCaptured})
			}
		}
		push(createEffect(lvalue, ValueKindPrimitive))
	case *TaggedTemplateExpression, *BinaryExpression, *Debugger, *JSXText, *MetaProperty, *Primitive,
		*RegExpLiteral, *TemplateLiteral, *UnaryExpression, *UnsupportedNode:
		push(createEffect(lvalue, ValueKindPrimitive))
	}
	return effects
}

func applyEffectOfCall(env *Environment, callee, receiver *Place, mutatesCallee bool, args []Argument, lvalue *Place, loc *SourceLocation) *ApplyEffect {
	return &ApplyEffect{
		Receiver:        receiver,
		Function:        callee,
		MutatesFunction: mutatesCallee,
		Args:            args,
		Into:            lvalue,
		Signature:       GetFunctionCallSignature(env, callee.Identifier.Type),
		Loc:             loc,
	}
}

func propertyLoadEffect(lvalue, object *Place) AliasingEffect {
	if IsPrimitiveType(lvalue.Identifier) {
		return createEffect(lvalue, ValueKindPrimitive)
	}
	return &CreateFromEffect{From: object, Into: lvalue}
}

// createFunctionEffect: AnalyseFunctions gave a Capture effect to each
// context variable that the function appears to alias or mutate, and its
// precise effects are on the lowered function; they apply only where a
// call is known (an Apply of a signature). A function can also be passed
// around and called in ways that cannot be interpreted:
//
//	const a = {};
//	const f = () => { maybeMutate(a) }; // does not mutate a
//	const x = [f];                      // nor does this
//	callAllFunctionInArray(x);          // this may call f
//
// So each captured context variable is captured into the function: since
// Capture a -> b and MutateTransitive(b) imply Mutate(a), a transitive
// mutation of the function mutates them, and if the function is never
// called they are not mutated. Captures of frozen, global or primitive
// values are later dropped or become ImmutableCapture.
func createFunctionEffect(value InstructionValue, lvalue *Place) *CreateFunctionEffect {
	var captures []*Place
	for _, operand := range loweredFuncOf(value).Context {
		if operand.Effect == EffectCapture {
			captures = append(captures, operand)
		}
	}
	if captures == nil {
		captures = []*Place{}
	}
	return &CreateFunctionEffect{Into: lvalue, Function: value, Captures: captures}
}

func jsxEffects(effects *[]AliasingEffect, value InstructionValue, lvalue *Place) {
	*effects = append(*effects, &CreateEffect{Into: lvalue, Value: ValueKindFrozen, Reason: ValueReasonJsxCaptured})
	for operand := range EachInstructionValueOperand(value) {
		*effects = append(*effects, &FreezeEffect{Value: operand, Reason: ValueReasonJsxCaptured})
		*effects = append(*effects, &CaptureEffect{From: operand, Into: lvalue})
	}
}

func returnsJsx(t Type) bool {
	if IsJsxType(t) {
		return true
	}
	if phi, ok := t.(*PhiType); ok {
		for _, operand := range phi.Operands {
			if IsJsxType(operand) {
				return true
			}
		}
	}
	return false
}

// computeEffectsForLegacySignature makes the effects of a FunctionSignature
// without an aliasing signature explicit, including the behaviors that the
// earlier inference implied.
func computeEffectsForLegacySignature(state *inferenceState, signature *FunctionSignature, lvalue, receiver *Place, args []Argument, loc *SourceLocation) []AliasingEffect {
	returnValueReason := signature.ReturnValueReason
	if returnValueReason == "" {
		returnValueReason = ValueReasonOther
	}
	var effects []AliasingEffect
	push := func(e AliasingEffect) { effects = append(effects, e) }
	push(&CreateEffect{Into: lvalue, Value: signature.ReturnValueKind, Reason: returnValueReason})
	if signature.Impure && state.env.Config.ValidateNoImpureFunctionsInRender {
		description := ""
		if signature.CanonicalName != "" {
			description = "`" + signature.CanonicalName + "` is an impure function. "
		}
		description += "Calling an impure function can produce unstable results that update unpredictably when the component happens to re-render. " +
			"(https://react.dev/reference/rules/components-and-hooks-must-be-pure#components-and-hooks-must-be-idempotent)"
		push(&ImpureEffect{
			Place: receiver,
			Error: NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category:    ErrorCategoryPurity,
				Reason:      "Cannot call impure function during render",
				Description: Str(description),
			}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc, Message: Str("Cannot call impure function")}),
		})
	}
	if signature.KnownIncompatible != "" && state.env.EnableValidations() {
		errors := NewCompilerError()
		errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category: ErrorCategoryIncompatibleLibrary,
			Reason:   "Use of incompatible library",
			Description: Str("This API returns functions which cannot be memoized without leading to stale UI. " +
				"To prevent this, by default React Compiler will skip memoizing this component/hook. " +
				"However, you may see issues if values from this API are passed to other components/hooks that are " +
				"memoized"),
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: receiver.Loc, Message: Str(signature.KnownIncompatible)}))
		panic(errors)
	}
	var stores, captures []*Place
	visit := func(place *Place, effect Effect) {
		switch effect {
		case EffectStore:
			push(&MutateEffect{Value: place})
			stores = append(stores, place)
		case EffectCapture:
			captures = append(captures, place)
		case EffectConditionallyMutate:
			push(&MutateTransitiveConditionallyEffect{Value: place})
		case EffectConditionallyMutateIterator:
			if mutateIterator := conditionallyMutateIterator(place); mutateIterator != nil {
				push(mutateIterator)
			}
			push(&CaptureEffect{From: place, Into: lvalue})
		case EffectFreeze:
			push(&FreezeEffect{Value: place, Reason: returnValueReason})
		case EffectMutate:
			push(&MutateTransitiveEffect{Value: place})
		case EffectRead:
			push(&ImmutableCaptureEffect{From: place, Into: lvalue})
		}
	}

	if signature.MutableOnlyIfOperandsAreMutable && areArgumentsImmutableAndNonMutating(state, args) {
		push(&AliasEffect{From: receiver, Into: lvalue})
		for _, arg := range args {
			if _, ok := arg.(*Hole); ok {
				continue
			}
			push(&ImmutableCaptureEffect{From: argumentPlace(arg), Into: lvalue})
		}
		return effects
	}

	if signature.CalleeEffect != EffectCapture {
		// The earlier inference assumed that the receiver is captured into
		// the result: Array.prototype.pop's calleeEffect is Store, a
		// non-transitive mutation, but its result comes from the receiver.
		// applySignature turns this into an ImmutableCapture, or drops it,
		// when the types do not need it.
		push(&AliasEffect{From: receiver, Into: lvalue})
	}
	visit(receiver, signature.CalleeEffect)
	for i, arg := range args {
		if _, ok := arg.(*Hole); ok {
			continue
		}
		place := argumentPlace(arg)
		var signatureEffect Effect
		if _, isPlace := arg.(*Place); isPlace && i < len(signature.PositionalParams) {
			signatureEffect = signature.PositionalParams[i]
		} else if signature.RestParam != "" {
			signatureEffect = signature.RestParam
		} else {
			signatureEffect = EffectConditionallyMutate
		}
		visit(place, getArgumentEffect(signatureEffect, arg))
	}
	if len(captures) != 0 {
		if len(stores) == 0 {
			// Without stores, the captures go into the return value.
			for _, capture := range captures {
				push(&AliasEffect{From: capture, Into: lvalue})
			}
		} else {
			for _, capture := range captures {
				for _, store := range stores {
					push(&CaptureEffect{From: capture, Into: store})
				}
			}
		}
	}
	return effects
}

// areArgumentsImmutableAndNonMutating reports whether every argument is
// immutable or frozen and is not a function that may mutate its
// arguments. A function expression counts as frozen if it mutates no free
// variable, so its parameters are checked too.
func areArgumentsImmutableAndNonMutating(state *inferenceState, args []Argument) bool {
	for _, arg := range args {
		if _, ok := arg.(*Hole); ok {
			continue
		}
		if p, ok := arg.(*Place); ok {
			if ft, ok := p.Identifier.Type.(*FunctionType); ok {
				if fnShape := state.env.GetFunctionSignature(ft); fnShape != nil {
					for _, e := range fnShape.PositionalParams {
						if IsKnownMutableEffect(e) {
							return false
						}
					}
					return fnShape.RestParam == "" || !IsKnownMutableEffect(fnShape.RestParam)
				}
			}
		}
		place := argumentPlace(arg)

		switch state.kind(place).Kind {
		case ValueKindPrimitive, ValueKindFrozen:
			// Immutable values and frozen functions; a function may look
			// frozen and still mutate its arguments, which is checked
			// below.
		default:
			// Globals, module locals and local functions may mutate their
			// arguments.
			return false
		}
		for _, value := range state.valuesOf(place) {
			fe, ok := value.(*FunctionExpression)
			if !ok {
				continue
			}
			for _, param := range fe.LoweredFunc.Func.Params {
				r := argumentPlace(param).Identifier.MutableRange
				if r.End > r.Start+1 {
					// A function that may mutate its inputs.
					return false
				}
			}
		}
	}
	return true
}

// computeEffectsForSignature substitutes the call's places for the
// receiver, parameters, rest parameter, return value and temporaries of an
// aliasing signature. context holds the context variables of a signature
// built from a function expression, whose effects refer to them. It
// returns false where upstream returns null: the arguments do not fit the
// parameters, or a nested Apply has no single place for an operand.
func computeEffectsForSignature(env *Environment, signature *AliasingSignature, lvalue, receiver *Place, args []Argument, context []*Place, loc *SourceLocation) ([]AliasingEffect, bool) {
	if len(signature.Params) > len(args) || (len(args) > len(signature.Params) && signature.Rest == nil) {
		return nil, false
	}
	mutableSpreads := map[IdentifierId]bool{}
	substitutions := NewJSMap[IdentifierId, []*Place]()
	substitutions.Set(signature.Receiver, []*Place{receiver})
	substitutions.Set(signature.Returns, []*Place{lvalue})
	params := signature.Params
	for i, arg := range args {
		if _, ok := arg.(*Hole); ok {
			continue
		}
		spread, isSpread := arg.(*SpreadPattern)
		if params == nil || i >= len(params) || isSpread {
			if signature.Rest == nil {
				return nil, false
			}
			place := argumentPlace(arg)
			rest := GetOrInsertWith(substitutions, *signature.Rest, func() []*Place { return []*Place{} })
			substitutions.Set(*signature.Rest, append(rest, place))
			if isSpread {
				if conditionallyMutateIterator(spread.Place) != nil {
					mutableSpreads[spread.Place.Identifier.Id] = true
				}
			}
		} else {
			substitutions.Set(params[i], []*Place{arg.(*Place)})
		}
	}

	// A signature built from a function expression refers to its context
	// variables, which substitute for themselves.
	for _, operand := range context {
		substitutions.Set(operand.Identifier.Id, []*Place{operand})
	}

	effects := []AliasingEffect{}
	for _, signatureTemporary := range signature.Temporaries {
		temp := CreateTemporaryPlace(env, receiver.Loc)
		substitutions.Set(signatureTemporary.Identifier.Id, []*Place{temp})
	}

	get := func(p *Place) []*Place {
		values, _ := substitutions.Get(p.Identifier.Id)
		return values
	}
	single := func(p *Place) (*Place, bool) {
		values, ok := substitutions.Get(p.Identifier.Id)
		if !ok || len(values) != 1 {
			return nil, false
		}
		return values[0], true
	}
	for _, effect := range signature.Effects {
		switch e := effect.(type) {
		case *MaybeAliasEffect:
			for _, from := range get(e.From) {
				for _, to := range get(e.Into) {
					effects = append(effects, &MaybeAliasEffect{From: from, Into: to})
				}
			}
		case *AssignEffect:
			for _, from := range get(e.From) {
				for _, to := range get(e.Into) {
					effects = append(effects, &AssignEffect{From: from, Into: to})
				}
			}
		case *ImmutableCaptureEffect:
			for _, from := range get(e.From) {
				for _, to := range get(e.Into) {
					effects = append(effects, &ImmutableCaptureEffect{From: from, Into: to})
				}
			}
		case *AliasEffect:
			for _, from := range get(e.From) {
				for _, to := range get(e.Into) {
					effects = append(effects, &AliasEffect{From: from, Into: to})
				}
			}
		case *CreateFromEffect:
			for _, from := range get(e.From) {
				for _, to := range get(e.Into) {
					effects = append(effects, &CreateFromEffect{From: from, Into: to})
				}
			}
		case *CaptureEffect:
			for _, from := range get(e.From) {
				for _, to := range get(e.Into) {
					effects = append(effects, &CaptureEffect{From: from, Into: to})
				}
			}
		case *ImpureEffect:
			for _, value := range get(e.Place) {
				effects = append(effects, &ImpureEffect{Place: value, Error: e.Error})
			}
		case *MutateFrozenEffect:
			for _, value := range get(e.Place) {
				effects = append(effects, &MutateFrozenEffect{Place: value, Error: e.Error})
			}
		case *MutateGlobalEffect:
			for _, value := range get(e.Place) {
				effects = append(effects, &MutateGlobalEffect{Place: value, Error: e.Error})
			}
		case *RenderEffect:
			for _, value := range get(e.Place) {
				effects = append(effects, &RenderEffect{Place: value})
			}
		case *MutateEffect:
			// Upstream copies only the kind and the value, dropping the
			// reason.
			for _, id := range get(e.Value) {
				effects = append(effects, &MutateEffect{Value: id})
			}
		case *MutateTransitiveEffect:
			for _, id := range get(e.Value) {
				effects = append(effects, &MutateTransitiveEffect{Value: id})
			}
		case *MutateTransitiveConditionallyEffect:
			for _, id := range get(e.Value) {
				effects = append(effects, &MutateTransitiveConditionallyEffect{Value: id})
			}
		case *MutateConditionallyEffect:
			for _, id := range get(e.Value) {
				effects = append(effects, &MutateConditionallyEffect{Value: id})
			}
		case *FreezeEffect:
			for _, value := range get(e.Value) {
				if mutableSpreads[value.Identifier.Id] {
					ThrowTodo(CompilerErrorDetailOptions{Reason: "Support spread syntax for hook arguments", Loc: value.Loc})
				}
				effects = append(effects, &FreezeEffect{Value: value, Reason: e.Reason})
			}
		case *CreateEffect:
			for _, value := range get(e.Into) {
				effects = append(effects, &CreateEffect{Into: value, Value: e.Value, Reason: e.Reason})
			}
		case *ApplyEffect:
			applyReceiver, ok := single(e.Receiver)
			if !ok {
				return nil, false
			}
			applyFunction, ok := single(e.Function)
			if !ok {
				return nil, false
			}
			applyInto, ok := single(e.Into)
			if !ok {
				return nil, false
			}
			applyArgs := []Argument{}
			for _, arg := range e.Args {
				switch a := arg.(type) {
				case *Hole:
					applyArgs = append(applyArgs, a)
				case *Place:
					applyArg, ok := single(a)
					if !ok {
						return nil, false
					}
					applyArgs = append(applyArgs, applyArg)
				case *SpreadPattern:
					applyArg, ok := single(a.Place)
					if !ok {
						return nil, false
					}
					applyArgs = append(applyArgs, &SpreadPattern{Place: applyArg})
				}
			}
			effects = append(effects, &ApplyEffect{
				MutatesFunction: e.MutatesFunction,
				Receiver:        applyReceiver,
				Args:            applyArgs,
				Function:        applyFunction,
				Into:            applyInto,
				Signature:       e.Signature,
				Loc:             loc,
			})
		case *CreateFunctionEffect:
			ThrowTodo(CompilerErrorDetailOptions{Reason: "Support CreateFrom effects in signatures", Loc: receiver.Loc})
		default:
			panic("Unexpected effect kind '" + effect.AliasingEffectKind() + "'")
		}
	}
	return effects, true
}

func buildSignatureFromFunctionExpression(env *Environment, fn *FunctionExpression) *AliasingSignature {
	var rest *IdentifierId
	params := []IdentifierId{}
	for _, param := range fn.LoweredFunc.Func.Params {
		switch p := param.(type) {
		case *Place:
			params = append(params, p.Identifier.Id)
		case *SpreadPattern:
			id := p.Place.Identifier.Id
			rest = &id
		}
	}
	if rest == nil {
		id := CreateTemporaryPlace(env, fn.Loc).Identifier.Id
		rest = &id
	}
	effects := fn.LoweredFunc.Func.AliasingEffects
	if effects == nil {
		effects = []AliasingEffect{}
	}
	return &AliasingSignature{
		Receiver:    MakeIdentifierId(0),
		Params:      params,
		Rest:        rest,
		Returns:     fn.LoweredFunc.Func.Returns.Identifier.Id,
		Effects:     effects,
		Temporaries: []*Place{},
	}
}

// getWriteErrorReason is the description of an error for a mutation of a
// value with the given reasons.
func getWriteErrorReason(abstractValue *aliasingAbstractValue) string {
	switch {
	case abstractValue.hasReason(ValueReasonGlobal):
		return "Modifying a variable defined outside a component or hook is not allowed. Consider using an effect"
	case abstractValue.hasReason(ValueReasonJsxCaptured):
		return "Modifying a value used previously in JSX is not allowed. Consider moving the modification before the JSX"
	case abstractValue.hasReason(ValueReasonContext):
		return "Modifying a value returned from 'useContext()' is not allowed."
	case abstractValue.hasReason(ValueReasonKnownReturnSignature):
		return "Modifying a value returned from a function whose return value should not be mutated"
	case abstractValue.hasReason(ValueReasonReactiveFunctionArgument):
		return "Modifying component props or hook arguments is not allowed. Consider using a local variable instead"
	case abstractValue.hasReason(ValueReasonState):
		return "Modifying a value returned from 'useState()', which should not be modified directly. Use the setter function to update instead"
	case abstractValue.hasReason(ValueReasonReducerState):
		return "Modifying a value returned from 'useReducer()', which should not be modified directly. Use the dispatch function to update instead"
	case abstractValue.hasReason(ValueReasonEffect):
		return "Modifying a value used previously in an effect function or as an effect dependency is not allowed. Consider moving the modification before calling useEffect()"
	case abstractValue.hasReason(ValueReasonHookCaptured):
		return "Modifying a value previously passed as an argument to a hook is not allowed. Consider moving the modification before calling the hook"
	case abstractValue.hasReason(ValueReasonHookReturn):
		return "Modifying a value returned from a hook is not allowed. Consider moving the modification into the hook where the value is constructed"
	}
	return "This modifies a variable that React considers immutable"
}

func getArgumentEffect(signatureEffect Effect, arg Argument) Effect {
	if _, ok := arg.(*Place); ok {
		return signatureEffect
	}
	if signatureEffect == EffectMutate || signatureEffect == EffectConditionallyMutate {
		return signatureEffect
	}
	// See the call-spread-argument-mutable-iterator fixture.
	if signatureEffect == EffectFreeze {
		ThrowTodo(CompilerErrorDetailOptions{Reason: "Support spread syntax for hook arguments", Loc: argumentPlace(arg).Loc})
	}
	// Capture, Read or Store.
	return EffectConditionallyMutateIterator
}

// GetFunctionCallSignature is the signature of a function type, or nil.
func GetFunctionCallSignature(env *Environment, t Type) *FunctionSignature {
	ft, ok := t.(*FunctionType)
	if !ok {
		return nil
	}
	return env.GetFunctionSignature(ft)
}

// IsKnownMutableEffect reports whether an effect may mutate the value; it
// raises an invariant for EffectUnknown.
func IsKnownMutableEffect(effect Effect) bool {
	switch effect {
	case EffectStore, EffectConditionallyMutate, EffectConditionallyMutateIterator, EffectMutate:
		return true
	case EffectUnknown:
		Invariant(false, InvariantOptions{Reason: "Unexpected unknown effect", Loc: GeneratedSource})
	case EffectRead, EffectCapture, EffectFreeze:
		return false
	}
	panic("Unexpected effect `" + string(effect) + "`")
}

// mergeValueKinds joins two value kinds:
//
//   - immutable | mutable => mutable: they are different types, and a
//     function can tell them apart (return early for null, mutate an
//     object).
//   - frozen | mutable => maybe-frozen: a frozen value cannot be told apart
//     from a mutable one at run time, so a value that may be frozen must
//     be distinguished from a mutable one, but is not known frozen.
//   - immutable | frozen => frozen, so that any sequence of joins of
//     immutable, mutable and frozen gives maybe-frozen.
//   - <any> | maybe-frozen => maybe-frozen
//   - immutable | context => context
//   - mutable | context => context
//   - frozen | context => maybe-frozen
func mergeValueKinds(a, b ValueKind) ValueKind {
	switch {
	case a == b:
		return a
	case a == ValueKindMaybeFrozen || b == ValueKindMaybeFrozen:
		return ValueKindMaybeFrozen
	case a == ValueKindMutable || b == ValueKindMutable:
		if a == ValueKindFrozen || b == ValueKindFrozen {
			return ValueKindMaybeFrozen
		} else if a == ValueKindContext || b == ValueKindContext {
			return ValueKindContext
		}
		return ValueKindMutable
	case a == ValueKindContext || b == ValueKindContext:
		if a == ValueKindFrozen || b == ValueKindFrozen {
			return ValueKindMaybeFrozen
		}
		return ValueKindContext
	case a == ValueKindFrozen || b == ValueKindFrozen:
		return ValueKindFrozen
	case a == ValueKindGlobal || b == ValueKindGlobal:
		return ValueKindGlobal
	}
	Invariant(a == ValueKindPrimitive && b == ValueKindPrimitive, InvariantOptions{
		Reason:      "Unexpected value kind in mergeValues()",
		Description: Str("Found kinds " + string(a) + " and " + string(b)),
		Loc:         GeneratedSource,
	})
	return ValueKindPrimitive
}
