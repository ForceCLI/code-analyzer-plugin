package reactcompiler

import "strings"

// This file is Validation/ValidatePreservedManualMemoization.ts.

// ValidatePreservedManualMemoization checks that the compiled function
// keeps the memoization of each useMemo and useCallback of the source: that
// the dependencies inferred for the scopes in the memoized block match the
// ones the source lists, that no dependency is still being created when the
// block starts, and that the memoized value is in a scope.
func ValidatePreservedManualMemoization(fn *ReactiveFunction) {
	state := &validatePreservedManualMemoizationState{env: fn.Env}
	v := &validatePreservedManualMemoizationVisitor{
		scopes:       map[ScopeId]bool{},
		prunedScopes: map[ScopeId]bool{},
		temporaries:  NewJSMap[IdentifierId, *ManualMemoDependency](),
	}
	v.SetSelf(v)
	VisitReactiveFunction[*validatePreservedManualMemoizationState](fn, v, state)
}

// validatePreservedManualMemoizationBlockState is the state of the manual
// memoization block being visited.
type validatePreservedManualMemoizationBlockState struct {
	// reassignments holds the values assigned to each reassigned
	// temporary: inlining a useMemo declares a let and assigns it once per
	// return statement.
	reassignments *JSMap[DeclarationId, *JSSet[*Identifier]]
	// loc is the location of the source's memoization, for the errors.
	loc *SourceLocation
	// decls holds the values declared in the block, which may be
	// dependencies of the block's scopes without being in the source's
	// list.
	decls map[DeclarationId]bool
	// depsFromSource is the dependency list of the source, nil for null.
	depsFromSource []*ManualMemoDependency
	manualMemoId   int
}

type validatePreservedManualMemoizationState struct {
	env *Environment
	// manualMemoState is nil for null.
	manualMemoState *validatePreservedManualMemoizationBlockState
}

func validatePreservedManualMemoizationPrettyPrintScopeDependency(val *ReactiveScopeDependency) string {
	rootStr := "[unnamed]"
	if val.Identifier.Name != nil && val.Identifier.Name.Kind == "named" {
		rootStr = val.Identifier.Name.Value
	}
	return rootStr + printDependencyPath(val.Path)
}

// validatePreservedManualMemoizationCompareResult is CompareDependencyResult;
// a greater value is a worse difference.
type validatePreservedManualMemoizationCompareResult int

const (
	validatePreservedManualMemoizationOk validatePreservedManualMemoizationCompareResult = iota
	validatePreservedManualMemoizationRootDifference
	validatePreservedManualMemoizationPathDifference
	validatePreservedManualMemoizationSubpath
	validatePreservedManualMemoizationRefAccessDifference
)

func validatePreservedManualMemoizationResultDescription(result validatePreservedManualMemoizationCompareResult) string {
	switch result {
	case validatePreservedManualMemoizationOk:
		return "Dependencies equal"
	case validatePreservedManualMemoizationRootDifference, validatePreservedManualMemoizationPathDifference:
		return "Inferred different dependency than source"
	case validatePreservedManualMemoizationRefAccessDifference:
		return "Differences in ref.current access"
	case validatePreservedManualMemoizationSubpath:
		return "Inferred less specific property than source"
	}
	return ""
}

func validatePreservedManualMemoizationPathHasCurrent(path DependencyPath) bool {
	for _, token := range path {
		if !token.Property.IsNumber && token.Property.String == "current" {
			return true
		}
	}
	return false
}

func validatePreservedManualMemoizationCompareDeps(inferred, source *ManualMemoDependency) validatePreservedManualMemoizationCompareResult {
	rootsEqual := (inferred.Root.Kind == "Global" && source.Root.Kind == "Global" &&
		inferred.Root.IdentifierName == source.Root.IdentifierName) ||
		(inferred.Root.Kind == "NamedLocal" && source.Root.Kind == "NamedLocal" &&
			inferred.Root.Value.Identifier.Id == source.Root.Value.Identifier.Id)
	if !rootsEqual {
		return validatePreservedManualMemoizationRootDifference
	}
	isSubpath := true
	for i := 0; i < min(len(inferred.Path), len(source.Path)); i++ {
		if !PropertyLiteralEquals(inferred.Path[i].Property, source.Path[i].Property) {
			isSubpath = false
			break
		} else if inferred.Path[i].Optional != source.Path[i].Optional {
			// The inferred path must be at least as precise as the source's:
			// an optional access inferred must be optional in the source.
			return validatePreservedManualMemoizationPathDifference
		}
	}
	if isSubpath && (len(source.Path) == len(inferred.Path) ||
		(len(inferred.Path) >= len(source.Path) && !validatePreservedManualMemoizationPathHasCurrent(inferred.Path))) {
		return validatePreservedManualMemoizationOk
	}
	if isSubpath {
		if validatePreservedManualMemoizationPathHasCurrent(source.Path) || validatePreservedManualMemoizationPathHasCurrent(inferred.Path) {
			return validatePreservedManualMemoizationRefAccessDifference
		}
		return validatePreservedManualMemoizationSubpath
	}
	return validatePreservedManualMemoizationPathDifference
}

// validatePreservedManualMemoizationInferredDep records an error unless the
// inferred dependency matches a dependency of the source or is declared in
// the memoization block. It matches when the roots are loads of the same
// named variable (or the same global) and the paths are equal, or the
// source's path is a prefix of the inferred one and neither reads a ref's
// current, since ref_prev === ref_new does not imply that their current
// values are equal.
func validatePreservedManualMemoizationInferredDep(dep *ReactiveScopeDependency, temporaries *JSMap[IdentifierId, *ManualMemoDependency], declsWithinMemoBlock map[DeclarationId]bool, validDepsInMemoBlock []*ManualMemoDependency, env *Environment, memoLocation *SourceLocation) {
	var normalizedDep *ManualMemoDependency
	if maybeNormalizedRoot, ok := temporaries.Get(dep.Identifier.Id); ok && maybeNormalizedRoot != nil {
		path := make(DependencyPath, 0, len(maybeNormalizedRoot.Path)+len(dep.Path))
		path = append(path, maybeNormalizedRoot.Path...)
		path = append(path, dep.Path...)
		normalizedDep = &ManualMemoDependency{Root: maybeNormalizedRoot.Root, Path: path, Loc: maybeNormalizedRoot.Loc}
	} else {
		Invariant(dep.Identifier.Name != nil && dep.Identifier.Name.Kind == "named", InvariantOptions{
			Reason: "ValidatePreservedManualMemoization: expected scope dependency to be named",
			Loc:    GeneratedSource,
		})
		normalizedDep = &ManualMemoDependency{
			Root: ManualMemoDependencyRoot{
				Kind:     "NamedLocal",
				Value:    &Place{Identifier: dep.Identifier, Loc: GeneratedSource, Effect: EffectRead, Reactive: false},
				Constant: false,
			},
			Path: append(DependencyPath{}, dep.Path...),
			Loc:  GeneratedSource,
		}
	}
	if normalizedDep.Root.Kind == "NamedLocal" && declsWithinMemoBlock[normalizedDep.Root.Value.Identifier.DeclarationId] {
		return
	}
	errorDiagnostic := validatePreservedManualMemoizationCompareResult(-1)
	for _, originalDep := range validDepsInMemoBlock {
		compareResult := validatePreservedManualMemoizationCompareDeps(normalizedDep, originalDep)
		if compareResult == validatePreservedManualMemoizationOk {
			return
		}
		if errorDiagnostic < 0 {
			errorDiagnostic = compareResult
		}
		errorDiagnostic = max(errorDiagnostic, compareResult)
	}
	extra := ""
	if dep.Identifier.Name != nil && dep.Identifier.Name.Kind == "named" {
		sourceDeps := make([]string, len(validDepsInMemoBlock))
		for i, d := range validDepsInMemoBlock {
			sourceDeps[i] = PrintManualMemoDependency(d, true)
		}
		// errorDiagnostic is never Ok here, so it is truthy unless null.
		detail := "Inferred dependency not present in source"
		if errorDiagnostic > 0 {
			detail = validatePreservedManualMemoizationResultDescription(errorDiagnostic)
		}
		extra = "The inferred dependency was `" + validatePreservedManualMemoizationPrettyPrintScopeDependency(dep) +
			"`, but the source dependencies were [" + strings.Join(sourceDeps, ", ") + "]. " + detail
	}
	// The text starts with a fixed sentence, so trim removes only the
	// trailing space left when extra is empty.
	description := jsTrimEnd("React Compiler has skipped optimizing this component because the existing manual memoization could not be preserved. " +
		"The inferred dependencies did not match the manually specified dependencies, which could cause the value to change more or less frequently than expected. " +
		extra)
	env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
		Category:    ErrorCategoryPreserveManualMemo,
		Reason:      "Existing memoization could not be preserved",
		Description: Str(description),
	}).WithDetails(CompilerDiagnosticDetail{
		Kind:    DiagnosticDetailError,
		Loc:     memoLocation,
		Message: Str("Could not preserve existing manual memoization"),
	}))
}

type validatePreservedManualMemoizationVisitor struct {
	ReactiveVisitorBase[*validatePreservedManualMemoizationState]
	// scopes and prunedScopes hold the scopes completed so far, in the
	// order of evaluation: they tell whether the scope of a dependency or
	// declaration has finished its mutation.
	scopes       map[ScopeId]bool
	prunedScopes map[ScopeId]bool
	temporaries  *JSMap[IdentifierId, *ManualMemoDependency]
}

// recordDepsInValue visits a value and the instructions in it, recording
// the declarations and property loads.
func (v *validatePreservedManualMemoizationVisitor) recordDepsInValue(value ReactiveValue, state *validatePreservedManualMemoizationState) {
	switch val := value.(type) {
	case *ReactiveSequenceValue:
		for _, instr := range val.Instructions {
			v.Self.VisitInstruction(instr, state)
		}
		v.recordDepsInValue(val.Value, state)
	case *ReactiveOptionalCallValue:
		v.recordDepsInValue(val.Value, state)
	case *ReactiveTernaryValue:
		v.recordDepsInValue(val.Test, state)
		v.recordDepsInValue(val.Consequent, state)
		v.recordDepsInValue(val.Alternate, state)
	case *ReactiveLogicalValue:
		v.recordDepsInValue(val.Left, state)
		v.recordDepsInValue(val.Right, state)
	default:
		CollectMaybeMemoDependencies(value, v.temporaries, false)
		switch value.(type) {
		case *StoreLocal, *StoreContext, *Destructure:
			for storeTarget := range EachInstructionValueLValue(value) {
				if state.manualMemoState != nil {
					state.manualMemoState.decls[storeTarget.Identifier.DeclarationId] = true
				}
				if storeTarget.Identifier.Name != nil && storeTarget.Identifier.Name.Kind == "named" {
					v.temporaries.Set(storeTarget.Identifier.Id, &ManualMemoDependency{
						Root: ManualMemoDependencyRoot{Kind: "NamedLocal", Value: storeTarget, Constant: false},
						Path: DependencyPath{},
						Loc:  storeTarget.Loc,
					})
				}
			}
		}
	}
}

func (v *validatePreservedManualMemoizationVisitor) recordTemporaries(instr *ReactiveInstruction, state *validatePreservedManualMemoizationState) {
	lvalue := instr.Lvalue
	if lvalue != nil && v.temporaries.Has(lvalue.Identifier.Id) {
		return
	}
	isNamedLocal := lvalue != nil && lvalue.Identifier.Name != nil && lvalue.Identifier.Name.Kind == "named"
	if isNamedLocal && state.manualMemoState != nil {
		state.manualMemoState.decls[lvalue.Identifier.DeclarationId] = true
	}
	v.recordDepsInValue(instr.Value, state)
	if lvalue != nil {
		v.temporaries.Set(lvalue.Identifier.Id, &ManualMemoDependency{
			Root: ManualMemoDependencyRoot{Kind: "NamedLocal", Value: CopyPlace(lvalue), Constant: false},
			Path: DependencyPath{},
			Loc:  lvalue.Loc,
		})
	}
}

func (v *validatePreservedManualMemoizationVisitor) VisitScope(scopeBlock *ReactiveScopeBlock, state *validatePreservedManualMemoizationState) {
	v.TraverseScope(scopeBlock, state)
	if state.manualMemoState != nil && state.manualMemoState.depsFromSource != nil {
		for dep := range scopeBlock.Scope.Dependencies.All() {
			validatePreservedManualMemoizationInferredDep(dep, v.temporaries, state.manualMemoState.decls,
				state.manualMemoState.depsFromSource, state.env, state.manualMemoState.loc)
		}
	}
	v.scopes[scopeBlock.Scope.Id] = true
	for id := range scopeBlock.Scope.Merged.All() {
		v.scopes[id] = true
	}
}

func (v *validatePreservedManualMemoizationVisitor) VisitPrunedScope(scopeBlock *PrunedReactiveScopeBlock, state *validatePreservedManualMemoizationState) {
	v.TraversePrunedScope(scopeBlock, state)
	v.prunedScopes[scopeBlock.Scope.Id] = true
}

// VisitInstruction does not traverse the instruction: recordDepsInValue
// visits the values and instructions in it.
func (v *validatePreservedManualMemoizationVisitor) VisitInstruction(instruction *ReactiveInstruction, state *validatePreservedManualMemoizationState) {
	v.recordTemporaries(instruction, state)
	value := instruction.Value
	// Inlining a useMemo reassigns a temporary in complex cases.
	if store, ok := value.(*StoreLocal); ok && store.Lvalue.Kind == InstructionKindReassign && state.manualMemoState != nil {
		ids := GetOrInsertDefault(state.manualMemoState.reassignments, store.Lvalue.Place.Identifier.DeclarationId, NewJSSet[*Identifier]())
		ids.Add(store.Value.Identifier)
	}
	// Simpler cases of inlining assign to the lvalue of the original IIFE.
	if load, ok := value.(*LoadLocal); ok && load.Place.Identifier.Scope != nil && instruction.Lvalue != nil &&
		instruction.Lvalue.Identifier.Scope == nil && state.manualMemoState != nil {
		ids := GetOrInsertDefault(state.manualMemoState.reassignments, instruction.Lvalue.Identifier.DeclarationId, NewJSSet[*Identifier]())
		ids.Add(load.Place.Identifier)
	}
	switch val := value.(type) {
	case *StartMemoize:
		if state.manualMemoState != nil {
			Invariant(false, InvariantOptions{
				Reason:      "Unexpected nested StartMemoize instructions",
				Description: Str("Bad manual memoization ids: " + itoa(state.manualMemoState.manualMemoId) + ", " + itoa(val.ManualMemoId)),
				Loc:         val.Loc,
			})
		}
		if val.HasInvalidDeps {
			// ValidateExhaustiveDependencies reported this block already.
			return
		}
		state.manualMemoState = &validatePreservedManualMemoizationBlockState{
			loc:            instruction.Loc,
			decls:          map[DeclarationId]bool{},
			depsFromSource: val.Deps,
			manualMemoId:   val.ManualMemoId,
			reassignments:  NewJSMap[DeclarationId, *JSSet[*Identifier]](),
		}
		// Each dependency must be unscoped (a primitive, a global or another
		// value that needs no memoization) or in a scope completed before
		// the block, which shows that the source does not mutate it later.
		for operand := range EachInstructionValueOperand(val) {
			if operand.Identifier.Scope != nil && !v.scopes[operand.Identifier.Scope.Id] && !v.prunedScopes[operand.Identifier.Scope.Id] {
				state.env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category: ErrorCategoryPreserveManualMemo,
					Reason:   "Existing memoization could not be preserved",
					Description: Str("React Compiler has skipped optimizing this component because the existing manual memoization could not be preserved. " +
						"This dependency may be mutated later, which could cause the value to change unexpectedly"),
				}).WithDetails(CompilerDiagnosticDetail{
					Kind:    DiagnosticDetailError,
					Loc:     operand.Loc,
					Message: Str("This dependency may be modified later"),
				}))
			}
		}
	case *FinishMemoize:
		if state.manualMemoState == nil {
			// StartMemoize had invalid dependencies.
			return
		}
		Invariant(state.manualMemoState.manualMemoId == val.ManualMemoId, InvariantOptions{
			Reason:      "Unexpected mismatch between StartMemoize and FinishMemoize",
			Description: Str("Encountered StartMemoize id=" + itoa(state.manualMemoState.manualMemoId) + " followed by FinishMemoize id=" + itoa(val.ManualMemoId)),
			Loc:         val.Loc,
		})
		reassignments := state.manualMemoState.reassignments
		state.manualMemoState = nil
		if val.Pruned {
			return
		}
		for operand := range EachInstructionValueOperand(val) {
			var decls []*Identifier
			if operand.Identifier.Scope == nil {
				// An inlined useMemo: each value assigned to the IIFE's
				// temporary must be memoized.
				if ids, ok := reassignments.Get(operand.Identifier.DeclarationId); ok {
					decls = ids.Values()
				} else {
					decls = []*Identifier{operand.Identifier}
				}
			} else {
				decls = []*Identifier{operand.Identifier}
			}
			for _, identifier := range decls {
				if validatePreservedManualMemoizationIsUnmemoized(identifier, v.scopes) {
					state.env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryPreserveManualMemo,
						Reason:      "Existing memoization could not be preserved",
						Description: Str("React Compiler has skipped optimizing this component because the existing manual memoization could not be preserved. This value was memoized in source but not in compilation output"),
					}).WithDetails(CompilerDiagnosticDetail{
						Kind:    DiagnosticDetailError,
						Loc:     operand.Loc,
						Message: Str("Could not preserve existing memoization"),
					}))
				}
			}
		}
	}
}

func validatePreservedManualMemoizationIsUnmemoized(operand *Identifier, scopes map[ScopeId]bool) bool {
	return operand.Scope != nil && !scopes[operand.Scope.Id]
}
