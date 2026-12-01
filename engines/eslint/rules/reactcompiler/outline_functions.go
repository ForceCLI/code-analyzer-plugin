package reactcompiler

// This file is Optimization/OutlineFunctions.ts.

// OutlineFunctions moves anonymous function expressions that capture no
// context variables and are not fbt operands out of the function: each
// becomes an outlined function of the environment with a new globally
// unique name, and its instruction loads that name as a global.
func OutlineFunctions(fn *HIRFunction, fbtOperands *JSSet[IdentifierId]) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *FunctionExpression:
				// Inner functions may have functions to outline as well.
				OutlineFunctions(value.LoweredFunc.Func, fbtOperands)
			case *ObjectMethod:
				OutlineFunctions(value.LoweredFunc.Func, fbtOperands)
			}
			value, ok := instr.Value.(*FunctionExpression)
			if !ok {
				continue
			}
			loweredFunc := value.LoweredFunc.Func
			if len(loweredFunc.Context) == 0 && loweredFunc.Id == nil && !fbtOperands.Has(instr.Lvalue.Identifier.Id) {
				id := fn.Env.GenerateGloballyUniqueIdentifierName(loweredFunc.NameHint)
				name := id.Value
				loweredFunc.Id = &name
				fn.Env.OutlineFunction(loweredFunc, "")
				instr.Value = &LoadGlobal{
					Binding: NonLocalBinding{Kind: NonLocalGlobal, Name: name},
					Loc:     value.Loc,
				}
			}
		}
	}
}
