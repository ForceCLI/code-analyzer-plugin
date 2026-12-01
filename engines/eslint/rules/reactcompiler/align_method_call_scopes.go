package reactcompiler

// This file is ReactiveScopes/AlignMethodCallScopes.ts.

// AlignMethodCallScopes makes a method call and the load of its property
// either share one scope or have none.
func AlignMethodCallScopes(fn *HIRFunction) {
	// A nil scope stands for upstream's null: the property needs no scope.
	scopeMapping := NewJSMap[IdentifierId, *ReactiveScope]()
	mergedScopes := NewDisjointSet[*ReactiveScope]()

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *MethodCall:
				lvalueScope := lvalue.Identifier.Scope
				propertyScope := value.Property.Identifier.Scope
				if lvalueScope != nil {
					if propertyScope != nil {
						mergedScopes.Union([]*ReactiveScope{lvalueScope, propertyScope})
					} else {
						// The call has a scope and the property does not: the
						// property belongs in the call's scope.
						scopeMapping.Set(value.Property.Identifier.Id, lvalueScope)
					}
				} else if propertyScope != nil {
					scopeMapping.Set(value.Property.Identifier.Id, nil)
				}
			case *FunctionExpression:
				AlignMethodCallScopes(value.LoweredFunc.Func)
			case *ObjectMethod:
				AlignMethodCallScopes(value.LoweredFunc.Func)
			}
		}
	}

	mergedScopes.ForEach(func(scope, root *ReactiveScope) {
		if scope == root {
			return
		}
		root.Range.Start = MakeInstructionId(min(int(scope.Range.Start), int(root.Range.Start)))
		root.Range.End = MakeInstructionId(max(int(scope.Range.End), int(root.Range.End)))
	})

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			if mappedScope, ok := scopeMapping.Get(instr.Lvalue.Identifier.Id); ok {
				instr.Lvalue.Identifier.Scope = mappedScope
			} else if instr.Lvalue.Identifier.Scope != nil {
				if mergedScope, ok := mergedScopes.Find(instr.Lvalue.Identifier.Scope); ok {
					instr.Lvalue.Identifier.Scope = mergedScope
				}
			}
		}
	}
}
