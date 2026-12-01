package reactcompiler

import (
	"fmt"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// This file is Validation/ValidateExhaustiveDependencies.ts. Its DEBUG
// output (console.log of pretty-format) is not ported.

// exhaustiveDepsTemporary is a Temporary: a Global (Binding), a Local
// (Identifier, Path, Context, Loc) or an Aggregate (Dependencies, and Loc
// for the aggregate of an array literal, nil otherwise). Inferred
// dependencies are Globals and Locals. Sets of dependencies hold pointers,
// as upstream's sets hold objects by identity.
type exhaustiveDepsTemporary struct {
	kind         string
	binding      NonLocalBinding
	identifier   *Identifier
	path         DependencyPath
	context      bool
	loc          *SourceLocation
	dependencies *JSSet[*exhaustiveDepsTemporary]
}

func newExhaustiveDepsLocal(identifier *Identifier, path DependencyPath, context bool, loc *SourceLocation) *exhaustiveDepsTemporary {
	return &exhaustiveDepsTemporary{kind: "Local", identifier: identifier, path: path, context: context, loc: loc}
}

// exhaustiveDepsCallbacks are the callbacks of collectDependencies; nil
// for null.
type exhaustiveDepsCallbacks struct {
	onStartMemoize  func(value *StartMemoize, dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId])
	onFinishMemoize func(value *FinishMemoize, dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId])
	onEffect        func(inferred, manual *JSSet[*exhaustiveDepsTemporary], manualMemoLoc *SourceLocation)
}

// ValidateExhaustiveDependencies validates that the dependencies of manual
// memoization (useMemo, useCallback) are exhaustive and have no extra
// entries, so that automatic memoization does not change how often the
// value updates; with validateExhaustiveEffectDependencies other than
// "off", it does the same for the dependency arrays of effects. It
// compares the manual dependencies with the values the memoized function
// references: a value that is not reactive and of a stable type may be
// listed; any other value needs a manual dependency on it or on a prefix
// of its path; a manual dependency that matches no referenced value is
// extra.
func ValidateExhaustiveDependencies(fn *HIRFunction) {
	env := fn.Env
	reactive := collectReactiveIdentifiersHIR(fn)

	temporaries := NewJSMap[IdentifierId, *exhaustiveDepsTemporary]()
	for _, param := range fn.Params {
		place := argumentPlace(param)
		temporaries.Set(place.Identifier.Id, newExhaustiveDepsLocal(place.Identifier, DependencyPath{}, false, place.Loc))
	}
	var startMemo *StartMemoize

	onStartMemoize := func(value *StartMemoize, dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId]) {
		Invariant(startMemo == nil, InvariantOptions{Reason: "Unexpected nested memo calls", Loc: value.Loc})
		startMemo = value
		dependencies.Clear()
		locals.Clear()
	}
	onFinishMemoize := func(value *FinishMemoize, dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId]) {
		Invariant(startMemo != nil && startMemo.ManualMemoId == value.ManualMemoId, InvariantOptions{
			Reason: "Found FinishMemoize without corresponding StartMemoize",
			Loc:    value.Loc,
		})
		if env.Config.ValidateExhaustiveMemoizationDependencies {
			exhaustiveDepsVisitCandidateDependency(value.Decl, temporaries, dependencies, locals)
			inferred := dependencies.Values()

			manual := startMemo.Deps
			if manual == nil {
				manual = []*ManualMemoDependency{}
			}
			diagnostic := exhaustiveDepsValidateDependencies(inferred, manual, reactive, startMemo.DepsLoc, ErrorCategoryMemoDependencies, "all")
			if diagnostic != nil {
				fn.Env.RecordError(diagnostic)
				startMemo.HasInvalidDeps = true
			}
		}

		dependencies.Clear()
		locals.Clear()
		startMemo = nil
	}

	exhaustiveDepsCollectDependencies(fn, temporaries, &exhaustiveDepsCallbacks{
		onStartMemoize:  onStartMemoize,
		onFinishMemoize: onFinishMemoize,
		onEffect: func(inferred, manual *JSSet[*exhaustiveDepsTemporary], manualMemoLoc *SourceLocation) {
			if env.Config.ValidateExhaustiveEffectDependencies == "off" {
				return
			}
			manualDeps := []*ManualMemoDependency{}
			for dep := range manual.All() {
				if dep.kind == "Local" {
					manualDeps = append(manualDeps, &ManualMemoDependency{
						Root: ManualMemoDependencyRoot{
							Kind:     "NamedLocal",
							Constant: false,
							Value: &Place{
								Effect:     EffectRead,
								Identifier: dep.identifier,
								Loc:        dep.loc,
								Reactive:   reactive.Has(dep.identifier.Id),
							},
						},
						Path: dep.path,
						Loc:  dep.loc,
					})
				} else {
					manualDeps = append(manualDeps, &ManualMemoDependency{
						Root: ManualMemoDependencyRoot{Kind: "Global", IdentifierName: dep.binding.Name},
						Path: DependencyPath{},
						Loc:  GeneratedSource,
					})
				}
			}
			// The option is always a string, so the report mode is the
			// option's value.
			effectReportMode := env.Config.ValidateExhaustiveEffectDependencies
			diagnostic := exhaustiveDepsValidateDependencies(inferred.Values(), manualDeps, reactive, manualMemoLoc, ErrorCategoryEffectExhaustiveDependencies, effectReportMode)
			if diagnostic != nil {
				fn.Env.RecordError(diagnostic)
			}
		},
	}, false)
}

var exhaustiveDepsCollator = collate.New(language.English)

// exhaustiveDepsLocaleCompare is String.prototype.localeCompare without a
// locale.
func exhaustiveDepsLocaleCompare(a, b string) int {
	return exhaustiveDepsCollator.CompareString(a, b)
}

func exhaustiveDepsValidateDependencies(
	inferred []*exhaustiveDepsTemporary,
	manualDependencies []*ManualMemoDependency,
	reactive *JSSet[IdentifierId],
	manualMemoLoc *SourceLocation,
	category ErrorCategory,
	exhaustiveDepsReportMode string,
) *CompilerDiagnostic {
	// Sort the dependencies by name and path, shorter and non-optional
	// paths first.
	exhaustiveDepsV8Sort(inferred, func(a, b *exhaustiveDepsTemporary) int {
		if a.kind == "Global" && b.kind == "Global" {
			return exhaustiveDepsLocaleCompare(a.binding.Name, b.binding.Name)
		} else if a.kind == "Local" && b.kind == "Local" {
			Invariant(a.identifier.Name != nil && a.identifier.Name.Kind == "named" &&
				b.identifier.Name != nil && b.identifier.Name.Kind == "named", InvariantOptions{
				Reason: "Expected dependencies to be named variables",
				Loc:    a.loc,
			})
			if a.identifier.Id != b.identifier.Id {
				return exhaustiveDepsLocaleCompare(a.identifier.Name.Value, b.identifier.Name.Value)
			}
			if len(a.path) != len(b.path) {
				return len(a.path) - len(b.path)
			}
			for i := range a.path {
				aProperty, bProperty := a.path[i], b.path[i]
				aOptional, bOptional := 1, 1
				if aProperty.Optional {
					aOptional = 0
				}
				if bProperty.Optional {
					bOptional = 0
				}
				if aOptional != bOptional {
					return aOptional - bOptional
				} else if !PropertyLiteralEquals(aProperty.Property, bProperty.Property) {
					return exhaustiveDepsLocaleCompare(aProperty.Property.Text(), bProperty.Property.Text())
				}
			}
			return 0
		} else {
			aName, bName := exhaustiveDepsName(a), exhaustiveDepsName(b)
			if aName != nil && bName != nil {
				return exhaustiveDepsLocaleCompare(*aName, *bName)
			}
			return 0
		}
	})
	// Remove redundant inferred dependencies. The predicate reads the
	// array that RetainWhere compacts in place, as upstream's does.
	RetainWhere(&inferred, func(dep *exhaustiveDepsTemporary, ix int) bool {
		match := -1
		for i, prevDep := range inferred {
			if exhaustiveDepsIsEqualTemporary(prevDep, dep) ||
				(prevDep.kind == "Local" && dep.kind == "Local" &&
					prevDep.identifier.Id == dep.identifier.Id && IsSubPath(prevDep.path, dep.path)) {
				match = i
				break
			}
		}
		return match == -1 || match >= ix
	})

	matched := NewJSSet[*ManualMemoDependency]()
	var missing []*exhaustiveDepsTemporary
	var extra []*ManualMemoDependency
	for _, inferredDependency := range inferred {
		if inferredDependency.kind == "Global" {
			for _, manualDependency := range manualDependencies {
				if manualDependency.Root.Kind == "Global" && manualDependency.Root.IdentifierName == inferredDependency.binding.Name {
					matched.Add(manualDependency)
					extra = append(extra, manualDependency)
				}
			}
			continue
		}
		Invariant(inferredDependency.kind == "Local", InvariantOptions{Reason: "Unexpected function dependency", Loc: inferredDependency.loc})
		// Functions returned by useEffectEvent are not valid dependencies.
		if IsEffectEventFunctionType(inferredDependency.identifier) {
			continue
		}
		hasMatchingManualDependency := false
		for _, manualDependency := range manualDependencies {
			if manualDependency.Root.Kind == "NamedLocal" &&
				manualDependency.Root.Value.Identifier.Id == inferredDependency.identifier.Id &&
				(AreEqualPaths(manualDependency.Path, inferredDependency.path) ||
					IsSubPathIgnoringOptionals(manualDependency.Path, inferredDependency.path)) {
				hasMatchingManualDependency = true
				matched.Add(manualDependency)
			}
		}
		if hasMatchingManualDependency || exhaustiveDepsIsOptionalDependency(inferredDependency, reactive) {
			continue
		}
		missing = append(missing, inferredDependency)
	}

	for _, dep := range manualDependencies {
		if matched.Has(dep) {
			continue
		}
		if dep.Root.Kind == "NamedLocal" && dep.Root.Constant {
			Invariant(!dep.Root.Value.Reactive && IsPrimitiveType(dep.Root.Value.Identifier), InvariantOptions{
				Reason: "Expected constant-folded dependency to be non-reactive",
				Loc:    dep.Root.Value.Loc,
			})
			// A constant primitive can be constant-folded, so no LoadLocal
			// of it remains in the memoized function.
			continue
		}
		extra = append(extra, dep)
	}

	filteredMissing := missing
	if exhaustiveDepsReportMode == "extra-only" {
		filteredMissing = nil
	}
	filteredExtra := extra
	if exhaustiveDepsReportMode == "missing-only" {
		filteredExtra = nil
	}

	if len(filteredMissing) == 0 && len(filteredExtra) == 0 {
		return nil
	}
	var suggestion *CompilerSuggestion
	if manualMemoLoc != nil && !manualMemoLoc.IsGenerated() && manualMemoLoc.Start.HasIndex && manualMemoLoc.End.HasIndex {
		var printed []string
		for _, dep := range inferred {
			if dep.kind == "Local" && !exhaustiveDepsIsOptionalDependency(dep, reactive) && !IsEffectEventFunctionType(dep.identifier) {
				printed = append(printed, exhaustiveDepsPrintInferredDependency(dep))
			}
		}
		suggestion = &CompilerSuggestion{
			Description: "Update dependencies",
			Range:       [2]int{manualMemoLoc.Start.Index, manualMemoLoc.End.Index},
			Op:          CompilerSuggestionReplace,
			Text:        "[" + strings.Join(printed, ", ") + "]",
		}
	}
	diagnostic := exhaustiveDepsCreateDiagnostic(category, len(filteredMissing) != 0, len(filteredExtra) != 0, suggestion)
	for _, dep := range filteredMissing {
		reactiveStableValueHint := ""
		if IsStableType(dep.identifier) {
			reactiveStableValueHint = `. Refs, setState functions, and other "stable" values generally do not need to be added ` +
				"as dependencies, but this variable may change over time to point to different values"
		}
		diagnostic.WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailError,
			Message: Str(fmt.Sprintf("Missing dependency `%s`%s", exhaustiveDepsPrintInferredDependency(dep), reactiveStableValueHint)),
			Loc:     dep.loc,
		})
	}
	for _, dep := range filteredExtra {
		loc := dep.Loc
		if loc == nil {
			loc = manualMemoLoc
		}
		if dep.Root.Kind == "Global" {
			diagnostic.WithDetails(CompilerDiagnosticDetail{
				Kind: DiagnosticDetailError,
				Message: Str(fmt.Sprintf("Unnecessary dependency `%s`. ", exhaustiveDepsPrintManualMemoDependency(dep)) +
					"Values declared outside of a component/hook should not be listed as " +
					"dependencies as the component will not re-render if they change"),
				Loc: loc,
			})
			continue
		}
		root := dep.Root.Value
		var matchingInferred *exhaustiveDepsTemporary
		for _, inferredDep := range inferred {
			if inferredDep.kind == "Local" && inferredDep.identifier.Id == root.Identifier.Id &&
				IsSubPathIgnoringOptionals(inferredDep.path, dep.Path) {
				matchingInferred = inferredDep
				break
			}
		}
		if matchingInferred != nil && IsEffectEventFunctionType(matchingInferred.identifier) {
			diagnostic.WithDetails(CompilerDiagnosticDetail{
				Kind: DiagnosticDetailError,
				Message: Str("Functions returned from `useEffectEvent` must not be included in the dependency array. " +
					fmt.Sprintf("Remove `%s` from the dependencies.", exhaustiveDepsPrintManualMemoDependency(dep))),
				Loc: loc,
			})
		} else if matchingInferred != nil && !exhaustiveDepsIsOptionalDependency(matchingInferred, reactive) {
			diagnostic.WithDetails(CompilerDiagnosticDetail{
				Kind: DiagnosticDetailError,
				Message: Str(fmt.Sprintf("Overly precise dependency `%s`, ", exhaustiveDepsPrintManualMemoDependency(dep)) +
					fmt.Sprintf("use `%s` instead", exhaustiveDepsPrintInferredDependency(matchingInferred))),
				Loc: loc,
			})
		} else {
			// The dependency matches nothing that the function references,
			// or an optional dependency, which is not suggested.
			diagnostic.WithDetails(CompilerDiagnosticDetail{
				Kind:    DiagnosticDetailError,
				Message: Str(fmt.Sprintf("Unnecessary dependency `%s`", exhaustiveDepsPrintManualMemoDependency(dep))),
				Loc:     loc,
			})
		}
	}
	if suggestion != nil {
		diagnostic.WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailHint,
			Message: Str(fmt.Sprintf("Inferred dependencies: `%s`", suggestion.Text)),
		})
	}
	return diagnostic
}

// exhaustiveDepsName is the name of a Global or the name of a Local's
// identifier, nil when it has none.
func exhaustiveDepsName(dep *exhaustiveDepsTemporary) *string {
	if dep.kind == "Global" {
		return &dep.binding.Name
	}
	if dep.identifier.Name == nil {
		return nil
	}
	return &dep.identifier.Name.Value
}

func exhaustiveDepsAddDependency(dep *exhaustiveDepsTemporary, dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId]) {
	switch {
	case dep.kind == "Aggregate":
		for x := range dep.dependencies.All() {
			exhaustiveDepsAddDependency(x, dependencies, locals)
		}
	case dep.kind == "Global":
		dependencies.Add(dep)
	case !locals.Has(dep.identifier.Id):
		dependencies.Add(dep)
	}
}

func exhaustiveDepsVisitCandidateDependency(place *Place, temporaries *JSMap[IdentifierId, *exhaustiveDepsTemporary], dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId]) {
	if dep, ok := temporaries.Get(place.Identifier.Id); ok && dep != nil {
		exhaustiveDepsAddDependency(dep, dependencies, locals)
	}
}

// exhaustiveDepsCollectDependencies returns the dependencies of a function
// on its outer context. A dependency is taken the first time an outer
// variable is referenced; a LoadLocal or LoadContext stores it in a
// temporary, which becomes a dependency when it is used as an operand.
// The local variables the function creates are tracked, and later
// references to them are not dependencies. For a function expression, the
// dependencies of its body are collected first, without regard to which
// of them are locals of the outer function; those that are not are then
// dependencies of the outer function. For a component or hook the result
// holds only globals; the callbacks see the dependencies within manual
// memoization and effects.
func exhaustiveDepsCollectDependencies(fn *HIRFunction, temporaries *JSMap[IdentifierId, *exhaustiveDepsTemporary], callbacks *exhaustiveDepsCallbacks, isFunctionExpression bool) *exhaustiveDepsTemporary {
	optionals := exhaustiveDepsFindOptionalPlaces(fn)
	locals := NewJSSet[IdentifierId]()
	if isFunctionExpression {
		for _, param := range fn.Params {
			locals.Add(argumentPlace(param).Identifier.Id)
		}
	}

	dependencies := NewJSSet[*exhaustiveDepsTemporary]()
	visit := func(place *Place) {
		exhaustiveDepsVisitCandidateDependency(place, temporaries, dependencies, locals)
	}
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			var deps []*exhaustiveDepsTemporary
			for _, operand := range phi.Operands.All() {
				dep, ok := temporaries.Get(operand.Identifier.Id)
				if !ok || dep == nil {
					continue
				}
				if dep.kind == "Aggregate" {
					deps = append(deps, dep.dependencies.Values()...)
				} else {
					deps = append(deps, dep)
				}
			}
			switch len(deps) {
			case 0:
			case 1:
				temporaries.Set(phi.Place.Identifier.Id, deps[0])
			default:
				temporaries.Set(phi.Place.Identifier.Id, &exhaustiveDepsTemporary{
					kind:         "Aggregate",
					dependencies: NewJSSet(deps...),
				})
			}
		}

		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *LoadGlobal:
				temporaries.Set(lvalue.Identifier.Id, &exhaustiveDepsTemporary{kind: "Global", binding: value.Binding})
			case *LoadContext:
				exhaustiveDepsLoad(temporaries, locals, lvalue, value.Place)
			case *LoadLocal:
				exhaustiveDepsLoad(temporaries, locals, lvalue, value.Place)
			case *DeclareLocal:
				place := value.Lvalue.Place
				temporaries.Set(place.Identifier.Id, newExhaustiveDepsLocal(place.Identifier, DependencyPath{}, false, place.Loc))
				locals.Add(place.Identifier.Id)
			case *StoreLocal:
				place := value.Lvalue.Place
				if place.Identifier.Name == nil {
					if temp, ok := temporaries.Get(value.Value.Identifier.Id); ok && temp != nil {
						temporaries.Set(place.Identifier.Id, temp)
					}
					break
				}
				visit(value.Value)
				if value.Lvalue.Kind != InstructionKindReassign {
					temporaries.Set(place.Identifier.Id, newExhaustiveDepsLocal(place.Identifier, DependencyPath{}, false, place.Loc))
					locals.Add(place.Identifier.Id)
				}
			case *DeclareContext:
				place := value.Lvalue.Place
				temporaries.Set(place.Identifier.Id, newExhaustiveDepsLocal(place.Identifier, DependencyPath{}, true, place.Loc))
			case *StoreContext:
				visit(value.Value)
				if value.Lvalue.Kind != InstructionKindReassign {
					place := value.Lvalue.Place
					temporaries.Set(place.Identifier.Id, newExhaustiveDepsLocal(place.Identifier, DependencyPath{}, true, place.Loc))
					locals.Add(place.Identifier.Id)
				}
			case *Destructure:
				visit(value.Value)
				if value.Lvalue.Kind != InstructionKindReassign {
					for lv := range EachInstructionValueLValue(value) {
						temporaries.Set(lv.Identifier.Id, newExhaustiveDepsLocal(lv.Identifier, DependencyPath{}, false, lv.Loc))
						locals.Add(lv.Identifier.Id)
					}
				}
			case *PropertyLoad:
				if value.Property.IsNumber || (IsUseRefType(value.Object.Identifier) && value.Property.String == "current") {
					visit(value.Object)
					break
				}
				object, ok := temporaries.Get(value.Object.Identifier.Id)
				if ok && object != nil && object.kind == "Local" {
					optional, _ := optionals.Get(value.Object.Identifier.Id)
					path := make(DependencyPath, 0, len(object.path)+1)
					path = append(path, object.path...)
					path = append(path, DependencyPathEntry{Optional: optional, Property: value.Property, Loc: value.Loc})
					temporaries.Set(lvalue.Identifier.Id, newExhaustiveDepsLocal(object.identifier, path, object.context, value.Loc))
				}
			case *FunctionExpression:
				exhaustiveDepsFunction(value.LoweredFunc.Func, temporaries, dependencies, locals, lvalue)
			case *ObjectMethod:
				exhaustiveDepsFunction(value.LoweredFunc.Func, temporaries, dependencies, locals, lvalue)
			case *StartMemoize:
				if callbacks != nil && callbacks.onStartMemoize != nil {
					callbacks.onStartMemoize(value, dependencies, locals)
				}
			case *FinishMemoize:
				if callbacks != nil && callbacks.onFinishMemoize != nil {
					callbacks.onFinishMemoize(value, dependencies, locals)
				}
			case *ArrayExpression:
				arrayDeps := NewJSSet[*exhaustiveDepsTemporary]()
				for _, item := range value.Elements {
					var place *Place
					switch item := item.(type) {
					case *Hole:
						continue
					case *Place:
						place = item
					case *SpreadPattern:
						place = item.Place
					}
					// Visited once with other sets to record the manual
					// dependencies, and once as usual to carry the inferred
					// dependencies upward.
					exhaustiveDepsVisitCandidateDependency(place, temporaries, arrayDeps, NewJSSet[IdentifierId]())
					visit(place)
				}
				temporaries.Set(lvalue.Identifier.Id, &exhaustiveDepsTemporary{kind: "Aggregate", dependencies: arrayDeps, loc: value.Loc})
			case *CallExpression:
				exhaustiveDepsCall(value, value.Callee, nil, value.Args, temporaries, callbacks, visit)
			case *MethodCall:
				exhaustiveDepsCall(value, value.Property, value.Property, value.Args, temporaries, callbacks, visit)
			default:
				for operand := range EachInstructionValueOperand(value) {
					visit(operand)
				}
				for lv := range EachInstructionLValue(instr) {
					locals.Add(lv.Identifier.Id)
				}
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			if optionals.Has(operand.Identifier.Id) {
				continue
			}
			visit(operand)
		}
	}
	return &exhaustiveDepsTemporary{kind: "Aggregate", dependencies: dependencies}
}

func exhaustiveDepsLoad(temporaries *JSMap[IdentifierId, *exhaustiveDepsTemporary], locals *JSSet[IdentifierId], lvalue, place *Place) {
	temp, ok := temporaries.Get(place.Identifier.Id)
	if !ok || temp == nil {
		return
	}
	if temp.kind == "Local" {
		local := *temp
		local.loc = place.Loc
		temporaries.Set(lvalue.Identifier.Id, &local)
	} else {
		temporaries.Set(lvalue.Identifier.Id, temp)
	}
	if locals.Has(place.Identifier.Id) {
		locals.Add(lvalue.Identifier.Id)
	}
}

func exhaustiveDepsFunction(inner *HIRFunction, temporaries *JSMap[IdentifierId, *exhaustiveDepsTemporary], dependencies *JSSet[*exhaustiveDepsTemporary], locals *JSSet[IdentifierId], lvalue *Place) {
	functionDeps := exhaustiveDepsCollectDependencies(inner, temporaries, nil, true)
	temporaries.Set(lvalue.Identifier.Id, functionDeps)
	exhaustiveDepsAddDependency(functionDeps, dependencies, locals)
}

// exhaustiveDepsCall handles a CallExpression or a MethodCall (whose
// property is skipped among the operands): the dependencies of an effect
// hook's callback and dependency array go to onEffect.
func exhaustiveDepsCall(value InstructionValue, receiver, skipped *Place, args []Argument, temporaries *JSMap[IdentifierId, *exhaustiveDepsTemporary], callbacks *exhaustiveDepsCallbacks, visit func(*Place)) {
	if callbacks != nil && callbacks.onEffect != nil && IsEffectHook(receiver.Identifier) && len(args) >= 2 {
		fnArg, fnOk := args[0].(*Place)
		depsArg, depsOk := args[1].(*Place)
		if fnOk && depsOk {
			fnDeps, _ := temporaries.Get(fnArg.Identifier.Id)
			manualDeps, _ := temporaries.Get(depsArg.Identifier.Id)
			if fnDeps != nil && fnDeps.kind == "Aggregate" && manualDeps != nil && manualDeps.kind == "Aggregate" {
				callbacks.onEffect(fnDeps.dependencies, manualDeps.dependencies, manualDeps.loc)
			}
		}
	}
	for operand := range EachInstructionValueOperand(value) {
		if skipped != nil && operand.Identifier.Id == skipped.Identifier.Id {
			continue
		}
		visit(operand)
	}
}

func exhaustiveDepsPrintPath(path DependencyPath) string {
	var b strings.Builder
	for _, p := range path {
		if p.Optional {
			b.WriteString("?")
		}
		b.WriteString(".")
		b.WriteString(p.Property.Text())
	}
	return b.String()
}

func exhaustiveDepsPrintInferredDependency(dep *exhaustiveDepsTemporary) string {
	if dep.kind == "Global" {
		return dep.binding.Name
	}
	Invariant(dep.identifier.Name != nil && dep.identifier.Name.Kind == "named", InvariantOptions{
		Reason: "Expected dependencies to be named variables",
		Loc:    dep.loc,
	})
	return dep.identifier.Name.Value + exhaustiveDepsPrintPath(dep.path)
}

func exhaustiveDepsPrintManualMemoDependency(dep *ManualMemoDependency) string {
	var identifierName string
	if dep.Root.Kind == "Global" {
		identifierName = dep.Root.IdentifierName
	} else {
		name := dep.Root.Value.Identifier.Name
		Invariant(name != nil && name.Kind == "named", InvariantOptions{
			Reason: "Expected manual dependencies to be named variables",
			Loc:    dep.Root.Value.Loc,
		})
		identifierName = name.Value
	}
	return identifierName + exhaustiveDepsPrintPath(dep.Path)
}

func exhaustiveDepsIsEqualTemporary(a, b *exhaustiveDepsTemporary) bool {
	switch a.kind {
	case "Global":
		return b.kind == "Global" && a.binding.Name == b.binding.Name
	case "Local":
		return b.kind == "Local" && a.identifier.Id == b.identifier.Id && AreEqualPaths(a.path, b.path)
	}
	return false
}

func collectReactiveIdentifiersHIR(fn *HIRFunction) *JSSet[IdentifierId] {
	reactive := NewJSSet[IdentifierId]()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			for lvalue := range EachInstructionLValue(instr) {
				if lvalue.Reactive {
					reactive.Add(lvalue.Identifier.Id)
				}
			}
			for operand := range EachInstructionValueOperand(instr.Value) {
				if operand.Reactive {
					reactive.Add(operand.Identifier.Id)
				}
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			if operand.Reactive {
				reactive.Add(operand.Identifier.Id)
			}
		}
	}
	return reactive
}

// exhaustiveDepsOptionalNull stands for null in the queue of
// exhaustiveDepsFindOptionalPlaces, whose other entries are booleans.
type exhaustiveDepsOptional int8

const (
	exhaustiveDepsOptionalFalse exhaustiveDepsOptional = iota
	exhaustiveDepsOptionalTrue
	exhaustiveDepsOptionalNull
)

func exhaustiveDepsOptionalOf(b bool) exhaustiveDepsOptional {
	if b {
		return exhaustiveDepsOptionalTrue
	}
	return exhaustiveDepsOptionalFalse
}

// exhaustiveDepsFindOptionalPlaces is findOptionalPlaces: the test places
// of the branches of optional chains, and the values the chains store,
// with whether the access is optional.
func exhaustiveDepsFindOptionalPlaces(fn *HIRFunction) *JSMap[IdentifierId, bool] {
	optionals := NewJSMap[IdentifierId, bool]()
	visited := NewJSSet[BlockId]()
	for _, block := range fn.Body.Blocks.All() {
		if visited.Has(block.Id) {
			continue
		}
		optionalTerminal, ok := block.Terminal.(*OptionalTerminal)
		if !ok {
			continue
		}
		visited.Add(block.Id)
		testBlock, _ := fn.Body.Blocks.Get(optionalTerminal.Test)
		queue := []exhaustiveDepsOptional{exhaustiveDepsOptionalOf(optionalTerminal.Optional)}
	loop:
		for {
			visited.Add(testBlock.Id)
			switch terminal := testBlock.Terminal.(type) {
			case *BranchTerminal:
				Invariant(len(queue) > 0, InvariantOptions{
					Reason: "Expected an optional value for each optional test condition",
					Loc:    terminal.Test.Loc,
				})
				isOptional := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				if isOptional != exhaustiveDepsOptionalNull {
					optionals.Set(terminal.Test.Identifier.Id, isOptional == exhaustiveDepsOptionalTrue)
				}
				if terminal.Fallthrough == optionalTerminal.Fallthrough {
					consequent, _ := fn.Body.Blocks.Get(terminal.Consequent)
					if n := len(consequent.Instructions); n > 0 {
						if store, ok := consequent.Instructions[n-1].Value.(*StoreLocal); ok && isOptional != exhaustiveDepsOptionalNull {
							optionals.Set(store.Value.Identifier.Id, isOptional == exhaustiveDepsOptionalTrue)
						}
					}
					break loop
				}
				testBlock, _ = fn.Body.Blocks.Get(terminal.Fallthrough)
			case *OptionalTerminal:
				queue = append(queue, exhaustiveDepsOptionalOf(terminal.Optional))
				testBlock, _ = fn.Body.Blocks.Get(terminal.Test)
			case *LogicalTerminal:
				queue = append(queue, exhaustiveDepsOptionalNull)
				testBlock, _ = fn.Body.Blocks.Get(terminal.Test)
			case *TernaryTerminal:
				queue = append(queue, exhaustiveDepsOptionalNull)
				testBlock, _ = fn.Body.Blocks.Get(terminal.Test)
			case *SequenceTerminal:
				// No branch terminal corresponds to a sequence, so nothing
				// is queued.
				testBlock, _ = fn.Body.Blocks.Get(terminal.Block)
			case *MaybeThrowTerminal:
				testBlock, _ = fn.Body.Blocks.Get(terminal.Continuation)
			default:
				Invariant(false, InvariantOptions{
					Reason:  "Unexpected terminal in optional",
					Message: Str(fmt.Sprintf("Unexpected %s in optional", terminal.TerminalKind())),
					Loc:     terminal.GetLoc(),
				})
			}
		}
		Invariant(len(queue) == 0, InvariantOptions{
			Reason: "Expected a matching number of conditional blocks and branch points",
			Loc:    block.Terminal.GetLoc(),
		})
	}
	return optionals
}

func exhaustiveDepsIsOptionalDependency(inferredDependency *exhaustiveDepsTemporary, reactive *JSSet[IdentifierId]) bool {
	return !reactive.Has(inferredDependency.identifier.Id) &&
		(IsStableType(inferredDependency.identifier) || IsPrimitiveType(inferredDependency.identifier))
}

func exhaustiveDepsCreateDiagnostic(category ErrorCategory, hasMissing, hasExtra bool, suggestion *CompilerSuggestion) *CompilerDiagnostic {
	joinMissingExtraDetail := func(missingString, extraString, joinStr string) string {
		var parts []string
		if hasMissing {
			parts = append(parts, missingString)
		}
		if hasExtra {
			parts = append(parts, extraString)
		}
		return strings.Join(parts, joinStr)
	}

	var reason, description string
	switch category {
	case ErrorCategoryMemoDependencies:
		reason = fmt.Sprintf("Found %s memoization dependencies", joinMissingExtraDetail("missing", "extra", "/"))
		description = joinMissingExtraDetail(
			"Missing dependencies can cause a value to update less often than it should, resulting in stale UI",
			"Extra dependencies can cause a value to update more often than it should, resulting in performance"+
				" problems such as excessive renders or effects firing too often",
			". ",
		)
	case ErrorCategoryEffectExhaustiveDependencies:
		reason = fmt.Sprintf("Found %s effect dependencies", joinMissingExtraDetail("missing", "extra", "/"))
		description = joinMissingExtraDetail(
			"Missing dependencies can cause an effect to fire less often than it should",
			"Extra dependencies can cause an effect to fire more often than it should, resulting"+
				" in performance problems such as excessive renders and side effects",
			". ",
		)
	default:
		Invariant(false, InvariantOptions{Reason: fmt.Sprintf("Unexpected error category: %s", category), Loc: GeneratedSource})
	}

	var suggestions []CompilerSuggestion
	if suggestion != nil {
		suggestions = []CompilerSuggestion{*suggestion}
	}
	return NewCompilerDiagnostic(CompilerDiagnosticOptions{
		Category:    category,
		Reason:      reason,
		Description: Str(description),
		Suggestions: suggestions,
	})
}

// IsEffectHook reports whether an identifier is useEffect,
// useLayoutEffect or useInsertionEffect.
func IsEffectHook(identifier *Identifier) bool {
	return IsUseEffectHookType(identifier) || IsUseLayoutEffectHookType(identifier) || IsUseInsertionEffectHookType(identifier)
}

// exhaustiveDepsV8Sort sorts items as V8's Array.prototype.sort does:
// up to 7 items by binary insertion; up to 63 items by extending the
// first run (ascending, or strictly descending and then reversed) by
// binary insertion. The order of the comparisons matters here, since the
// comparison can throw an invariant, and the result differs from other
// stable sorts for comparisons that are not consistent. Longer lists use
// a stable merge sort.
func exhaustiveDepsV8Sort[T any](items []T, compare func(a, b T) int) {
	n := len(items)
	if n < 2 {
		return
	}
	if n >= 64 {
		exhaustiveDepsMergeSort(items, compare)
		return
	}
	if n <= 7 {
		exhaustiveDepsBinaryInsertionSort(items, 1, compare)
		return
	}
	runLength := 2
	descending := compare(items[1], items[0]) < 0
	for idx := 2; idx < n; idx++ {
		order := compare(items[idx], items[idx-1])
		if descending {
			if order >= 0 {
				break
			}
		} else if order < 0 {
			break
		}
		runLength++
	}
	if descending {
		for i, j := 0, runLength-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	exhaustiveDepsBinaryInsertionSort(items, runLength, compare)
}

func exhaustiveDepsBinaryInsertionSort[T any](items []T, start int, compare func(a, b T) int) {
	for ; start < len(items); start++ {
		left, right := 0, start
		pivot := items[start]
		for left < right {
			mid := left + ((right - left) >> 1)
			if compare(pivot, items[mid]) < 0 {
				right = mid
			} else {
				left = mid + 1
			}
		}
		copy(items[left+1:start+1], items[left:start])
		items[left] = pivot
	}
}

func exhaustiveDepsMergeSort[T any](items []T, compare func(a, b T) int) {
	if len(items) < 2 {
		return
	}
	mid := len(items) / 2
	left := append([]T(nil), items[:mid]...)
	right := append([]T(nil), items[mid:]...)
	exhaustiveDepsMergeSort(left, compare)
	exhaustiveDepsMergeSort(right, compare)
	i, j, k := 0, 0, 0
	for i < len(left) && j < len(right) {
		if compare(right[j], left[i]) < 0 {
			items[k] = right[j]
			j++
		} else {
			items[k] = left[i]
			i++
		}
		k++
	}
	k += copy(items[k:], left[i:])
	copy(items[k:], right[j:])
}
