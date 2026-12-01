package reactcompiler

// This file is Validation/ValidateNoJSXInTryStatement.ts.

// ValidateNoJSXInTryStatement returns an error for each JSX expression or
// fragment created inside a try block: React renders components lazily,
// so the try/catch cannot catch their rendering errors. JSX in a catch
// block is allowed unless that catch is itself inside an outer try. It
// returns nil when there is no error.
func ValidateNoJSXInTryStatement(fn *HIRFunction) *CompilerError {
	var activeTryBlocks []BlockId
	errors := NewCompilerError()
	for _, block := range fn.Body.Blocks.All() {
		RetainWhere(&activeTryBlocks, func(id BlockId, _ int) bool { return id != block.Id })

		if len(activeTryBlocks) != 0 {
			for _, instr := range block.Instructions {
				switch value := instr.Value.(type) {
				case *JsxExpression, *JsxFragment:
					errors.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryErrorBoundaries,
						Reason:      "Avoid constructing JSX within try/catch",
						Description: Str("React does not immediately render components when JSX is rendered, so any errors from this component will not be caught by the try/catch. To catch errors in rendering a given component, wrap that component in an error boundary. (https://react.dev/reference/react/Component#catching-rendering-errors-with-an-error-boundary)"),
					}).WithDetails(CompilerDiagnosticDetail{
						Kind:    DiagnosticDetailError,
						Loc:     value.GetLoc(),
						Message: Str("Avoid constructing JSX within try/catch"),
					}))
				}
			}
		}

		if terminal, ok := block.Terminal.(*TryTerminal); ok {
			activeTryBlocks = append(activeTryBlocks, terminal.Handler)
		}
	}
	if errors.HasAnyErrors() {
		return errors
	}
	return nil
}
