package reactcompiler

// This file is Validation/ValidateUseMemo.ts.

// ValidateUseMemo checks the callbacks passed to useMemo: they take no
// parameters, are neither async nor generators, do not reassign variables
// of the enclosing function, return a value, and their result is used.
// The last two errors are logged (with no function location) instead of
// recorded, so they do not stop the compilation.
func ValidateUseMemo(fn *HIRFunction) {
	voidMemoErrors := NewCompilerError()
	useMemos := NewJSSet[IdentifierId]()
	react := NewJSSet[IdentifierId]()
	functions := NewJSMap[IdentifierId, *FunctionExpression]()
	unusedUseMemos := NewJSMap[IdentifierId, *SourceLocation]()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			if unusedUseMemos.Len() != 0 {
				for operand := range EachInstructionValueOperand(instr.Value) {
					unusedUseMemos.Delete(operand.Identifier.Id)
				}
			}
			var callee *Place
			var args []Argument
			switch value := instr.Value.(type) {
			case *LoadGlobal:
				if value.Binding.Name == "useMemo" {
					useMemos.Add(lvalue.Identifier.Id)
				} else if value.Binding.Name == "React" {
					react.Add(lvalue.Identifier.Id)
				}
				continue
			case *PropertyLoad:
				if react.Has(value.Object.Identifier.Id) && !value.Property.IsNumber && value.Property.String == "useMemo" {
					useMemos.Add(lvalue.Identifier.Id)
				}
				continue
			case *FunctionExpression:
				functions.Set(lvalue.Identifier.Id, value)
				continue
			case *CallExpression:
				callee, args = value.Callee, value.Args
			case *MethodCall:
				callee, args = value.Property, value.Args
			default:
				continue
			}
			if !useMemos.Has(callee.Identifier.Id) || len(args) == 0 {
				continue
			}
			arg, ok := args[0].(*Place)
			if !ok {
				continue
			}
			body, ok := functions.Get(arg.Identifier.Id)
			if !ok {
				continue
			}
			bodyFn := body.LoweredFunc.Func
			if len(bodyFn.Params) > 0 {
				var loc *SourceLocation
				switch firstParam := bodyFn.Params[0].(type) {
				case *Place:
					loc = firstParam.Loc
				case *SpreadPattern:
					loc = firstParam.Place.Loc
				}
				fn.Env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category:    ErrorCategoryUseMemo,
					Reason:      "useMemo() callbacks may not accept parameters",
					Description: Str("useMemo() callbacks are called by React to cache calculations across re-renders. They should not take parameters. Instead, directly reference the props, state, or local variables needed for the computation"),
				}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc, Message: Str("Callbacks with parameters are not supported")}))
			}
			if bodyFn.Async || bodyFn.Generator {
				fn.Env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category:    ErrorCategoryUseMemo,
					Reason:      "useMemo() callbacks may not be async or generator functions",
					Description: Str("useMemo() callbacks are called once and must synchronously return a value"),
				}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: body.Loc, Message: Str("Async and generator functions are not supported")}))
			}
			validateUseMemoNoContextVariableAssignment(bodyFn, fn.Env)
			if fn.Env.Config.ValidateNoVoidUseMemo {
				if !validateUseMemoHasNonVoidReturn(bodyFn) {
					voidMemoErrors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryVoidUseMemo,
						Reason:      "useMemo() callbacks must return a value",
						Description: Str("This useMemo() callback doesn't return a value. useMemo() is for computing and caching values, not for arbitrary side effects"),
					}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: body.Loc, Message: Str("useMemo() callbacks must return a value")}))
				} else {
					unusedUseMemos.Set(lvalue.Identifier.Id, callee.Loc)
				}
			}
		}
		if unusedUseMemos.Len() != 0 {
			for operand := range EachTerminalOperand(block.Terminal) {
				unusedUseMemos.Delete(operand.Identifier.Id)
			}
		}
	}
	if unusedUseMemos.Len() != 0 {
		// A basic check that something refers to the result of a useMemo
		// call; it runs before dead code elimination.
		for _, loc := range unusedUseMemos.All() {
			voidMemoErrors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category:    ErrorCategoryVoidUseMemo,
				Reason:      "useMemo() result is unused",
				Description: Str("This useMemo() value is unused. useMemo() is for computing and caching values, not for arbitrary side effects"),
			}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc, Message: Str("useMemo() result is unused")}))
		}
	}
	if voidMemoErrors.HasAnyErrors() {
		fn.Env.LogErrors(voidMemoErrors)
	}
}

func validateUseMemoNoContextVariableAssignment(fn *HIRFunction, env *Environment) {
	context := NewJSSet[IdentifierId]()
	for _, place := range fn.Context {
		context.Add(place.Identifier.Id)
	}
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			if value, ok := instr.Value.(*StoreContext); ok && context.Has(value.Lvalue.Place.Identifier.Id) {
				env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category:    ErrorCategoryUseMemo,
					Reason:      "useMemo() callbacks may not reassign variables declared outside of the callback",
					Description: Str("useMemo() callbacks must be pure functions and cannot reassign variables defined outside of the callback function"),
				}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: value.Lvalue.Place.Loc, Message: Str("Cannot reassign variable")}))
			}
		}
	}
}

func validateUseMemoHasNonVoidReturn(fn *HIRFunction) bool {
	for _, block := range fn.Body.Blocks.All() {
		if ret, ok := block.Terminal.(*ReturnTerminal); ok {
			if ret.ReturnVariant == ReturnVariantExplicit || ret.ReturnVariant == ReturnVariantImplicit {
				return true
			}
		}
	}
	return false
}
