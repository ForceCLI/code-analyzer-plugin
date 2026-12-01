package reactcompiler

import (
	"regexp"
	"testing"
)

// mergeScopesTestIdentifier returns an identifier with the given id as its
// declaration id and type.
func mergeScopesTestIdentifier(id int, t Type) *Identifier {
	return &Identifier{
		Id:            MakeIdentifierId(id),
		DeclarationId: MakeDeclarationId(id),
		MutableRange:  &MutableRange{},
		Type:          t,
		Loc:           GeneratedSource,
	}
}

func mergeScopesTestPlace(identifier *Identifier) *Place {
	return &Place{Identifier: identifier, Effect: EffectRead, Loc: GeneratedSource}
}

// mergeScopesTestScope returns a scope with the range, dependencies and
// declarations.
func mergeScopesTestScope(id, start, end int, dependencies []*Identifier, declarations ...*Identifier) *ReactiveScope {
	scope := &ReactiveScope{
		Id:            MakeScopeId(id),
		Range:         &MutableRange{Start: MakeInstructionId(start), End: MakeInstructionId(end)},
		Dependencies:  NewJSSet[*ReactiveScopeDependency](),
		Declarations:  NewJSMap[IdentifierId, *ReactiveScopeDeclaration](),
		Reassignments: NewJSSet[*Identifier](),
		Merged:        NewJSSet[ScopeId](),
		Loc:           GeneratedSource,
	}
	for _, dep := range dependencies {
		scope.Dependencies.Add(&ReactiveScopeDependency{Identifier: dep, Reactive: true, Path: DependencyPath{}, Loc: GeneratedSource})
	}
	for _, decl := range declarations {
		scope.Declarations.Set(decl.Id, &ReactiveScopeDeclaration{Identifier: decl, Scope: scope})
	}
	return scope
}

func mergeScopesTestInstruction(id int, lvalue *Identifier, value InstructionValue) ReactiveStatement {
	return &ReactiveInstructionStatement{Instruction: &ReactiveInstruction{
		Id:     MakeInstructionId(id),
		Lvalue: mergeScopesTestPlace(lvalue),
		Value:  value,
		Loc:    GeneratedSource,
	}}
}

func scopeLines(dump string) []string {
	return regexp.MustCompile(`(?m)^ *(?:<pruned> )?scope @\d+ .*$`).FindAllString(dump, -1)
}

func TestMergeReactiveScopesThatInvalidateTogether_merges_a_scope_into_the_preceding_scope_whose_output_it_reads(t *testing.T) {
	d, reasons := compileFunctionDumps(t, "function Component(props) {\n  const a = [props.x];\n  return <div>{a}</div>;\n}\n")
	before, after := scopeLines(d["PruneUnusedScopes"]), scopeLines(d["MergeReactiveScopesThatInvalidateTogether"])
	if len(before) != 2 || len(after) != 1 {
		t.Fatalf("got %d scopes before and %d after, want 2 and 1:\n%s", len(before), len(after), d["MergeReactiveScopesThatInvalidateTogether"])
	}
	// The array is only read by the JSX, so the merged scope declares only
	// the JSX element, and its range ends where the JSX element's did.
	m := regexp.MustCompile(`scope @\d+ \[(\d+):(\d+)\] .*declarations=\[\$\d+_@(\d+)\]`).FindStringSubmatch(after[0])
	if m == nil || m[3] == "0" {
		t.Errorf("the merged scope does not declare only the JSX element: %s", after[0])
	}
	if len(reasons) != 0 {
		t.Errorf("errors %q", reasons)
	}
}

func TestMergeReactiveScopesThatInvalidateTogether_does_not_merge_a_scope_when_a_value_in_between_is_used_after_it(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const a = [props.x];\n  const b = [props.x];\n  return <div>{a}{b}</div>;\n}\n")
	if got := len(scopeLines(d["MergeReactiveScopesThatInvalidateTogether"])); got != 3 {
		t.Errorf("got %d scopes, want 3:\n%s", got, d["MergeReactiveScopesThatInvalidateTogether"])
	}
}

func TestMergeReactiveScopesThatInvalidateTogether_flattens_a_nested_scope_with_the_dependencies_of_its_parent(t *testing.T) {
	x := mergeScopesTestIdentifier(1, MakeType())
	a := mergeScopesTestIdentifier(2, &ObjectType{ShapeId: BuiltInArrayId})
	b := mergeScopesTestIdentifier(3, &ObjectType{ShapeId: BuiltInArrayId})
	inner := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(1, 2, 3, []*Identifier{x}, b),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(2, b, &ArrayExpression{Elements: []Argument{mergeScopesTestPlace(x)}})),
	}
	outer := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(0, 1, 4, []*Identifier{x}, a),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(1, a, &ArrayExpression{}), inner),
	}
	fn := &ReactiveFunction{Body: NewReactiveBlock(outer)}
	MergeReactiveScopesThatInvalidateTogether(fn)
	if len(*outer.Instructions) != 2 {
		t.Fatalf("got %d statements in the outer scope, want 2", len(*outer.Instructions))
	}
	if _, ok := (*outer.Instructions)[1].(*ReactiveInstructionStatement); !ok {
		t.Errorf("the inner scope was not replaced by its instructions: %T", (*outer.Instructions)[1])
	}
}

func TestMergeReactiveScopesThatInvalidateTogether_does_not_merge_scopes_across_a_terminal(t *testing.T) {
	x := mergeScopesTestIdentifier(1, MakeType())
	a := mergeScopesTestIdentifier(2, &ObjectType{ShapeId: BuiltInArrayId})
	b := mergeScopesTestIdentifier(3, &ObjectType{ShapeId: BuiltInArrayId})
	first := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(0, 1, 2, []*Identifier{x}, a),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(1, a, &ArrayExpression{})),
	}
	second := &ReactiveScopeBlock{
		Scope:        mergeScopesTestScope(1, 3, 4, []*Identifier{x}, b),
		Instructions: NewReactiveBlock(mergeScopesTestInstruction(3, b, &ArrayExpression{})),
	}
	label := &ReactiveTerminalStatement{Terminal: &ReactiveLabelTerminal{Block: NewReactiveBlock(), Id: 2, Loc: GeneratedSource}}
	fn := &ReactiveFunction{Body: NewReactiveBlock(first, label, second)}
	MergeReactiveScopesThatInvalidateTogether(fn)
	if len(*fn.Body) != 3 {
		t.Errorf("got %d statements, want the 3 statements unchanged", len(*fn.Body))
	}

	// Without the terminal, the scopes have equal dependencies and merge.
	fn = &ReactiveFunction{Body: NewReactiveBlock(first, second)}
	MergeReactiveScopesThatInvalidateTogether(fn)
	if len(*fn.Body) != 1 || first.Scope.Range.End != 4 || !first.Scope.Merged.Has(1) {
		t.Errorf("got %d statements, range end %d, merged %v; want 1 statement, end 4 and scope 1 merged", len(*fn.Body), first.Scope.Range.End, first.Scope.Merged.Values())
	}
}

func TestIsAlwaysInvalidatingType_is_true_for_arrays_objects_functions_and_jsx(t *testing.T) {
	cases := []struct {
		t    Type
		want bool
	}{
		{&ObjectType{ShapeId: BuiltInArrayId}, true},
		{&ObjectType{ShapeId: BuiltInObjectId}, true},
		{&ObjectType{ShapeId: BuiltInFunctionId}, true},
		{&ObjectType{ShapeId: BuiltInJsxId}, true},
		{&ObjectType{ShapeId: "BuiltInMap"}, false},
		{&FunctionType{ShapeId: "BuiltInFunction"}, true},
		{&PrimitiveType{}, false},
		{MakeType(), false},
	}
	for _, c := range cases {
		if got := IsAlwaysInvalidatingType(c.t); got != c.want {
			t.Errorf("IsAlwaysInvalidatingType(%s) = %v, want %v", PrintType(c.t), got, c.want)
		}
	}
}
