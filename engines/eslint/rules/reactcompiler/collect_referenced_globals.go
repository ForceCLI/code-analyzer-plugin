package reactcompiler

// This file is ReactiveScopes/CollectReferencedGlobals.ts.

// CollectReferencedGlobals returns the names of the globals that the
// function and the functions nested in it load, in the order in which
// they are first seen.
func CollectReferencedGlobals(fn *ReactiveFunction) *JSSet[string] {
	identifiers := NewJSSet[string]()
	v := &collectReferencedGlobalsVisitor{}
	v.SetSelf(v)
	VisitReactiveFunction[*JSSet[string]](fn, v, identifiers)
	return identifiers
}

type collectReferencedGlobalsVisitor struct {
	ReactiveVisitorBase[*JSSet[string]]
}

func (v *collectReferencedGlobalsVisitor) VisitValue(id InstructionId, value ReactiveValue, state *JSSet[string]) {
	v.TraverseValue(id, value, state)
	switch val := value.(type) {
	case *FunctionExpression:
		v.VisitHirFunction(val.LoweredFunc.Func, state)
	case *ObjectMethod:
		v.VisitHirFunction(val.LoweredFunc.Func, state)
	case *LoadGlobal:
		state.Add(val.Binding.Name)
	}
}
