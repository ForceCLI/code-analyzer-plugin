package reactcompiler

// This file is ReactiveScopes/AlignObjectMethodScopes.ts.

// findScopesToMerge groups the scope of each object expression with the
// scopes of the object methods it contains.
func findScopesToMerge(fn *HIRFunction) *DisjointSet[*ReactiveScope] {
	objectMethodDecls := NewJSSet[*Identifier]()
	mergeScopesBuilder := NewDisjointSet[*ReactiveScope]()

	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *ObjectMethod:
				objectMethodDecls.Add(lvalue.Identifier)
			case *ObjectExpression:
				for operand := range EachInstructionValueOperand(value) {
					if objectMethodDecls.Has(operand.Identifier) {
						operandScope := operand.Identifier.Scope
						lvalueScope := lvalue.Identifier.Scope
						Invariant(operandScope != nil && lvalueScope != nil, InvariantOptions{
							Reason: "Internal error: Expected all ObjectExpressions and ObjectMethods to have non-null scope.",
							Loc:    GeneratedSource,
						})
						mergeScopesBuilder.Union([]*ReactiveScope{operandScope, lvalueScope})
					}
				}
			}
		}
	}
	return mergeScopesBuilder
}

// AlignObjectMethodScopes gives object methods the scope of the object
// expressions that contain them, since codegen must inline an object
// method's definition in its object.
func AlignObjectMethodScopes(fn *HIRFunction) {
	// Scopes are disjoint across functions, so inner functions are
	// handled on their own.
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *ObjectMethod:
				AlignObjectMethodScopes(value.LoweredFunc.Func)
			case *FunctionExpression:
				AlignObjectMethodScopes(value.LoweredFunc.Func)
			}
		}
	}

	scopeGroupsMap := findScopesToMerge(fn).Canonicalize()
	// Merge the affected scopes into their roots.
	for scope, root := range scopeGroupsMap.All() {
		if scope != root {
			root.Range.Start = MakeInstructionId(min(int(scope.Range.Start), int(root.Range.Start)))
			root.Range.End = MakeInstructionId(max(int(scope.Range.End), int(root.Range.End)))
		}
	}

	// Point the identifiers of merged scopes at the roots.
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			identifier := instr.Lvalue.Identifier
			if identifier.Scope != nil {
				if root, ok := scopeGroupsMap.Get(identifier.Scope); ok && root != nil {
					identifier.Scope = root
				}
			}
		}
	}
}
