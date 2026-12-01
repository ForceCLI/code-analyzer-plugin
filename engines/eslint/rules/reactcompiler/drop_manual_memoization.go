package reactcompiler

// This file is Inference/DropManualMemoization.ts.

// manualMemoCallee is a load of useMemo or useCallback: Kind is "useMemo"
// or "useCallback", LoadInstr the LoadGlobal or PropertyLoad.
type manualMemoCallee struct {
	kind      string
	loadInstr *Instruction
}

type manualMemoDepsList struct {
	loc  *SourceLocation
	deps []*Place
}

// manualMemoSidemap is IdentifierSidemap of DropManualMemoization.ts.
type manualMemoSidemap struct {
	functions      *JSMap[IdentifierId, *Instruction]
	manualMemos    *JSMap[IdentifierId, manualMemoCallee]
	react          *JSSet[IdentifierId]
	maybeDepsLists *JSMap[IdentifierId, manualMemoDepsList]
	maybeDeps      *JSMap[IdentifierId, *ManualMemoDependency]
	optionals      *JSSet[IdentifierId]
}

// CollectMaybeMemoDependencies is collectMaybeMemoDependencies: it records
// the loads of named variables and the property reads of value in
// maybeDeps, and returns the variable and property reads that value
// represents, or nil.
func CollectMaybeMemoDependencies(value InstructionValue, maybeDeps *JSMap[IdentifierId, *ManualMemoDependency], optional bool) *ManualMemoDependency {
	switch value := value.(type) {
	case *LoadGlobal:
		return &ManualMemoDependency{
			Root: ManualMemoDependencyRoot{Kind: "Global", IdentifierName: value.Binding.Name},
			Path: DependencyPath{},
			Loc:  value.Loc,
		}
	case *PropertyLoad:
		if object, ok := maybeDeps.Get(value.Object.Identifier.Id); ok && object != nil {
			path := make(DependencyPath, 0, len(object.Path)+1)
			path = append(path, object.Path...)
			path = append(path, DependencyPathEntry{Property: value.Property, Optional: optional, Loc: value.Loc})
			return &ManualMemoDependency{Root: object.Root, Path: path, Loc: value.Loc}
		}
	case *LoadLocal:
		return manualMemoLoadDependency(value.Place, maybeDeps)
	case *LoadContext:
		return manualMemoLoadDependency(value.Place, maybeDeps)
	case *StoreLocal:
		// Value blocks rely on StoreLocal to populate their result, and
		// optional property chains are valid in dependency lists.
		lvalue := value.Lvalue.Place.Identifier
		aliased, ok := maybeDeps.Get(value.Value.Identifier.Id)
		if ok && aliased != nil && (lvalue.Name == nil || lvalue.Name.Kind != "named") {
			maybeDeps.Set(lvalue.Id, aliased)
			return aliased
		}
	}
	return nil
}

func manualMemoLoadDependency(place *Place, maybeDeps *JSMap[IdentifierId, *ManualMemoDependency]) *ManualMemoDependency {
	if source, ok := maybeDeps.Get(place.Identifier.Id); ok && source != nil {
		return source
	}
	if place.Identifier.Name != nil && place.Identifier.Name.Kind == "named" {
		return &ManualMemoDependency{
			Root: ManualMemoDependencyRoot{Kind: "NamedLocal", Value: CopyPlace(place), Constant: false},
			Path: DependencyPath{},
			Loc:  place.Loc,
		}
	}
	return nil
}

func manualMemoCollectTemporaries(instr *Instruction, env *Environment, sidemap *manualMemoSidemap) {
	lvalue := instr.Lvalue
	switch value := instr.Value.(type) {
	case *FunctionExpression:
		sidemap.functions.Set(lvalue.Identifier.Id, instr)
	case *LoadGlobal:
		global := env.GetGlobalDeclaration(value.Binding, value.Loc)
		var hookKind HookKind
		if global != nil {
			hookKind = GetHookKindForType(env, global)
		}
		if hookKind == HookKindUseMemo || hookKind == HookKindUseCallback {
			sidemap.manualMemos.Set(lvalue.Identifier.Id, manualMemoCallee{kind: string(hookKind), loadInstr: instr})
		} else if value.Binding.Name == "React" {
			sidemap.react.Add(lvalue.Identifier.Id)
		}
	case *PropertyLoad:
		if sidemap.react.Has(value.Object.Identifier.Id) && !value.Property.IsNumber {
			if property := value.Property.String; property == "useMemo" || property == "useCallback" {
				sidemap.manualMemos.Set(lvalue.Identifier.Id, manualMemoCallee{kind: property, loadInstr: instr})
			}
		}
	case *ArrayExpression:
		deps := make([]*Place, 0, len(value.Elements))
		allPlaces := true
		for _, e := range value.Elements {
			place, ok := e.(*Place)
			if !ok {
				allPlaces = false
				break
			}
			deps = append(deps, place)
		}
		if allPlaces {
			sidemap.maybeDepsLists.Set(lvalue.Identifier.Id, manualMemoDepsList{loc: value.Loc, deps: deps})
		}
	}
	maybeDep := CollectMaybeMemoDependencies(instr.Value, sidemap.maybeDeps, sidemap.optionals.Has(lvalue.Identifier.Id))
	// Named lvalues are not expected in this pass (unlike
	// ValidatePreservedManualMemoization).
	if maybeDep != nil {
		sidemap.maybeDeps.Set(lvalue.Identifier.Id, maybeDep)
	}
}

func manualMemoMakeMarkers(fnExpr *Place, env *Environment, depsList []*ManualMemoDependency, depsLoc *SourceLocation, memoDecl *Place, manualMemoId int) (*Instruction, *Instruction) {
	start := &Instruction{
		Id:     MakeInstructionId(0),
		Lvalue: CreateTemporaryPlace(env, fnExpr.Loc),
		Value: &StartMemoize{
			ManualMemoId: manualMemoId,
			// The dependency list of the source, not inferred dependencies.
			Deps:    depsList,
			DepsLoc: depsLoc,
			Loc:     fnExpr.Loc,
		},
		Loc: fnExpr.Loc,
	}
	finish := &Instruction{
		Id:     MakeInstructionId(0),
		Lvalue: CreateTemporaryPlace(env, fnExpr.Loc),
		Value: &FinishMemoize{
			ManualMemoId: manualMemoId,
			Decl:         CopyPlace(memoDecl),
			Loc:          fnExpr.Loc,
		},
		Loc: fnExpr.Loc,
	}
	return start, finish
}

// manualMemoReplacement is getManualMemoizationReplacement: useMemo(fn,
// deps) becomes a call of fn without arguments, which
// InlineImmediatelyInvokedFunctionExpressions later inlines, and
// useCallback(fn, deps) becomes a load of fn. The deps array and the hook
// load are left for dead code elimination.
func manualMemoReplacement(fn *Place, loc *SourceLocation, kind string) InstructionValue {
	if kind == "useMemo" {
		return &CallExpression{Callee: fn, Args: []Argument{}, Loc: loc}
	}
	return &LoadLocal{
		Place: &Place{Identifier: fn.Identifier, Effect: EffectUnknown, Reactive: false, Loc: loc},
		Loc:   loc,
	}
}

func manualMemoExtractArgs(instr *Instruction, args []Argument, kind string, sidemap *manualMemoSidemap, env *Environment) (fnPlace *Place, depsList []*ManualMemoDependency, depsLoc *SourceLocation, ok bool) {
	var first, second Argument
	if len(args) > 0 {
		first = args[0]
	}
	if len(args) > 1 {
		second = args[1]
	}
	fnPlace, isPlace := first.(*Place)
	if !isPlace {
		description := "The first argument to useMemo() must be a function that calculates a result to cache"
		message := "Expected a memoization function"
		if kind == "useCallback" {
			description = "The first argument to useCallback() must be a function to cache"
			message = "Expected a callback function"
		}
		env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategoryUseMemo,
			Reason:      "Expected a callback function to be passed to " + kind,
			Description: Str(description),
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: instr.Value.GetLoc(), Message: Str(message)}))
		return nil, nil, nil, false
	}
	if second == nil {
		return fnPlace, nil, nil, true
	}
	depsListPlace, depsIsPlace := second.(*Place)
	var maybeDepsList manualMemoDepsList
	found := false
	if depsIsPlace {
		maybeDepsList, found = sidemap.maybeDepsLists.Get(depsListPlace.Identifier.Id)
	}
	if !found {
		loc := instr.Loc
		if depsIsPlace {
			loc = depsListPlace.Loc
		}
		text := "Expected the dependency list for " + kind + " to be an array literal"
		env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategoryUseMemo,
			Reason:      text,
			Description: Str(text),
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc, Message: Str(text)}))
		return nil, nil, nil, false
	}
	depsList = []*ManualMemoDependency{}
	for _, dep := range maybeDepsList.deps {
		maybeDep, ok := sidemap.maybeDeps.Get(dep.Identifier.Id)
		if !ok || maybeDep == nil {
			text := "Expected the dependency list to be an array of simple expressions (e.g. `x`, `x.y.z`, `x?.y?.z`)"
			env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category:    ErrorCategoryUseMemo,
				Reason:      text,
				Description: Str(text),
			}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: dep.Loc, Message: Str(text)}))
		} else {
			depsList = append(depsList, maybeDep)
		}
	}
	return fnPlace, depsList, maybeDepsList.loc, true
}

// DropManualMemoization removes manual memoization with useMemo and
// useCallback, which it finds by tracking loads of globals and of
// properties of React (it runs before type inference). With validation
// enabled, it inserts StartMemoize and FinishMemoize markers around the
// memoized code for ValidatePreservedManualMemoization.
func DropManualMemoization(fn *HIRFunction) {
	config := fn.Env.Config
	isValidationEnabled := config.ValidatePreserveExistingMemoizationGuarantees ||
		config.ValidateNoSetStateInRender ||
		config.EnablePreserveExistingMemoizationGuarantees
	sidemap := &manualMemoSidemap{
		functions:      NewJSMap[IdentifierId, *Instruction](),
		manualMemos:    NewJSMap[IdentifierId, manualMemoCallee](),
		react:          NewJSSet[IdentifierId](),
		maybeDepsLists: NewJSMap[IdentifierId, manualMemoDepsList](),
		maybeDeps:      NewJSMap[IdentifierId, *ManualMemoDependency](),
		optionals:      manualMemoFindOptionalPlaces(fn),
	}
	nextManualMemoId := 0

	// Phase 1: replace the calls of useMemo and useCallback, and collect
	// the markers to insert when validation is enabled.
	queuedInserts := NewJSMap[InstructionId, *Instruction]()
	for _, block := range fn.Body.Blocks.All() {
		for i := 0; i < len(block.Instructions); i++ {
			instr := block.Instructions[i]
			var calleeId IdentifierId
			var args []Argument
			switch value := instr.Value.(type) {
			case *CallExpression:
				calleeId, args = value.Callee.Identifier.Id, value.Args
			case *MethodCall:
				calleeId, args = value.Property.Identifier.Id, value.Args
			default:
				manualMemoCollectTemporaries(instr, fn.Env, sidemap)
				continue
			}
			manualMemo, ok := sidemap.manualMemos.Get(calleeId)
			if !ok {
				continue
			}
			fnPlace, depsList, depsLoc, ok := manualMemoExtractArgs(instr, args, manualMemo.kind, sidemap, fn.Env)
			if !ok {
				continue
			}
			instr.Value = manualMemoReplacement(fnPlace, instr.Value.GetLoc(), manualMemo.kind)
			if !isValidationEnabled {
				continue
			}
			// Manual memoization of a function that is not inline is not
			// supported: the validation assumes that the source dependency
			// lists closely match the inferred dependencies, as the
			// exhaustive-deps rule checks only inline functions.
			if !sidemap.functions.Has(fnPlace.Identifier.Id) {
				text := "Expected the first argument to be an inline function expression"
				fn.Env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category:    ErrorCategoryUseMemo,
					Reason:      text,
					Description: Str(text),
					Suggestions: []CompilerSuggestion{},
				}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: fnPlace.Loc, Message: Str(text)}))
				continue
			}
			memoDecl := instr.Lvalue
			if manualMemo.kind != "useMemo" {
				memoDecl = &Place{Identifier: fnPlace.Identifier, Effect: EffectUnknown, Reactive: false, Loc: fnPlace.Loc}
			}
			startMarker, finishMarker := manualMemoMakeMarkers(fnPlace, fn.Env, depsList, depsLoc, memoDecl, nextManualMemoId)
			nextManualMemoId++
			// StartMemoize goes right after the load of the hook, so that
			// the temporaries of the inline function expression are
			// inside the markers.
			queuedInserts.Set(manualMemo.loadInstr.Id, startMarker)
			queuedInserts.Set(instr.Id, finishMarker)
		}
	}

	// Phase 2: insert the markers.
	if queuedInserts.Len() > 0 {
		hasChanges := false
		for _, block := range fn.Body.Blocks.All() {
			var nextInstructions []*Instruction
			started := false
			for i, instr := range block.Instructions {
				if insertInstr, ok := queuedInserts.Get(instr.Id); ok && insertInstr != nil {
					if !started {
						nextInstructions = append([]*Instruction{}, block.Instructions[:i]...)
						started = true
					}
					nextInstructions = append(nextInstructions, instr, insertInstr)
				} else if started {
					nextInstructions = append(nextInstructions, instr)
				}
			}
			if started {
				block.Instructions = nextInstructions
				hasChanges = true
			}
		}
		if hasChanges {
			MarkInstructionIds(fn.Body)
		}
	}
}

func manualMemoFindOptionalPlaces(fn *HIRFunction) *JSSet[IdentifierId] {
	optionals := NewJSSet[IdentifierId]()
	for _, block := range fn.Body.Blocks.All() {
		optionalTerminal, ok := block.Terminal.(*OptionalTerminal)
		if !ok || !optionalTerminal.Optional {
			continue
		}
		testBlock, _ := fn.Body.Blocks.Get(optionalTerminal.Test)
	loop:
		for {
			switch terminal := testBlock.Terminal.(type) {
			case *BranchTerminal:
				if terminal.Fallthrough == optionalTerminal.Fallthrough {
					consequent, _ := fn.Body.Blocks.Get(terminal.Consequent)
					if n := len(consequent.Instructions); n > 0 {
						if store, ok := consequent.Instructions[n-1].Value.(*StoreLocal); ok {
							optionals.Add(store.Value.Identifier.Id)
						}
					}
					break loop
				}
				testBlock, _ = fn.Body.Blocks.Get(terminal.Fallthrough)
			case *OptionalTerminal:
				testBlock, _ = fn.Body.Blocks.Get(terminal.Fallthrough)
			case *LogicalTerminal:
				testBlock, _ = fn.Body.Blocks.Get(terminal.Fallthrough)
			case *SequenceTerminal:
				testBlock, _ = fn.Body.Blocks.Get(terminal.Fallthrough)
			case *TernaryTerminal:
				testBlock, _ = fn.Body.Blocks.Get(terminal.Fallthrough)
			case *MaybeThrowTerminal:
				testBlock, _ = fn.Body.Blocks.Get(terminal.Continuation)
			default:
				Invariant(false, InvariantOptions{
					Reason:  "Unexpected terminal in optional",
					Message: Str("Unexpected " + terminal.TerminalKind() + " in optional"),
					Loc:     terminal.GetLoc(),
				})
			}
		}
	}
	return optionals
}
