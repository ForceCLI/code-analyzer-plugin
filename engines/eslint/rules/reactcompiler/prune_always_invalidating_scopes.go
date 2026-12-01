package reactcompiler

// This file is ReactiveScopes/PruneAlwaysInvalidatingScopes.ts.

// PruneAlwaysInvalidatingScopes prunes the scopes that depend on a value
// that is new on every render and not memoized (an array, object, JSX or
// new expression outside any scope): such a scope invalidates on every
// render, so its comparisons are wasted. Function calls may return
// primitives and so are assumed not to invalidate.
func PruneAlwaysInvalidatingScopes(fn *ReactiveFunction) {
	t := &pruneAlwaysInvalidatingTransform{
		alwaysInvalidatingValues: NewJSSet[*Identifier](),
		unmemoizedValues:         NewJSSet[*Identifier](),
	}
	t.SetSelf(t)
	VisitReactiveFunction[bool](fn, t, false)
}

// pruneAlwaysInvalidatingTransform's state is whether the statement is
// within a scope.
type pruneAlwaysInvalidatingTransform struct {
	ReactiveTransformBase[bool]
	alwaysInvalidatingValues *JSSet[*Identifier]
	unmemoizedValues         *JSSet[*Identifier]
}

func (t *pruneAlwaysInvalidatingTransform) TransformInstruction(instruction *ReactiveInstruction, withinScope bool) Transformed {
	t.Self.VisitInstruction(instruction, withinScope)
	lvalue := instruction.Lvalue
	switch value := instruction.Value.(type) {
	case *ArrayExpression, *ObjectExpression, *JsxExpression, *JsxFragment, *NewExpression:
		if lvalue != nil {
			t.alwaysInvalidatingValues.Add(lvalue.Identifier)
			if !withinScope {
				t.unmemoizedValues.Add(lvalue.Identifier)
			}
		}
	case *StoreLocal:
		if t.alwaysInvalidatingValues.Has(value.Value.Identifier) {
			t.alwaysInvalidatingValues.Add(value.Lvalue.Place.Identifier)
		}
		if t.unmemoizedValues.Has(value.Value.Identifier) {
			t.unmemoizedValues.Add(value.Lvalue.Place.Identifier)
		}
	case *LoadLocal:
		if lvalue != nil && t.alwaysInvalidatingValues.Has(value.Place.Identifier) {
			t.alwaysInvalidatingValues.Add(lvalue.Identifier)
		}
		if lvalue != nil && t.unmemoizedValues.Has(value.Place.Identifier) {
			t.unmemoizedValues.Add(lvalue.Identifier)
		}
	}
	return Transformed{Kind: TransformKeep}
}

func (t *pruneAlwaysInvalidatingTransform) TransformScope(scopeBlock *ReactiveScopeBlock, _ bool) Transformed {
	t.Self.VisitScope(scopeBlock, true)
	for dep := range scopeBlock.Scope.Dependencies.All() {
		if t.unmemoizedValues.Has(dep.Identifier) {
			// The scope depends on a value that invalidates on every
			// render, so the scope does too.
			for _, decl := range scopeBlock.Scope.Declarations.All() {
				if t.alwaysInvalidatingValues.Has(decl.Identifier) {
					t.unmemoizedValues.Add(decl.Identifier)
				}
			}
			for identifier := range scopeBlock.Scope.Reassignments.All() {
				if t.alwaysInvalidatingValues.Has(identifier) {
					t.unmemoizedValues.Add(identifier)
				}
			}
			return Transformed{Kind: TransformReplace, Value: &PrunedReactiveScopeBlock{
				Scope:        scopeBlock.Scope,
				Instructions: scopeBlock.Instructions,
			}}
		}
	}
	return Transformed{Kind: TransformKeep}
}
