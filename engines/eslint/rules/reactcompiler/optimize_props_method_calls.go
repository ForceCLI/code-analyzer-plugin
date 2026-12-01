package reactcompiler

// This file is Optimization/OptimizePropsMethodCalls.ts.

// OptimizePropsMethodCalls turns each method call whose receiver is the
// props object into a call of the property: props.onClick() becomes
// onClick() with the loaded property as the callee, since props methods
// are not expected to use `this`.
func OptimizePropsMethodCalls(fn *HIRFunction) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			if value, ok := instr.Value.(*MethodCall); ok && IsPropsType(value.Receiver.Identifier) {
				instr.Value = &CallExpression{
					Callee: value.Property,
					Args:   value.Args,
					Loc:    value.Loc,
				}
			}
		}
	}
}
