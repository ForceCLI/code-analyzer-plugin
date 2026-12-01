package reactcompiler

import "testing"

func TestPruneAlwaysInvalidatingScopes_prunes_the_scopes_that_depend_on_an_unmemoized_new_value(t *testing.T) {
	a := mergeScopesTestIdentifier(1, &ObjectType{ShapeId: BuiltInArrayId})
	b := mergeScopesTestIdentifier(2, &ObjectType{ShapeId: BuiltInObjectId})
	c := mergeScopesTestIdentifier(3, &ObjectType{ShapeId: BuiltInObjectId})
	d := mergeScopesTestIdentifier(4, &ObjectType{ShapeId: BuiltInObjectId})
	props := mergeScopesTestIdentifier(5, &ObjectType{ShapeId: "BuiltInProps"})
	// [1] a = [] outside any scope; scope @0 depends on a and declares b;
	// scope @1 depends on b, which became unmemoized with the pruning of
	// @0; scope @2 depends only on props.
	first := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(0, 2, 3, []*Identifier{a}, b),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(2, b, &ObjectExpression{})),
	}
	second := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(1, 3, 4, []*Identifier{b}, c),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(3, c, &ObjectExpression{})),
	}
	third := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(2, 4, 5, []*Identifier{props}, d),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(4, d, &ObjectExpression{})),
	}
	fn := &ReactiveFunction{Body: NewReactiveBlock(mergeScopesTestInstruction(1, a, &ArrayExpression{}), first, second, third)}
	PruneAlwaysInvalidatingScopes(fn)
	body := *fn.Body
	if len(body) != 4 {
		t.Fatalf("got %d statements, want 4", len(body))
	}
	for i, want := range []string{"instruction", "pruned-scope", "pruned-scope", "scope"} {
		if got := body[i].ReactiveStatementKind(); got != want {
			t.Errorf("statement %d is %s, want %s", i, got, want)
		}
	}
	if pruned, ok := body[1].(*PrunedReactiveScopeBlock); !ok || pruned.Instructions != first.Instructions {
		t.Errorf("the pruned scope does not keep the statements of the scope")
	}
}
