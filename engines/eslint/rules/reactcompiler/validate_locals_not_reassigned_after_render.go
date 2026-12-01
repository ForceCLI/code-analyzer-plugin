package reactcompiler

// This file is Validation/ValidateLocalsNotReassignedAfterRender.ts.

// ValidateLocalsNotReassignedAfterRender records an error when a local
// variable of the component or hook is reassigned by a function that may
// run after render: a function passed where a frozen value is expected,
// or returned, or an async function. Such a closure would reassign the
// binding of one render only.
func ValidateLocalsNotReassignedAfterRender(fn *HIRFunction) {
	contextVariables := NewJSSet[IdentifierId]()
	reassignment := getContextReassignment(fn, contextVariables, false, false, fn.Env)
	if reassignment != nil {
		variable := reassignedVariableName(reassignment)
		fn.Env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategoryImmutability,
			Reason:      "Cannot reassign variable after render completes",
			Description: Str("Reassigning " + variable + " after render has completed can cause inconsistent behavior on subsequent renders. Consider using state instead"),
		}).WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailError,
			Loc:     reassignment.Loc,
			Message: Str("Cannot reassign " + variable + " after render completes"),
		}))
	}
}

func reassignedVariableName(place *Place) string {
	if place.Identifier.Name != nil && place.Identifier.Name.Kind == "named" {
		return "`" + place.Identifier.Name.Value + "`"
	}
	return "variable"
}

// getContextReassignment returns the place of a context variable that the
// function reassigns in a way that can happen after render, or nil.
func getContextReassignment(fn *HIRFunction, contextVariables *JSSet[IdentifierId], isFunctionExpression, isAsync bool, env *Environment) *Place {
	reassigningFunctions := NewJSMap[IdentifierId, *Place]()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *FunctionExpression, *ObjectMethod:
				var loweredFunc *HIRFunction
				if fe, ok := value.(*FunctionExpression); ok {
					loweredFunc = fe.LoweredFunc.Func
				} else {
					loweredFunc = value.(*ObjectMethod).LoweredFunc.Func
				}
				reassignment := getContextReassignment(loweredFunc, contextVariables, true, isAsync || loweredFunc.Async, env)
				if reassignment == nil {
					// The function does not reassign; one of its operands may.
					for operand := range EachInstructionValueOperand(value) {
						if fromOperand, ok := reassigningFunctions.Get(operand.Identifier.Id); ok {
							reassignment = fromOperand
							break
						}
					}
				}
				if reassignment != nil {
					if isAsync || loweredFunc.Async {
						variable := reassignedVariableName(reassignment)
						env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
							Category:    ErrorCategoryImmutability,
							Reason:      "Cannot reassign variable in async function",
							Description: Str("Reassigning a variable in an async function can cause inconsistent behavior on subsequent renders. Consider using state instead"),
						}).WithDetails(CompilerDiagnosticDetail{
							Kind:    DiagnosticDetailError,
							Loc:     reassignment.Loc,
							Message: Str("Cannot reassign " + variable),
						}))
						return nil
					}
					reassigningFunctions.Set(lvalue.Identifier.Id, reassignment)
				}
			case *StoreLocal:
				if reassignment, ok := reassigningFunctions.Get(value.Value.Identifier.Id); ok {
					reassigningFunctions.Set(value.Lvalue.Place.Identifier.Id, reassignment)
					reassigningFunctions.Set(lvalue.Identifier.Id, reassignment)
				}
			case *LoadLocal:
				if reassignment, ok := reassigningFunctions.Get(value.Place.Identifier.Id); ok {
					reassigningFunctions.Set(lvalue.Identifier.Id, reassignment)
				}
			case *DeclareContext:
				if !isFunctionExpression {
					contextVariables.Add(value.Lvalue.Place.Identifier.Id)
				}
			case *StoreContext:
				if isFunctionExpression {
					if contextVariables.Has(value.Lvalue.Place.Identifier.Id) {
						return value.Lvalue.Place
					}
				} else {
					// Only the reassignments of variables declared in the
					// outer component or hook are tracked.
					contextVariables.Add(value.Lvalue.Place.Identifier.Id)
				}
				if reassignment, ok := reassigningFunctions.Get(value.Value.Identifier.Id); ok {
					reassigningFunctions.Set(value.Lvalue.Place.Identifier.Id, reassignment)
					reassigningFunctions.Set(lvalue.Identifier.Id, reassignment)
				}
			default:
				operands := EachInstructionValueOperand(value)
				// A call of a function that does not let its arguments
				// escape tests only the callee.
				switch v := value.(type) {
				case *CallExpression:
					if signature := GetFunctionCallSignature(fn.Env, v.Callee.Identifier.Type); signature != nil && signature.NoAlias {
						operands = localsReassignmentOperands(v.Callee)
					}
				case *MethodCall:
					if signature := GetFunctionCallSignature(fn.Env, v.Property.Identifier.Type); signature != nil && signature.NoAlias {
						operands = localsReassignmentOperands(v.Receiver, v.Property)
					}
				case *TaggedTemplateExpression:
					if signature := GetFunctionCallSignature(fn.Env, v.Tag.Identifier.Type); signature != nil && signature.NoAlias {
						operands = localsReassignmentOperands(v.Tag)
					}
				}
				for operand := range operands {
					Invariant(operand.Effect != EffectUnknown, InvariantOptions{
						Reason: "Expected effects to be inferred prior to ValidateLocalsNotReassignedAfterRender",
						Loc:    operand.Loc,
					})
					if reassignment, ok := reassigningFunctions.Get(operand.Identifier.Id); ok {
						// A function that reassigns local variables is
						// mutable and unsafe to pass where a frozen value is
						// expected.
						if operand.Effect == EffectFreeze {
							return reassignment
						}
						// The operand is not frozen, so the lvalues of the
						// instruction may reassign too.
						for lval := range EachInstructionLValue(instr) {
							reassigningFunctions.Set(lval.Identifier.Id, reassignment)
						}
					}
				}
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			if reassignment, ok := reassigningFunctions.Get(operand.Identifier.Id); ok {
				return reassignment
			}
		}
	}
	return nil
}

// localsReassignmentOperands iterates over the given places, as an array of places does
// where upstream replaces the operands of an instruction.
func localsReassignmentOperands(places ...*Place) func(yield func(*Place) bool) {
	return func(yield func(*Place) bool) {
		for _, p := range places {
			if !yield(p) {
				return
			}
		}
	}
}
