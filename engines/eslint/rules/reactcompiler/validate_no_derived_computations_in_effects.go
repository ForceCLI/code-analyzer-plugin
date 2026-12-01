package reactcompiler

// This file is Validation/ValidateNoDerivedComputationsInEffects.ts.

// ValidateNoDerivedComputationsInEffects records an error for each setState
// call in a useEffect whose only purpose is to compute state from the
// effect's dependencies, which could be computed during render instead
// (https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state).
func ValidateNoDerivedComputationsInEffects(fn *HIRFunction) {
	candidateDependencies := NewJSMap[IdentifierId, *ArrayExpression]()
	functions := NewJSMap[IdentifierId, *FunctionExpression]()
	locals := NewJSMap[IdentifierId, IdentifierId]()

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			var callee *Place
			var args []Argument
			var loc *SourceLocation
			switch value := instr.Value.(type) {
			case *LoadLocal:
				locals.Set(lvalue.Identifier.Id, value.Place.Identifier.Id)
				continue
			case *ArrayExpression:
				candidateDependencies.Set(lvalue.Identifier.Id, value)
				continue
			case *FunctionExpression:
				functions.Set(lvalue.Identifier.Id, value)
				continue
			case *CallExpression:
				callee, args, loc = value.Callee, value.Args, value.Loc
			case *MethodCall:
				callee, args, loc = value.Property, value.Args, value.Loc
			default:
				continue
			}
			if !IsUseEffectHookType(callee.Identifier) || len(args) != 2 {
				continue
			}
			fnArg, ok0 := args[0].(*Place)
			depsArg, ok1 := args[1].(*Place)
			if !ok0 || !ok1 {
				continue
			}
			effectFunction, hasFunction := functions.Get(fnArg.Identifier.Id)
			deps, hasDeps := candidateDependencies.Get(depsArg.Identifier.Id)
			if !hasFunction || !hasDeps || len(deps.Elements) == 0 {
				continue
			}
			allPlaces := true
			for _, element := range deps.Elements {
				if _, ok := element.(*Place); !ok {
					allPlaces = false
					break
				}
			}
			if !allPlaces {
				continue
			}
			dependencies := make([]IdentifierId, 0, len(deps.Elements))
			for _, element := range deps.Elements {
				dep, ok := element.(*Place)
				Invariant(ok, InvariantOptions{Reason: "Dependency is checked as a place above", Loc: loc})
				if local, ok := locals.Get(dep.Identifier.Id); ok {
					dependencies = append(dependencies, local)
				} else {
					dependencies = append(dependencies, dep.Identifier.Id)
				}
			}
			validateDerivedComputationEffect(effectFunction.LoweredFunc.Func, dependencies, fn.Env)
		}
	}
}

func validateDerivedComputationEffect(effectFunction *HIRFunction, effectDeps []IdentifierId, env *Environment) {
	isDep := func(id IdentifierId) bool {
		for _, dep := range effectDeps {
			if dep == id {
				return true
			}
		}
		return false
	}
	for _, operand := range effectFunction.Context {
		if IsSetStateType(operand.Identifier) || isDep(operand.Identifier.Id) {
			continue
		}
		// The effect captures something other than a dependency or a
		// setState function.
		return
	}
	for _, dep := range effectDeps {
		used := false
		for _, operand := range effectFunction.Context {
			if operand.Identifier.Id == dep {
				used = true
				break
			}
		}
		if !used {
			return
		}
	}

	seenBlocks := NewJSSet[BlockId]()
	values := NewJSMap[IdentifierId, []IdentifierId]()
	for _, dep := range effectDeps {
		values.Set(dep, []IdentifierId{dep})
	}
	aggregate := func(operands func(yield func(*Place) bool)) []IdentifierId {
		aggregateDeps := NewJSSet[IdentifierId]()
		for operand := range operands {
			if deps, ok := values.Get(operand.Identifier.Id); ok {
				for _, dep := range deps {
					aggregateDeps.Add(dep)
				}
			}
		}
		return aggregateDeps.Values()
	}

	var setStateLocations []*SourceLocation
	for _, block := range effectFunction.Body.Blocks.All() {
		for pred := range block.Preds.All() {
			if !seenBlocks.Has(pred) {
				// The block has a back edge.
				return
			}
		}
		for phi := range block.Phis.All() {
			aggregateDeps := aggregate(func(yield func(*Place) bool) {
				for _, operand := range phi.Operands.All() {
					if !yield(operand) {
						return
					}
				}
			})
			if len(aggregateDeps) != 0 {
				values.Set(phi.Place.Identifier.Id, aggregateDeps)
			}
		}
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *Primitive, *JSXText, *LoadGlobal:
			case *LoadLocal:
				if deps, ok := values.Get(value.Place.Identifier.Id); ok {
					values.Set(instr.Lvalue.Identifier.Id, deps)
				}
			case *ComputedLoad, *PropertyLoad, *BinaryExpression, *TemplateLiteral, *CallExpression, *MethodCall:
				aggregateDeps := aggregate(EachInstructionValueOperand(instr.Value))
				if len(aggregateDeps) != 0 {
					values.Set(instr.Lvalue.Identifier.Id, aggregateDeps)
				}
				call, ok := value.(*CallExpression)
				if !ok || !IsSetStateType(call.Callee.Identifier) || len(call.Args) != 1 {
					break
				}
				arg, ok := call.Args[0].(*Place)
				if !ok {
					break
				}
				deps, ok := values.Get(arg.Identifier.Id)
				if ok && NewJSSet(deps...).Len() == len(effectDeps) {
					setStateLocations = append(setStateLocations, call.Callee.Loc)
				} else {
					// The value set does not depend on the dependencies.
					return
				}
			default:
				return
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			if values.Has(operand.Identifier.Id) {
				return
			}
		}
		seenBlocks.Add(block.Id)
	}

	for _, loc := range setStateLocations {
		env.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Category: ErrorCategoryEffectDerivationsOfState,
			Reason:   "Values derived from props and state should be calculated during render, not in an effect. (https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state)",
			Loc:      loc,
		}))
	}
}
