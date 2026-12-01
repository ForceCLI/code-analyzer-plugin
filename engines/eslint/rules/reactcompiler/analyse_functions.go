package reactcompiler

// This file is Inference/AnalyseFunctions.ts.

// AnalyseFunctions infers the aliasing effects of each function expression
// and object method of the function (innermost first) and the effect of
// each of their context variables, Capture or Read, which
// InferMutationAliasingEffects then uses for the outer function.
func AnalyseFunctions(fn *HIRFunction) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			var lowered *HIRFunction
			switch value := instr.Value.(type) {
			case *ObjectMethod:
				lowered = value.LoweredFunc.Func
			case *FunctionExpression:
				lowered = value.LoweredFunc.Func
			default:
				continue
			}
			lowerWithMutationAliasing(lowered)

			// Reset the mutable ranges for the outer function's inference.
			// InferReactiveScopeVariables makes the identifiers of a scope
			// share one range, so each gets a new range rather than a reset
			// of the shared one.
			for _, operand := range lowered.Context {
				operand.Identifier.MutableRange = &MutableRange{Start: MakeInstructionId(0), End: MakeInstructionId(0)}
				operand.Identifier.Scope = nil
			}
		}
	}
}

func lowerWithMutationAliasing(fn *HIRFunction) {
	AnalyseFunctions(fn)
	InferMutationAliasingEffects(fn, true)
	DeadCodeElimination(fn)
	functionEffects := InferMutationAliasingRanges(fn, true)
	RewriteInstructionKindsBasedOnReassignment(fn)
	InferReactiveScopeVariables(fn)
	fn.AliasingEffects = functionEffects

	// The effect of each context variable tells the outer function's
	// inference whether calling the function may capture or mutate it.
	capturedOrMutated := NewJSSet[IdentifierId]()
	for _, effect := range functionEffects {
		switch e := effect.(type) {
		case *AssignEffect:
			capturedOrMutated.Add(e.From.Identifier.Id)
		case *AliasEffect:
			capturedOrMutated.Add(e.From.Identifier.Id)
		case *CaptureEffect:
			capturedOrMutated.Add(e.From.Identifier.Id)
		case *CreateFromEffect:
			capturedOrMutated.Add(e.From.Identifier.Id)
		case *MaybeAliasEffect:
			capturedOrMutated.Add(e.From.Identifier.Id)
		case *ApplyEffect:
			Invariant(false, InvariantOptions{
				Reason: "[AnalyzeFunctions] Expected Apply effects to be replaced with more precise effects",
				Loc:    e.Function.Loc,
			})
		case *MutateEffect:
			capturedOrMutated.Add(e.Value.Identifier.Id)
		case *MutateConditionallyEffect:
			capturedOrMutated.Add(e.Value.Identifier.Id)
		case *MutateTransitiveEffect:
			capturedOrMutated.Add(e.Value.Identifier.Id)
		case *MutateTransitiveConditionallyEffect:
			capturedOrMutated.Add(e.Value.Identifier.Id)
		case *ImpureEffect, *RenderEffect, *MutateFrozenEffect, *MutateGlobalEffect, *CreateFunctionEffect,
			*CreateEffect, *FreezeEffect, *ImmutableCaptureEffect:
		default:
			panic("Unexpected effect kind " + effect.AliasingEffectKind())
		}
	}

	for _, operand := range fn.Context {
		if capturedOrMutated.Has(operand.Identifier.Id) || operand.Effect == EffectCapture {
			operand.Effect = EffectCapture
		} else {
			operand.Effect = EffectRead
		}
	}

	logPipelineValue(fn.Env, CompilerPipelineValue{Kind: "hir", Name: "AnalyseFunction (inner)", HIR: fn})
}
