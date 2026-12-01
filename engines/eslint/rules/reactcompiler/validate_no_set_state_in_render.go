package reactcompiler

// This file is Validation/ValidateNoSetStateInRender.ts.

// ValidateNoSetStateInRender records an error for each call of setState
// that runs unconditionally during render, directly or through a local
// function that calls it unconditionally, and for each call of setState
// within a useMemo callback. The check is conservative: a setState stored
// in another value and read back from it is not followed.
func ValidateNoSetStateInRender(fn *HIRFunction) {
	unconditionalSetStateFunctions := NewJSSet[IdentifierId]()
	errors := validateNoSetStateInRenderImpl(fn, unconditionalSetStateFunctions)
	for _, detail := range errors.Details {
		fn.Env.RecordError(detail)
	}
}

func validateNoSetStateInRenderImpl(fn *HIRFunction, unconditionalSetStateFunctions *JSSet[IdentifierId]) *CompilerError {
	unconditionalBlocks := ComputeUnconditionalBlocks(fn)
	activeManualMemoId := -1
	hasActiveManualMemo := false
	errors := NewCompilerError()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *LoadLocal:
				if unconditionalSetStateFunctions.Has(value.Place.Identifier.Id) {
					unconditionalSetStateFunctions.Add(instr.Lvalue.Identifier.Id)
				}
			case *StoreLocal:
				if unconditionalSetStateFunctions.Has(value.Value.Identifier.Id) {
					unconditionalSetStateFunctions.Add(value.Lvalue.Place.Identifier.Id)
					unconditionalSetStateFunctions.Add(instr.Lvalue.Identifier.Id)
				}
			case *ObjectMethod, *FunctionExpression:
				var loweredFunc *LoweredFunction
				if method, ok := value.(*ObjectMethod); ok {
					loweredFunc = method.LoweredFunc
				} else {
					loweredFunc = value.(*FunctionExpression).LoweredFunc
				}
				// The operands are a quick test of whether the function
				// refers to a setState before the function is checked for
				// an unconditional call of it.
				if IterableSome(EachInstructionValueOperand(instr.Value), func(operand *Place) bool {
					return IsSetStateType(operand.Identifier) || unconditionalSetStateFunctions.Has(operand.Identifier.Id)
				}) && validateNoSetStateInRenderImpl(loweredFunc.Func, unconditionalSetStateFunctions).HasAnyErrors() {
					unconditionalSetStateFunctions.Add(instr.Lvalue.Identifier.Id)
				}
			case *StartMemoize:
				Invariant(!hasActiveManualMemo, InvariantOptions{
					Reason: "Unexpected nested StartMemoize instructions",
					Loc:    value.Loc,
				})
				activeManualMemoId, hasActiveManualMemo = value.ManualMemoId, true
			case *FinishMemoize:
				Invariant(hasActiveManualMemo && activeManualMemoId == value.ManualMemoId, InvariantOptions{
					Reason: "Expected FinishMemoize to align with previous StartMemoize instruction",
					Loc:    value.Loc,
				})
				activeManualMemoId, hasActiveManualMemo = -1, false
			case *CallExpression:
				callee := value.Callee
				if !IsSetStateType(callee.Identifier) && !unconditionalSetStateFunctions.Has(callee.Identifier.Id) {
					break
				}
				if hasActiveManualMemo {
					errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryRenderSetState,
						Reason:      "Calling setState from useMemo may trigger an infinite loop",
						Description: Str("Each time the memo callback is evaluated it will change state. This can cause a memoization dependency to change, running the memo function again and causing an infinite loop. Instead of setting state in useMemo(), prefer deriving the value during render. (https://react.dev/reference/react/useState)"),
					}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: callee.Loc, Message: Str("Found setState() within useMemo()")}))
				} else if unconditionalBlocks.Has(block.Id) {
					description := "Calling setState during render may trigger an infinite loop.\n" +
						"* To reset state when other state/props change, store the previous value in state and update conditionally: https://react.dev/reference/react/useState#storing-information-from-previous-renders\n" +
						"* To derive data from other state/props, compute the derived data during render without using state"
					if fn.Env.Config.EnableUseKeyedState {
						description = "Calling setState during render may trigger an infinite loop.\n" +
							"* To reset state when other state/props change, use `const [state, setState] = useKeyedState(initialState, key)` to reset `state` when `key` changes.\n" +
							"* To derive data from other state/props, compute the derived data during render without using state"
					}
					errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryRenderSetState,
						Reason:      "Cannot call setState during render",
						Description: Str(description),
					}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: callee.Loc, Message: Str("Found setState() in render")}))
				}
			}
		}
	}
	return errors
}
