package reactcompiler

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Entrypoint/Pipeline.ts: the passes from lowering to codegen
// in the order of runWithEnvironment.

// compileFn is compileFn and run of Pipeline.ts: it builds the function's
// Environment and runs the pipeline. It returns the compiled function or
// the errors recorded by the passes; a pass that throws panics, as
// upstream's passes throw.
func compileFn(fn *babel.NodePath, config *EnvironmentConfig, fnType ReactFunctionType, mode CompilerOutputMode, programContext *ProgramContext, logger Logger, filename, code *string) (*CodegenFunction, *CompilerError) {
	contextIdentifiers := FindContextIdentifiers(fn)
	env := NewFunctionEnvironment(fn.Scope, fnType, mode, config, contextIdentifiers, fn, logger, filename, code, programContext)
	// Upstream logs prettyFormat(env.config) here; the text is only for
	// debugging and is not ported.
	logPipelineValue(env, CompilerPipelineValue{Kind: "debug", Name: "EnvironmentConfig"})
	return runWithEnvironment(fn, env)
}

func logPipelineValue(env *Environment, value CompilerPipelineValue) {
	if logger, ok := env.Logger.(DebugLogger); ok {
		logger.DebugLogIRs(value)
	}
}

func runWithEnvironment(fn *babel.NodePath, env *Environment) (*CodegenFunction, *CompilerError) {
	log := func(name string, hir *HIRFunction) {
		logPipelineValue(env, CompilerPipelineValue{Kind: "hir", Name: name, HIR: hir})
	}
	logReactive := func(name string, fn *ReactiveFunction) {
		logPipelineValue(env, CompilerPipelineValue{Kind: "reactive", Name: name, Reactive: fn})
	}
	hir := Lower(fn, env, nil, nil)
	log("HIR", hir)

	PruneMaybeThrows(hir)
	log("PruneMaybeThrows", hir)

	ValidateContextVariableLValues(hir)
	ValidateUseMemo(hir)

	if env.EnableDropManualMemoization() {
		DropManualMemoization(hir)
		log("DropManualMemoization", hir)
	}

	InlineImmediatelyInvokedFunctionExpressions(hir)
	log("InlineImmediatelyInvokedFunctionExpressions", hir)

	MergeConsecutiveBlocks(hir)
	log("MergeConsecutiveBlocks", hir)

	AssertConsistentIdentifiers(hir)
	AssertTerminalSuccessorsExist(hir)

	EnterSSA(hir)
	log("SSA", hir)

	EliminateRedundantPhi(hir)
	log("EliminateRedundantPhi", hir)

	AssertConsistentIdentifiers(hir)

	ConstantPropagation(hir)
	log("ConstantPropagation", hir)

	InferTypes(hir)
	log("InferTypes", hir)

	if env.EnableValidations() {
		if env.Config.ValidateHooksUsage {
			ValidateHooksUsage(hir)
		}
		if env.Config.ValidateNoCapitalizedCalls != nil {
			ValidateNoCapitalizedCalls(hir)
		}
	}

	OptimizePropsMethodCalls(hir)
	log("OptimizePropsMethodCalls", hir)

	AnalyseFunctions(hir)
	log("AnalyseFunctions", hir)

	InferMutationAliasingEffects(hir, false)
	log("InferMutationAliasingEffects", hir)

	if env.OutputMode == OutputModeSSR {
		OptimizeForSSR(hir)
		log("OptimizeForSSR", hir)
	}

	// Dead code elimination comes after the inference of effects, since
	// "dead" code may still affect the inference.
	DeadCodeElimination(hir)
	log("DeadCodeElimination", hir)
	PruneMaybeThrows(hir)
	log("PruneMaybeThrows", hir)

	InferMutationAliasingRanges(hir, false)
	log("InferMutationAliasingRanges", hir)
	if env.EnableValidations() {
		ValidateLocalsNotReassignedAfterRender(hir)

		if env.Config.AssertValidMutableRanges {
			AssertValidMutableRanges(hir)
		}

		if env.Config.ValidateRefAccessDuringRender {
			ValidateNoRefAccessInRender(hir)
		}

		if env.Config.ValidateNoSetStateInRender {
			ValidateNoSetStateInRender(hir)
		}

		if env.Config.ValidateNoDerivedComputationsInEffectsExp && env.OutputMode == OutputModeLint {
			env.LogErrors(ValidateNoDerivedComputationsInEffectsExp(hir))
		} else if env.Config.ValidateNoDerivedComputationsInEffects {
			ValidateNoDerivedComputationsInEffects(hir)
		}

		if env.Config.ValidateNoSetStateInEffects && env.OutputMode == OutputModeLint {
			env.LogErrors(ValidateNoSetStateInEffects(hir, env))
		}

		if env.Config.ValidateNoJSXInTryStatements && env.OutputMode == OutputModeLint {
			env.LogErrors(ValidateNoJSXInTryStatement(hir))
		}

		ValidateNoFreezingKnownMutableFunctions(hir)
	}

	InferReactivePlaces(hir)
	log("InferReactivePlaces", hir)

	if env.EnableValidations() {
		// validateExhaustiveEffectDependencies is a string, which is true
		// in upstream's test for every value, "off" included.
		if env.Config.ValidateExhaustiveMemoizationDependencies || env.Config.ValidateExhaustiveEffectDependencies != "" {
			// This relies on the inference of reactive places.
			ValidateExhaustiveDependencies(hir)
		}
	}

	RewriteInstructionKindsBasedOnReassignment(hir)
	log("RewriteInstructionKindsBasedOnReassignment", hir)

	if env.EnableValidations() && env.Config.ValidateStaticComponents && env.OutputMode == OutputModeLint {
		env.LogErrors(ValidateStaticComponents(hir))
	}

	if env.EnableMemoization() {
		// Reactive scopes, which become the memoization blocks of the
		// generated code, are only made when inferred memoization is on;
		// without them the later passes over scopes change nothing.
		InferReactiveScopeVariables(hir)
		log("InferReactiveScopeVariables", hir)
	}

	fbtOperands := MemoizeFbtAndMacroOperandsInSameScope(hir)
	log("MemoizeFbtAndMacroOperandsInSameScope", hir)

	if env.Config.EnableJsxOutlining {
		OutlineJSX(hir)
	}

	if env.Config.EnableNameAnonymousFunctions {
		NameAnonymousFunctions(hir)
		log("NameAnonymousFunctions", hir)
	}

	if env.Config.EnableFunctionOutlining {
		OutlineFunctions(hir, fbtOperands)
		log("OutlineFunctions", hir)
	}

	AlignMethodCallScopes(hir)
	log("AlignMethodCallScopes", hir)

	AlignObjectMethodScopes(hir)
	log("AlignObjectMethodScopes", hir)

	PruneUnusedLabelsHIR(hir)
	log("PruneUnusedLabelsHIR", hir)

	AlignReactiveScopesToBlockScopesHIR(hir)
	log("AlignReactiveScopesToBlockScopesHIR", hir)

	MergeOverlappingReactiveScopesHIR(hir)
	log("MergeOverlappingReactiveScopesHIR", hir)
	AssertValidBlockNesting(hir)

	BuildReactiveScopeTerminalsHIR(hir)
	log("BuildReactiveScopeTerminalsHIR", hir)

	AssertValidBlockNesting(hir)

	FlattenReactiveLoopsHIR(hir)
	log("FlattenReactiveLoopsHIR", hir)

	FlattenScopesWithHooksOrUseHIR(hir)
	log("FlattenScopesWithHooksOrUseHIR", hir)
	AssertTerminalSuccessorsExist(hir)
	AssertTerminalPredsExist(hir)

	PropagateScopeDependenciesHIR(hir)
	log("PropagateScopeDependenciesHIR", hir)

	reactiveFunction := BuildReactiveFunction(hir)
	logReactive("BuildReactiveFunction", reactiveFunction)

	AssertWellFormedBreakTargets(reactiveFunction)

	PruneUnusedLabels(reactiveFunction)
	logReactive("PruneUnusedLabels", reactiveFunction)
	AssertScopeInstructionsWithinScopes(reactiveFunction)

	PruneNonEscapingScopes(reactiveFunction)
	logReactive("PruneNonEscapingScopes", reactiveFunction)

	PruneNonReactiveDependencies(reactiveFunction)
	logReactive("PruneNonReactiveDependencies", reactiveFunction)

	PruneUnusedScopes(reactiveFunction)
	logReactive("PruneUnusedScopes", reactiveFunction)

	MergeReactiveScopesThatInvalidateTogether(reactiveFunction)
	logReactive("MergeReactiveScopesThatInvalidateTogether", reactiveFunction)

	PruneAlwaysInvalidatingScopes(reactiveFunction)
	logReactive("PruneAlwaysInvalidatingScopes", reactiveFunction)

	PropagateEarlyReturns(reactiveFunction)
	logReactive("PropagateEarlyReturns", reactiveFunction)

	PruneUnusedLValues(reactiveFunction)
	logReactive("PruneUnusedLValues", reactiveFunction)

	PromoteUsedTemporaries(reactiveFunction)
	logReactive("PromoteUsedTemporaries", reactiveFunction)

	ExtractScopeDeclarationsFromDestructuring(reactiveFunction)
	logReactive("ExtractScopeDeclarationsFromDestructuring", reactiveFunction)

	StabilizeBlockIds(reactiveFunction)
	logReactive("StabilizeBlockIds", reactiveFunction)

	uniqueIdentifiers := RenameVariables(reactiveFunction)
	logReactive("RenameVariables", reactiveFunction)

	PruneHoistedContexts(reactiveFunction)
	logReactive("PruneHoistedContexts", reactiveFunction)

	if env.Config.EnablePreserveExistingMemoizationGuarantees || env.Config.ValidatePreserveExistingMemoizationGuarantees {
		ValidatePreservedManualMemoization(reactiveFunction)
	}

	ast := codegenFunction(reactiveFunction, uniqueIdentifiers, fbtOperands)
	logPipelineValue(env, CompilerPipelineValue{Kind: "ast", Name: "Codegen", Codegen: ast})
	for _, outlined := range ast.Outlined {
		logPipelineValue(env, CompilerPipelineValue{Kind: "ast", Name: "Codegen (outlined)", Codegen: outlined.Fn})
	}

	if env.Config.ValidateSourceLocations {
		ValidateSourceLocations(fn, ast, env)
	}

	// This option is only for tests of the handling of unexpected
	// exceptions, such as those that Babel's functions throw.
	if env.Config.ThrowUnknownExceptionTestOnly {
		panic(fmt.Errorf("Error: unexpected error"))
	}

	if env.HasErrors() {
		return nil, env.AggregateErrors()
	}
	return ast, nil
}
