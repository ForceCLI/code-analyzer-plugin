package reactcompiler

import "fmt"

// This file is Inference/InferReactivePlaces.ts.

// stableSidemap tracks the sources of stability (hook calls such as
// useRef() and property reads such as useState()[1]) and propagates them
// forward, since stability is not part of the compiler's type system.
type stableSidemap struct {
	stable *JSMap[IdentifierId, bool]
	env    *Environment
}

func (s *stableSidemap) handleInstruction(instr *Instruction) {
	lvalue := instr.Lvalue
	switch value := instr.Value.(type) {
	case *CallExpression, *MethodCall:
		if EvaluatesToStableTypeOrContainer(s.env, instr) {
			s.stable.Set(lvalue.Identifier.Id, IsStableType(lvalue.Identifier))
		}
	case *Destructure:
		s.handleStableContainerLoad(instr, value.Value.Identifier.Id)
	case *PropertyLoad:
		s.handleStableContainerLoad(instr, value.Object.Identifier.Id)
	case *StoreLocal:
		if entry, ok := s.stable.Get(value.Value.Identifier.Id); ok {
			s.stable.Set(lvalue.Identifier.Id, entry)
			s.stable.Set(value.Lvalue.Place.Identifier.Id, entry)
		}
	case *LoadLocal:
		if entry, ok := s.stable.Get(value.Place.Identifier.Id); ok {
			s.stable.Set(lvalue.Identifier.Id, entry)
		}
	}
}

// handleStableContainerLoad handles a Destructure or PropertyLoad of a
// stable container, which may produce stable values. ComputedLoads are not
// handled.
func (s *stableSidemap) handleStableContainerLoad(instr *Instruction, source IdentifierId) {
	if _, ok := s.stable.Get(source); !ok {
		return
	}
	for lvalue := range EachInstructionLValue(instr) {
		if IsStableTypeContainer(lvalue.Identifier) {
			s.stable.Set(lvalue.Identifier.Id, false)
		} else if IsStableType(lvalue.Identifier) {
			s.stable.Set(lvalue.Identifier.Id, true)
		}
	}
}

func (s *stableSidemap) isStable(id IdentifierId) bool {
	stable, _ := s.stable.Get(id)
	return stable
}

// InferReactivePlaces marks the places that may change over the lifetime
// of the component or hook: those derived from props, hooks, mutation
// with reactive operands, and assignments controlled by a reactive
// condition. It iterates over the blocks until no identifier becomes
// reactive, which also carries reactivity back to aliases created before
// the mutation that made a value reactive.
func InferReactivePlaces(fn *HIRFunction) {
	reactiveIdentifiers := &reactivityMap{
		reactive:           NewJSSet[IdentifierId](),
		aliasedIdentifiers: FindDisjointMutableValues(fn),
	}
	stableIdentifierSources := &stableSidemap{stable: NewJSMap[IdentifierId, bool](), env: fn.Env}
	for _, param := range fn.Params {
		reactiveIdentifiers.markReactive(argumentPlace(param))
	}

	isReactiveControlledBlock := CreateControlDominators(fn, reactiveIdentifiers.isReactive)

	for {
		for _, block := range fn.Body.Blocks.All() {
			hasReactiveControl := isReactiveControlledBlock(block.Id)

			for phi := range block.Phis.All() {
				if reactiveIdentifiers.isReactive(phi.Place) {
					continue
				}
				isPhiReactive := false
				for _, operand := range phi.Operands.All() {
					if reactiveIdentifiers.isReactive(operand) {
						isPhiReactive = true
						break
					}
				}
				if isPhiReactive {
					reactiveIdentifiers.markReactive(phi.Place)
				} else {
					for pred := range phi.Operands.All() {
						if isReactiveControlledBlock(pred) {
							reactiveIdentifiers.markReactive(phi.Place)
							break
						}
					}
				}
			}
			for _, instruction := range block.Instructions {
				stableIdentifierSources.handleInstruction(instruction)
				value := instruction.Value
				hasReactiveInput := false
				// Every operand is marked, so this does not stop at the
				// first reactive one.
				for operand := range EachInstructionValueOperand(value) {
					if reactiveIdentifiers.isReactive(operand) {
						hasReactiveInput = true
					}
				}

				// Hooks and the use operator are sources of reactivity:
				// they can read state or context.
				switch v := value.(type) {
				case *CallExpression:
					if GetHookKind(fn.Env, v.Callee.Identifier) != "" || IsUseOperator(v.Callee.Identifier) {
						hasReactiveInput = true
					}
				case *MethodCall:
					if GetHookKind(fn.Env, v.Property.Identifier) != "" || IsUseOperator(v.Property.Identifier) {
						hasReactiveInput = true
					}
				}

				if hasReactiveInput {
					for lvalue := range EachInstructionLValue(instruction) {
						// A stable-typed identifier is not always
						// non-reactive: value blocks such as
						// `props.cond ? setState1 : setState2` produce
						// reactive ones.
						if stableIdentifierSources.isStable(lvalue.Identifier.Id) {
							continue
						}
						reactiveIdentifiers.markReactive(lvalue)
					}
				}
				if hasReactiveInput || hasReactiveControl {
					for operand := range EachInstructionValueOperand(value) {
						switch operand.Effect {
						case EffectCapture, EffectStore, EffectConditionallyMutate, EffectConditionallyMutateIterator, EffectMutate:
							if IsMutable(instruction.Id, operand) {
								reactiveIdentifiers.markReactive(operand)
							}
						case EffectFreeze, EffectRead:
						case EffectUnknown:
							Invariant(false, InvariantOptions{Reason: "Unexpected unknown effect", Loc: operand.Loc})
						default:
							panic(fmt.Sprintf("Unexpected effect kind `%s`", operand.Effect))
						}
					}
				}
			}
			for operand := range EachTerminalOperand(block.Terminal) {
				reactiveIdentifiers.isReactive(operand)
			}
		}
		if !reactiveIdentifiers.snapshot() {
			break
		}
	}

	// Propagate reactivity to inner functions, since later passes hoist
	// and deduplicate the dependency instructions of scopes.
	var propagateReactivityToInnerFunctions func(fn *HIRFunction, isOutermost bool)
	propagateReactivityToInnerFunctions = func(fn *HIRFunction, isOutermost bool) {
		for _, block := range fn.Body.Blocks.All() {
			for _, instr := range block.Instructions {
				if !isOutermost {
					for operand := range EachInstructionOperand(instr) {
						reactiveIdentifiers.isReactive(operand)
					}
				}
				switch v := instr.Value.(type) {
				case *ObjectMethod:
					propagateReactivityToInnerFunctions(v.LoweredFunc.Func, false)
				case *FunctionExpression:
					propagateReactivityToInnerFunctions(v.LoweredFunc.Func, false)
				}
			}
			if !isOutermost {
				for operand := range EachTerminalOperand(block.Terminal) {
					reactiveIdentifiers.isReactive(operand)
				}
			}
		}
	}
	propagateReactivityToInnerFunctions(fn, true)
}

// reactivityMap holds the reactive identifiers. An identifier in a set of
// mutably aliased identifiers stands for the set's canonical identifier,
// so reactivity that reaches one identifier of the set makes the whole
// set reactive.
type reactivityMap struct {
	hasChanges         bool
	reactive           *JSSet[IdentifierId]
	aliasedIdentifiers *DisjointSet[*Identifier]
}

func (m *reactivityMap) canonical(place *Place) *Identifier {
	if identifier, ok := m.aliasedIdentifiers.Find(place.Identifier); ok {
		return identifier
	}
	return place.Identifier
}

func (m *reactivityMap) isReactive(place *Place) bool {
	reactive := m.reactive.Has(m.canonical(place).Id)
	if reactive {
		place.Reactive = true
	}
	return reactive
}

func (m *reactivityMap) markReactive(place *Place) {
	place.Reactive = true
	identifier := m.canonical(place)
	if !m.reactive.Has(identifier.Id) {
		m.hasChanges = true
		m.reactive.Add(identifier.Id)
	}
}

func (m *reactivityMap) snapshot() bool {
	hasChanges := m.hasChanges
	m.hasChanges = false
	return hasChanges
}
