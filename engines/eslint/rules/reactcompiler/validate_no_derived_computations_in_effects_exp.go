package reactcompiler

import (
	"fmt"
	"strings"
)

// This file is Validation/ValidateNoDerivedComputationsInEffects_exp.ts,
// which the pipeline runs in lint mode when the
// validateNoDerivedComputationsInEffects_exp option is set.

// derivedExpTypeOfValue is where a value comes from: "ignored",
// "fromProps", "fromState" or "fromPropsAndState".
type derivedExpTypeOfValue string

const (
	derivedExpIgnored           derivedExpTypeOfValue = "ignored"
	derivedExpFromProps         derivedExpTypeOfValue = "fromProps"
	derivedExpFromState         derivedExpTypeOfValue = "fromState"
	derivedExpFromPropsAndState derivedExpTypeOfValue = "fromPropsAndState"
)

const derivedExpMaxFixpointIterations = 100

// derivedExpMetadata is a DerivationMetadata. The validator changes
// typeOfValue of a stored entry in place; sourcesIds may be shared between
// entries and is not changed once stored.
type derivedExpMetadata struct {
	typeOfValue   derivedExpTypeOfValue
	place         *Place
	sourcesIds    *JSSet[IdentifierId]
	isStateSource bool
}

type derivedExpEffectMetadata struct {
	effect       *HIRFunction
	dependencies *ArrayExpression
}

// derivedExpLocations is a Set<SourceLocation>: locations compared by the
// identity of upstream's location objects.
type derivedExpLocations = JSSet[any]

func newDerivedExpLocations(loc *SourceLocation) *derivedExpLocations {
	return NewJSSet[any](loc.Identity())
}

type derivedExpContext struct {
	functions             *JSMap[IdentifierId, *FunctionExpression]
	candidateDependencies *JSMap[IdentifierId, *ArrayExpression]
	errors                *CompilerError
	derivationCache       *derivedExpDerivationCache
	effectsCache          *JSMap[IdentifierId, *derivedExpEffectMetadata]
	// setStateLoads maps a place holding a setState function to the place
	// it was loaded from, or to nil for a setState of a useState call.
	setStateLoads  *JSMap[IdentifierId, *IdentifierId]
	setStateUsages *JSMap[IdentifierId, *derivedExpLocations]
}

type derivedExpDerivationCache struct {
	hasChanges    bool
	cache         *JSMap[IdentifierId, *derivedExpMetadata]
	previousCache *JSMap[IdentifierId, *derivedExpMetadata]
}

func (c *derivedExpDerivationCache) takeSnapshot() {
	c.previousCache = NewJSMap[IdentifierId, *derivedExpMetadata]()
	for key, value := range c.cache.All() {
		c.previousCache.Set(key, &derivedExpMetadata{
			place:         value.place,
			sourcesIds:    value.sourcesIds.Clone(),
			typeOfValue:   value.typeOfValue,
			isStateSource: value.isStateSource,
		})
	}
}

func (c *derivedExpDerivationCache) checkForChanges() {
	if c.previousCache == nil {
		c.hasChanges = true
		return
	}
	for key, value := range c.cache.All() {
		previousValue, ok := c.previousCache.Get(key)
		if !ok || !derivedExpIsDerivationEqual(previousValue, value) {
			c.hasChanges = true
			return
		}
	}
	if c.cache.Len() != c.previousCache.Len() {
		c.hasChanges = true
		return
	}
	c.hasChanges = false
}

func (c *derivedExpDerivationCache) snapshot() bool {
	hasChanges := c.hasChanges
	c.hasChanges = false
	return hasChanges
}

func (c *derivedExpDerivationCache) addDerivationEntry(derivedVar *Place, sourcesIds *JSSet[IdentifierId], typeOfValue derivedExpTypeOfValue, isStateSource bool) {
	finalIsSource := isStateSource
	if !finalIsSource {
		for sourceId := range sourcesIds.All() {
			sourceMetadata, ok := c.cache.Get(sourceId)
			if ok && sourceMetadata.isStateSource && !derivedExpIsNamed(sourceMetadata.place) {
				finalIsSource = true
				break
			}
		}
	}
	c.cache.Set(derivedVar.Identifier.Id, &derivedExpMetadata{
		place:         derivedVar,
		sourcesIds:    sourcesIds,
		typeOfValue:   typeOfValue,
		isStateSource: finalIsSource,
	})
}

func derivedExpIsDerivationEqual(a, b *derivedExpMetadata) bool {
	if a.typeOfValue != b.typeOfValue {
		return false
	}
	if a.sourcesIds.Len() != b.sourcesIds.Len() {
		return false
	}
	for id := range a.sourcesIds.All() {
		if !b.sourcesIds.Has(id) {
			return false
		}
	}
	return true
}

func derivedExpIsNamed(place *Place) bool {
	return place.Identifier.Name != nil && place.Identifier.Name.Kind == "named"
}

// ValidateNoDerivedComputationsInEffectsExp returns an error for each
// setState call in an effect whose argument is derived from props or
// state, which could be computed during render instead
// (https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state).
// The description lists the props and state the value derives from and
// the tree of named values in between. It returns nil when there is no
// error.
func ValidateNoDerivedComputationsInEffectsExp(fn *HIRFunction) *CompilerError {
	context := &derivedExpContext{
		functions:             NewJSMap[IdentifierId, *FunctionExpression](),
		candidateDependencies: NewJSMap[IdentifierId, *ArrayExpression](),
		errors:                NewCompilerError(),
		derivationCache:       &derivedExpDerivationCache{cache: NewJSMap[IdentifierId, *derivedExpMetadata]()},
		effectsCache:          NewJSMap[IdentifierId, *derivedExpEffectMetadata](),
		setStateLoads:         NewJSMap[IdentifierId, *IdentifierId](),
		setStateUsages:        NewJSMap[IdentifierId, *derivedExpLocations](),
	}

	switch fn.FnType {
	case ReactFunctionHook:
		for _, param := range fn.Params {
			if place, ok := param.(*Place); ok {
				context.derivationCache.cache.Set(place.Identifier.Id, &derivedExpMetadata{
					place:         place,
					sourcesIds:    NewJSSet[IdentifierId](),
					typeOfValue:   derivedExpFromProps,
					isStateSource: true,
				})
			}
		}
	case ReactFunctionComponent:
		if len(fn.Params) > 0 {
			if props, ok := fn.Params[0].(*Place); ok {
				context.derivationCache.cache.Set(props.Identifier.Id, &derivedExpMetadata{
					place:         props,
					sourcesIds:    NewJSSet[IdentifierId](),
					typeOfValue:   derivedExpFromProps,
					isStateSource: true,
				})
			}
		}
	}

	isFirstPass := true
	iterationCount := 0
	for {
		context.derivationCache.takeSnapshot()

		for _, block := range fn.Body.Blocks.All() {
			derivedExpRecordPhiDerivations(block, context)
			for _, instr := range block.Instructions {
				derivedExpRecordInstructionDerivations(instr, context, isFirstPass)
			}
		}

		context.derivationCache.checkForChanges()
		isFirstPass = false
		iterationCount++
		Invariant(iterationCount < derivedExpMaxFixpointIterations, InvariantOptions{
			Reason:      "[ValidateNoDerivedComputationsInEffects] Fixpoint iteration failed to converge.",
			Description: Str(fmt.Sprintf("Fixpoint iteration exceeded %d iterations while tracking derivations. This suggests a cyclic dependency in the derivation cache.", derivedExpMaxFixpointIterations)),
			Loc:         fn.Loc,
		})
		if !context.derivationCache.snapshot() {
			break
		}
	}

	for _, effect := range context.effectsCache.All() {
		derivedExpValidateEffect(effect.effect, effect.dependencies, context)
	}

	if context.errors.HasAnyErrors() {
		return context.errors
	}
	return nil
}

func derivedExpRecordPhiDerivations(block *BasicBlock, context *derivedExpContext) {
	for phi := range block.Phis.All() {
		typeOfValue := derivedExpIgnored
		sourcesIds := NewJSSet[IdentifierId]()
		for _, operand := range phi.Operands.All() {
			operandMetadata, ok := context.derivationCache.cache.Get(operand.Identifier.Id)
			if !ok {
				continue
			}
			typeOfValue = derivedExpJoinValue(typeOfValue, operandMetadata.typeOfValue)
			sourcesIds.Add(operand.Identifier.Id)
		}
		if typeOfValue != derivedExpIgnored {
			context.derivationCache.addDerivationEntry(phi.Place, sourcesIds, typeOfValue, false)
		}
	}
}

func derivedExpJoinValue(lvalueType, valueType derivedExpTypeOfValue) derivedExpTypeOfValue {
	if lvalueType == derivedExpIgnored {
		return valueType
	}
	if valueType == derivedExpIgnored {
		return lvalueType
	}
	if lvalueType == valueType {
		return lvalueType
	}
	return derivedExpFromPropsAndState
}

// derivedExpGetRootSetState follows the loads of a setState function back
// to the setState of its useState call; ok is false when key is not a
// setState function or the loads form a cycle.
func derivedExpGetRootSetState(key IdentifierId, loads *JSMap[IdentifierId, *IdentifierId], visited *JSSet[IdentifierId]) (IdentifierId, bool) {
	if visited == nil {
		visited = NewJSSet[IdentifierId]()
	}
	if visited.Has(key) {
		return 0, false
	}
	visited.Add(key)

	parentId, ok := loads.Get(key)
	if !ok {
		return 0, false
	}
	if parentId == nil {
		return key, true
	}
	return derivedExpGetRootSetState(*parentId, loads, visited)
}

func derivedExpMaybeRecordSetState(instr *Instruction, loads *JSMap[IdentifierId, *IdentifierId], usages *JSMap[IdentifierId, *derivedExpLocations]) {
	for operand := range EachInstructionLValue(instr) {
		if load, ok := instr.Value.(*LoadLocal); ok && loads.Has(load.Place.Identifier.Id) {
			parent := load.Place.Identifier.Id
			loads.Set(operand.Identifier.Id, &parent)
		} else if IsSetStateType(operand.Identifier) {
			// A setState of a useState call.
			loads.Set(operand.Identifier.Id, nil)
		}

		if rootSetState, ok := derivedExpGetRootSetState(operand.Identifier.Id, loads, nil); ok && !usages.Has(rootSetState) {
			usages.Set(rootSetState, newDerivedExpLocations(operand.Loc))
		}
	}
}

func derivedExpRecordInstructionDerivations(instr *Instruction, context *derivedExpContext, isFirstPass bool) {
	derivedExpMaybeRecordSetState(instr, context.setStateLoads, context.setStateUsages)

	typeOfValue := derivedExpIgnored
	isSource := false
	sources := NewJSSet[IdentifierId]()
	lvalue := instr.Lvalue
	switch value := instr.Value.(type) {
	case *FunctionExpression:
		context.functions.Set(lvalue.Identifier.Id, value)
		for _, block := range value.LoweredFunc.Func.Body.Blocks.All() {
			derivedExpRecordPhiDerivations(block, context)
			for _, instr := range block.Instructions {
				derivedExpRecordInstructionDerivations(instr, context, isFirstPass)
			}
		}
	case *CallExpression, *MethodCall:
		var callee *Place
		var args []Argument
		if call, ok := value.(*CallExpression); ok {
			callee, args = call.Callee, call.Args
		} else {
			method := value.(*MethodCall)
			callee, args = method.Property, method.Args
		}
		effectArg, effectIsPlace := derivedExpArgPlace(args, 0)
		depsArg, depsIsPlace := derivedExpArgPlace(args, 1)
		if IsUseEffectHookType(callee.Identifier) && len(args) == 2 && effectIsPlace && depsIsPlace {
			effectFunction, _ := context.functions.Get(effectArg.Identifier.Id)
			deps, _ := context.candidateDependencies.Get(depsArg.Identifier.Id)
			if effectFunction != nil && deps != nil {
				context.effectsCache.Set(effectArg.Identifier.Id, &derivedExpEffectMetadata{
					effect:       effectFunction.LoweredFunc.Func,
					dependencies: deps,
				})
			}
		} else if IsUseStateType(lvalue.Identifier) {
			typeOfValue = derivedExpFromState
			context.derivationCache.addDerivationEntry(lvalue, NewJSSet[IdentifierId](), typeOfValue, true)
			return
		}
	case *ArrayExpression:
		context.candidateDependencies.Set(lvalue.Identifier.Id, value)
	}

	for operand := range EachInstructionOperand(instr) {
		if context.setStateLoads.Has(operand.Identifier.Id) {
			if rootSetStateId, ok := derivedExpGetRootSetState(operand.Identifier.Id, context.setStateLoads, nil); ok {
				if usages, ok := context.setStateUsages.Get(rootSetStateId); ok {
					usages.Add(operand.Loc.Identity())
				}
			}
		}

		operandMetadata, ok := context.derivationCache.cache.Get(operand.Identifier.Id)
		if !ok {
			continue
		}
		typeOfValue = derivedExpJoinValue(typeOfValue, operandMetadata.typeOfValue)
		sources.Add(operand.Identifier.Id)
	}

	if typeOfValue == derivedExpIgnored {
		return
	}

	for lvalue := range EachInstructionLValue(instr) {
		context.derivationCache.addDerivationEntry(lvalue, sources, typeOfValue, isSource)
	}

	if _, ok := instr.Value.(*FunctionExpression); ok {
		// The mutations of a function expression happen in its body, where
		// they are recorded.
		return
	}

	for operand := range EachInstructionOperand(instr) {
		switch operand.Effect {
		case EffectCapture, EffectStore, EffectConditionallyMutate, EffectConditionallyMutateIterator, EffectMutate:
			if IsMutable(instr.Id, operand) {
				if operandMetadata, ok := context.derivationCache.cache.Get(operand.Identifier.Id); ok {
					operandMetadata.typeOfValue = derivedExpJoinValue(typeOfValue, operandMetadata.typeOfValue)
				} else {
					context.derivationCache.addDerivationEntry(operand, sources, typeOfValue, false)
				}
			}
		case EffectFreeze, EffectRead:
		case EffectUnknown:
			Invariant(false, InvariantOptions{Reason: "Unexpected unknown effect", Loc: operand.Loc})
		default:
			panic(fmt.Sprintf("Unexpected effect kind `%s`", operand.Effect))
		}
	}
}

// derivedExpArgPlace is args[i] when it is an identifier.
func derivedExpArgPlace(args []Argument, i int) (*Place, bool) {
	if i >= len(args) {
		return nil, false
	}
	place, ok := args[i].(*Place)
	return place, ok
}

type derivedExpTreeNode struct {
	name        string
	typeOfValue derivedExpTypeOfValue
	isSource    bool
	children    []*derivedExpTreeNode
}

func derivedExpBuildTreeNode(sourceId IdentifierId, context *derivedExpContext, visited *JSSet[string]) []*derivedExpTreeNode {
	sourceMetadata, ok := context.derivationCache.cache.Get(sourceId)
	if !ok {
		return nil
	}

	if sourceMetadata.isStateSource && derivedExpIsNamed(sourceMetadata.place) {
		return []*derivedExpTreeNode{{
			name:        sourceMetadata.place.Identifier.Name.Value,
			typeOfValue: sourceMetadata.typeOfValue,
			isSource:    sourceMetadata.isStateSource,
		}}
	}

	var children []*derivedExpTreeNode
	namedSiblings := NewJSSet[string]()
	for childId := range sourceMetadata.sourcesIds.All() {
		Invariant(childId != sourceId, InvariantOptions{
			Reason: "Unexpected self-reference: a value should not have itself as a source",
			Loc:    sourceMetadata.place.Loc,
		})

		childVisited := visited.Clone()
		if derivedExpIsNamed(sourceMetadata.place) {
			childVisited.Add(sourceMetadata.place.Identifier.Name.Value)
		}
		for _, childNode := range derivedExpBuildTreeNode(childId, context, childVisited) {
			if !namedSiblings.Has(childNode.name) {
				children = append(children, childNode)
				namedSiblings.Add(childNode.name)
			}
		}
	}

	if derivedExpIsNamed(sourceMetadata.place) && !visited.Has(sourceMetadata.place.Identifier.Name.Value) {
		return []*derivedExpTreeNode{{
			name:        sourceMetadata.place.Identifier.Name.Value,
			typeOfValue: sourceMetadata.typeOfValue,
			isSource:    sourceMetadata.isStateSource,
			children:    children,
		}}
	}

	return children
}

func derivedExpRenderTree(node *derivedExpTreeNode, indent string, isLast bool, propsSet, stateSet *JSSet[string]) string {
	prefix, childIndent := indent+"├── ", indent+"│   "
	if isLast {
		prefix, childIndent = indent+"└── ", indent+"    "
	}

	var result strings.Builder
	result.WriteString(prefix + node.name)

	if node.isSource {
		var typeLabel string
		switch node.typeOfValue {
		case derivedExpFromProps:
			propsSet.Add(node.name)
			typeLabel = "Prop"
		case derivedExpFromState:
			stateSet.Add(node.name)
			typeLabel = "State"
		default:
			propsSet.Add(node.name)
			stateSet.Add(node.name)
			typeLabel = "Prop and State"
		}
		result.WriteString(" (" + typeLabel + ")")
	}

	if len(node.children) > 0 {
		result.WriteString("\n")
		for index, child := range node.children {
			isLastChild := index == len(node.children)-1
			result.WriteString(derivedExpRenderTree(child, childIndent, isLastChild, propsSet, stateSet))
			if index < len(node.children)-1 {
				result.WriteString("\n")
			}
		}
	}

	return result.String()
}

// derivedExpGetFnLocalDeps is the set of places that a function loads
// with LoadLocal, or nil for no function.
func derivedExpGetFnLocalDeps(fn *FunctionExpression) *JSSet[IdentifierId] {
	if fn == nil {
		return nil
	}
	deps := NewJSSet[IdentifierId]()
	for _, block := range fn.LoweredFunc.Func.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			if load, ok := instr.Value.(*LoadLocal); ok {
				deps.Add(load.Place.Identifier.Id)
			}
		}
	}
	return deps
}

type derivedExpSetStateCall struct {
	value       *CallExpression
	id          IdentifierId
	sourceIds   *JSSet[IdentifierId]
	typeOfValue derivedExpTypeOfValue
}

func derivedExpValidateEffect(effectFunction *HIRFunction, dependencies *ArrayExpression, context *derivedExpContext) {
	seenBlocks := NewJSSet[BlockId]()
	var effectDerivedSetStateCalls []derivedExpSetStateCall
	effectSetStateUsages := NewJSMap[IdentifierId, *derivedExpLocations]()

	// The setState functions in the effect's dependency array count as
	// usages in the effect.
	for _, dep := range dependencies.Elements {
		if place, ok := dep.(*Place); ok {
			if root, ok := derivedExpGetRootSetState(place.Identifier.Id, context.setStateLoads, nil); ok {
				effectSetStateUsages.Set(root, newDerivedExpLocations(place.Loc))
			}
		}
	}

	var cleanUpFunctionDeps *JSSet[IdentifierId]
	globals := NewJSSet[IdentifierId]()
	for _, block := range effectFunction.Body.Blocks.All() {
		// A block of the effect that returns a value returns its cleanup
		// function; when the cleanup function depends on a value from
		// which the effect's state is derived, the effect is not reported.
		if ret, ok := block.Terminal.(*ReturnTerminal); ok && ret.ReturnVariant == ReturnVariantExplicit {
			cleanupFn, _ := context.functions.Get(ret.Value.Identifier.Id)
			cleanUpFunctionDeps = derivedExpGetFnLocalDeps(cleanupFn)
		}
		for pred := range block.Preds.All() {
			if !seenBlocks.Has(pred) {
				// The block has a back edge.
				return
			}
		}

		for _, instr := range block.Instructions {
			// A value derived from a ref ends the validation of the effect.
			if IsUseRefType(instr.Lvalue.Identifier) {
				return
			}

			derivedExpMaybeRecordSetState(instr, context.setStateLoads, effectSetStateUsages)

			for operand := range EachInstructionOperand(instr) {
				if context.setStateLoads.Has(operand.Identifier.Id) {
					if rootSetStateId, ok := derivedExpGetRootSetState(operand.Identifier.Id, context.setStateLoads, nil); ok {
						if usages, ok := effectSetStateUsages.Get(rootSetStateId); ok {
							usages.Add(operand.Loc.Identity())
						}
					}
				}
			}

			switch value := instr.Value.(type) {
			case *CallExpression:
				arg, argIsPlace := derivedExpArgPlace(value.Args, 0)
				if IsSetStateType(value.Callee.Identifier) && len(value.Args) == 1 && argIsPlace {
					calleeMetadata, ok := context.derivationCache.cache.Get(value.Callee.Identifier.Id)
					// A setState of a value that is not local state is
					// skipped, since the fix is not to compute it in
					// render.
					if !ok || calleeMetadata.typeOfValue != derivedExpFromState {
						continue
					}
					if argMetadata, ok := context.derivationCache.cache.Get(arg.Identifier.Id); ok {
						effectDerivedSetStateCalls = append(effectDerivedSetStateCalls, derivedExpSetStateCall{
							value:       value,
							id:          value.Callee.Identifier.Id,
							sourceIds:   argMetadata.sourcesIds,
							typeOfValue: argMetadata.typeOfValue,
						})
					}
				} else {
					calleeMetadata, ok := context.derivationCache.cache.Get(value.Callee.Identifier.Id)
					if ok && (calleeMetadata.typeOfValue == derivedExpFromProps || calleeMetadata.typeOfValue == derivedExpFromPropsAndState) {
						// A call of a prop may have effects that are not
						// derivations.
						return
					}
					if globals.Has(value.Callee.Identifier.Id) {
						// Likewise a call of a global.
						return
					}
				}
			case *LoadGlobal:
				globals.Add(instr.Lvalue.Identifier.Id)
				for operand := range EachInstructionOperand(instr) {
					globals.Add(operand.Identifier.Id)
				}
			}
		}
		seenBlocks.Add(block.Id)
	}

	for _, derivedSetStateCall := range effectDerivedSetStateCalls {
		rootSetStateCall, ok := derivedExpGetRootSetState(derivedSetStateCall.id, context.setStateLoads, nil)
		if !ok {
			continue
		}
		effectUsages, inEffect := effectSetStateUsages.Get(rootSetStateCall)
		allUsages, inContext := context.setStateUsages.Get(rootSetStateCall)
		if !inEffect || !inContext || effectUsages.Len() != allUsages.Len()-1 {
			continue
		}

		propsSet := NewJSSet[string]()
		stateSet := NewJSSet[string]()

		rootNodesMap := NewJSMap[string, *derivedExpTreeNode]()
		for id := range derivedSetStateCall.sourceIds.All() {
			for _, node := range derivedExpBuildTreeNode(id, context, NewJSSet[string]()) {
				if !rootNodesMap.Has(node.name) {
					rootNodesMap.Set(node.name, node)
				}
			}
		}
		rootNodes := rootNodesMap.Values()

		trees := make([]string, len(rootNodes))
		for index, node := range rootNodes {
			trees[index] = derivedExpRenderTree(node, "", index == len(rootNodes)-1, propsSet, stateSet)
		}

		for dep := range derivedSetStateCall.sourceIds.All() {
			if cleanUpFunctionDeps != nil && cleanUpFunctionDeps.Has(dep) {
				return
			}
		}

		propsArr := propsSet.Values()
		stateArr := stateSet.Values()

		rootSources := ""
		if len(propsArr) > 0 {
			rootSources += "Props: [" + strings.Join(propsArr, ", ") + "]"
		}
		if len(stateArr) > 0 {
			if rootSources != "" {
				rootSources += "\n"
			}
			rootSources += "State: [" + strings.Join(stateArr, ", ") + "]"
		}

		description := "Using an effect triggers an additional render which can hurt performance and user experience, potentially briefly showing stale values to the user\n" +
			"\n" +
			"This setState call is setting a derived value that depends on the following reactive sources:\n" +
			"\n" +
			rootSources + "\n" +
			"\n" +
			"Data Flow Tree:\n" +
			strings.Join(trees, "\n") + "\n" +
			"\n" +
			"See: https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state"

		context.errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Description: Str(description),
			Category:    ErrorCategoryEffectDerivationsOfState,
			Reason:      "You might not need an effect. Derive values in render, not effects.",
		}).WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailError,
			Loc:     derivedSetStateCall.value.Callee.Loc,
			Message: Str("This should be computed during render, not in an effect"),
		}))
	}
}
