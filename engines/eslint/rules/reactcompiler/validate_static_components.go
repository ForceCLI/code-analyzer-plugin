package reactcompiler

// This file is Validation/ValidateStaticComponents.ts.

// ValidateStaticComponents returns an error for each JSX element whose tag
// is a value created during render (by a function expression, a call or a
// new expression), whose identity changes on each render and so resets
// the component's state. It returns nil when there is no error.
func ValidateStaticComponents(fn *HIRFunction) *CompilerError {
	err := NewCompilerError()
	knownDynamicComponents := NewJSMap[IdentifierId, *SourceLocation]()
	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			for _, operand := range phi.Operands.All() {
				if loc, ok := knownDynamicComponents.Get(operand.Identifier.Id); ok && loc != nil {
					knownDynamicComponents.Set(phi.Place.Identifier.Id, loc)
					break
				}
			}
		}
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *FunctionExpression, *NewExpression, *MethodCall, *CallExpression:
				knownDynamicComponents.Set(lvalue.Identifier.Id, value.GetLoc())
			case *LoadLocal:
				if loc, ok := knownDynamicComponents.Get(value.Place.Identifier.Id); ok && loc != nil {
					knownDynamicComponents.Set(lvalue.Identifier.Id, loc)
				}
			case *StoreLocal:
				if loc, ok := knownDynamicComponents.Get(value.Value.Identifier.Id); ok && loc != nil {
					knownDynamicComponents.Set(lvalue.Identifier.Id, loc)
					knownDynamicComponents.Set(value.Lvalue.Place.Identifier.Id, loc)
				}
			case *JsxExpression:
				tag, ok := value.Tag.(*Place)
				if !ok {
					continue
				}
				if location, ok := knownDynamicComponents.Get(tag.Identifier.Id); ok && location != nil {
					err.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryStaticComponents,
						Reason:      "Cannot create components during render",
						Description: Str("Components created during render will reset their state each time they are created. Declare components outside of render"),
					}).WithDetails(CompilerDiagnosticDetail{
						Kind:    DiagnosticDetailError,
						Loc:     tag.Loc,
						Message: Str("This component is created during render"),
					}).WithDetails(CompilerDiagnosticDetail{
						Kind:    DiagnosticDetailError,
						Loc:     location,
						Message: Str("The component is created during render here"),
					}))
				}
			}
		}
	}
	if err.HasAnyErrors() {
		return err
	}
	return nil
}
