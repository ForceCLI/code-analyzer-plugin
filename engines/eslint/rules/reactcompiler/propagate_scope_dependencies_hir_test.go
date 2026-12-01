package reactcompiler

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// scopeDependencyReasons match the reasons of the errors that
// PropagateScopeDependenciesHIR and the files it uses raise, including
// those of ScopeBlockTraversal.
var scopeDependencyReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("[PropagateScopeDependencies] Scope not found in tracked blocks"),
	regexp.QuoteMeta("[PropagateScopeDeps]: Unexpected scope mismatch"),
	regexp.QuoteMeta("[HoistablePropertyLoads] Found inconsistencies in `reactive` flag when deduping identifier reads within the same scope"),
	`Bad node .*?, kind: .*?`,
	regexp.QuoteMeta("[CollectHoistablePropertyLoads] fixed point iteration did not terminate after 100 loops"),
	regexp.QuoteMeta("Unexpected null"),
	regexp.QuoteMeta("Conflicting access types"),
	regexp.QuoteMeta("[DeriveMinimalDependenciesHIR] Conflicting reactive root flag"),
	regexp.QuoteMeta("[OptionalChainDeps] Inconsistent optional chaining property load"),
	regexp.QuoteMeta("[OptionalChainDeps] Unexpected storeLocal"),
	regexp.QuoteMeta("Unexpected alternate structure"),
	regexp.QuoteMeta("[OptionalChainDeps] Expect base case to be always optional"),
	regexp.QuoteMeta("[OptionalChainDeps] Unexpected test expression"),
	regexp.QuoteMeta("[OptionalChainDeps] Unexpected instructions an inner optional block. " +
		"This indicates that the compiler may be incorrectly concatenating two unrelated optional chains"),
	regexp.QuoteMeta("[OptionalChainDeps] Unexpected optional goto-fallthrough"),
	regexp.QuoteMeta("Expected traversed block fallthrough to match top-most active scope"),
	regexp.QuoteMeta("Expected unique scope blocks and fallthroughs"),
}, "|") + `)$`)

// scopeDepsIdentifier returns a named identifier, or a temporary when
// name is "".
func scopeDepsIdentifier(id IdentifierId, name string) *Identifier {
	identifier := MakeTemporaryIdentifier(id, GeneratedSource)
	if name != "" {
		identifier.Name = MakeIdentifierName(name)
	}
	return identifier
}

func scopeDepsPlace(identifier *Identifier) *Place {
	return &Place{Identifier: identifier, Effect: EffectRead, Loc: GeneratedSource}
}

func scopeDepsInstr(id InstructionId, lvalue *Identifier, value InstructionValue) *Instruction {
	return &Instruction{Id: id, Lvalue: scopeDepsPlace(lvalue), Value: value, Loc: GeneratedSource}
}

func printDependencies(deps *JSSet[*ReactiveScopeDependency]) []string {
	var out []string
	for dep := range deps.All() {
		out = append(out, printName(dep.Identifier.Name)+"$"+itoa(int(dep.Identifier.Id))+printDependencyPath(dep.Path))
	}
	return out
}

func stringProperty(s string) PropertyLiteral { return MakeStringPropertyLiteral(s) }

func TestPropagateScopeDependenciesHIR_takes_a_property_of_a_parameter_as_a_dependency_and_declares_a_value_used_after_the_scope(t *testing.T) {
	props := scopeDepsIdentifier(1, "props")
	t1, t2, t3 := scopeDepsIdentifier(2, ""), scopeDepsIdentifier(3, ""), scopeDepsIdentifier(4, "")
	scope := &ReactiveScope{
		Id:            0,
		Range:         &MutableRange{Start: 3, End: 6},
		Dependencies:  NewJSSet[*ReactiveScopeDependency](),
		Declarations:  NewJSMap[IdentifierId, *ReactiveScopeDeclaration](),
		Reassignments: NewJSSet[*Identifier](),
		Merged:        NewJSSet[ScopeId](),
		Loc:           GeneratedSource,
	}
	t3.Scope = scope
	t3.MutableRange = scope.Range
	// The props of a component are reactive.
	reactive := func(place *Place) *Place {
		place.Reactive = true
		return place
	}
	fn := passTestFunction(t,
		passTestBlock(0, &ReactiveScopeTerminal{Id: 2, Scope: scope, Block: 1, Fallthrough: 2, Loc: GeneratedSource},
			scopeDepsInstr(1, t1, &LoadLocal{Place: reactive(scopeDepsPlace(props)), Loc: GeneratedSource})),
		passTestBlock(1, &GotoTerminal{Id: 5, Block: 2, Variant: GotoVariantBreak, Loc: GeneratedSource},
			scopeDepsInstr(3, t2, &PropertyLoad{Object: reactive(scopeDepsPlace(t1)), Property: stringProperty("a"), Loc: GeneratedSource}),
			scopeDepsInstr(4, t3, &ArrayExpression{Elements: []Argument{reactive(scopeDepsPlace(t2))}, Loc: GeneratedSource})),
		passTestBlock(2, &ReturnTerminal{Id: 6, ReturnVariant: ReturnVariantExplicit, Value: scopeDepsPlace(t3), Loc: GeneratedSource}),
	)
	fn.FnType = ReactFunctionComponent
	fn.Params = []Argument{reactive(scopeDepsPlace(props))}

	PropagateScopeDependenciesHIR(fn)

	if got, want := printDependencies(scope.Dependencies), []string{"props$1.a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %v, want %v", got, want)
	}
	if got := scope.Declarations.Keys(); !reflect.DeepEqual(got, []IdentifierId{4}) {
		t.Errorf("declarations = %v, want [4]", got)
	}
}

func TestPropagateScopeDependenciesHIR_does_not_take_a_value_declared_in_the_scope_as_a_dependency(t *testing.T) {
	x := scopeDepsIdentifier(1, "x")
	t1, t2 := scopeDepsIdentifier(2, ""), scopeDepsIdentifier(3, "")
	scope := &ReactiveScope{
		Range:         &MutableRange{Start: 2, End: 5},
		Dependencies:  NewJSSet[*ReactiveScopeDependency](),
		Declarations:  NewJSMap[IdentifierId, *ReactiveScopeDeclaration](),
		Reassignments: NewJSSet[*Identifier](),
		Merged:        NewJSSet[ScopeId](),
		Loc:           GeneratedSource,
	}
	fn := passTestFunction(t,
		passTestBlock(0, &ReactiveScopeTerminal{Id: 1, Scope: scope, Block: 1, Fallthrough: 2, Loc: GeneratedSource}),
		passTestBlock(1, &GotoTerminal{Id: 4, Block: 2, Variant: GotoVariantBreak, Loc: GeneratedSource},
			scopeDepsInstr(2, t1, &ObjectExpression{Loc: GeneratedSource}),
			scopeDepsInstr(3, t2, &StoreLocal{Lvalue: LValue{Place: scopeDepsPlace(x), Kind: InstructionKindConst}, Value: scopeDepsPlace(t1), Loc: GeneratedSource})),
		passTestBlock(2, &ReturnTerminal{Id: 5, ReturnVariant: ReturnVariantExplicit, Value: scopeDepsPlace(x), Loc: GeneratedSource}),
	)
	fn.FnType = ReactFunctionHook

	PropagateScopeDependenciesHIR(fn)

	if n := scope.Dependencies.Len(); n != 0 {
		t.Errorf("%d dependencies, want none: %v", n, printDependencies(scope.Dependencies))
	}
	if got := scope.Declarations.Keys(); !reflect.DeepEqual(got, []IdentifierId{1}) {
		t.Errorf("declarations = %v, want [1] (x)", got)
	}
}

func TestReactiveScopeDependencyTreeHIR_truncates_a_dependency_at_its_first_property_that_is_not_hoistable(t *testing.T) {
	a := scopeDepsIdentifier(1, "a")
	path := func(entries ...DependencyPathEntry) DependencyPath { return entries }
	entry := func(name string, optional bool) DependencyPathEntry {
		return DependencyPathEntry{Property: stringProperty(name), Optional: optional, Loc: GeneratedSource}
	}
	tree := NewReactiveScopeDependencyTreeHIR([]*ReactiveScopeDependency{
		{Identifier: a, Path: path(entry("b", false)), Loc: GeneratedSource},
	})
	tree.AddDependency(&ReactiveScopeDependency{Identifier: a, Path: path(entry("b", false), entry("c", false), entry("d", false)), Loc: GeneratedSource})
	if got, want := printDependencies(tree.DeriveMinimalDependencies()), []string{"a$1.b.c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("minimal dependencies = %v, want %v", got, want)
	}
}

func TestReactiveScopeDependencyTreeHIR_keeps_optional_loads_from_an_object_that_is_not_hoistable(t *testing.T) {
	a := scopeDepsIdentifier(1, "a")
	entry := func(name string, optional bool) DependencyPathEntry {
		return DependencyPathEntry{Property: stringProperty(name), Optional: optional, Loc: GeneratedSource}
	}
	tree := NewReactiveScopeDependencyTreeHIR(nil)
	tree.AddDependency(&ReactiveScopeDependency{Identifier: a, Path: DependencyPath{entry("b", true), entry("c", true)}, Loc: GeneratedSource})
	tree.AddDependency(&ReactiveScopeDependency{Identifier: a, Path: DependencyPath{entry("x", false)}, Loc: GeneratedSource})
	if got, want := printDependencies(tree.DeriveMinimalDependencies()), []string{"a$1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("minimal dependencies = %v, want %v (a.x is not hoistable, which makes a a dependency)", got, want)
	}

	tree = NewReactiveScopeDependencyTreeHIR(nil)
	tree.AddDependency(&ReactiveScopeDependency{Identifier: a, Path: DependencyPath{entry("b", true), entry("c", true)}, Loc: GeneratedSource})
	if got, want := printDependencies(tree.DeriveMinimalDependencies()), []string{"a$1?.b?.c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("minimal dependencies = %v, want %v", got, want)
	}
}

func TestReactiveScopeDependencyTreeHIR_makes_an_optional_load_unconditional_from_a_hoistable_object(t *testing.T) {
	a := scopeDepsIdentifier(1, "a")
	tree := NewReactiveScopeDependencyTreeHIR([]*ReactiveScopeDependency{{Identifier: a, Path: DependencyPath{}, Loc: GeneratedSource}})
	tree.AddDependency(&ReactiveScopeDependency{Identifier: a, Path: DependencyPath{{Property: stringProperty("b"), Optional: true, Loc: GeneratedSource}}, Loc: GeneratedSource})
	if got, want := printDependencies(tree.DeriveMinimalDependencies()), []string{"a$1.b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("minimal dependencies = %v, want %v", got, want)
	}
}

func TestMergePropertyAccessTypes_is_unconditional_unless_both_are_optional_and_a_dependency_if_either_is(t *testing.T) {
	for _, c := range []struct{ a, b, want propertyAccessType }{
		{optionalAccess, optionalAccess, optionalAccess},
		{optionalAccess, optionalDependency, optionalDependency},
		{unconditionalAccess, optionalDependency, unconditionalDependency},
		{unconditionalAccess, optionalAccess, unconditionalAccess},
		{optionalDependency, unconditionalAccess, unconditionalDependency},
		{unconditionalDependency, unconditionalDependency, unconditionalDependency},
	} {
		if got := mergePropertyAccessTypes(c.a, c.b); got != c.want {
			t.Errorf("merge(%s, %s) = %s, want %s", c.a, c.b, got, c.want)
		}
	}
}

func TestStack_push_and_pop_leave_the_original_stack_unchanged(t *testing.T) {
	empty := EmptyStack[int]()
	one := empty.Push(1)
	two := one.Push(2)
	if v, ok := two.Value(); !ok || v != 2 {
		t.Errorf("top of two = %v %v, want 2", v, ok)
	}
	if v, ok := two.Pop().Value(); !ok || v != 1 {
		t.Errorf("top after pop = %v %v, want 1", v, ok)
	}
	if v, ok := one.Value(); !ok || v != 1 {
		t.Errorf("top of one = %v %v, want 1", v, ok)
	}
	if _, ok := empty.Pop().Value(); ok {
		t.Error("the empty stack pops to a non-empty one")
	}
	var each []int
	two.Each(func(v int) { each = append(each, v) })
	if !reflect.DeepEqual(each, []int{2, 1}) || !two.Contains(1) || two.Contains(3) || empty.Find(func(int) bool { return true }) {
		t.Errorf("each = %v, contains 1 %v, contains 3 %v", each, two.Contains(1), two.Contains(3))
	}
}

func TestReduceMaybeOptionalChains_replaces_an_optional_load_from_a_non_null_object(t *testing.T) {
	a := scopeDepsIdentifier(1, "a")
	registry := newPropertyPathRegistry()
	root := registry.getOrCreateIdentifier(a, false, GeneratedSource)
	optional := registry.getOrCreateProperty(&ReactiveScopeDependency{Identifier: a, Path: DependencyPath{{Property: stringProperty("b"), Optional: true, Loc: GeneratedSource}}, Loc: GeneratedSource})
	nodes := NewJSSet(root, optional)
	reduceMaybeOptionalChains(nodes, registry)
	var got []string
	for n := range nodes.All() {
		got = append(got, printDependencyPath(n.FullPath.Path))
	}
	if want := []string{"", ".b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("nodes = %q, want %q", got, want)
	}
}

func TestGetAssumedInvokedFunctions_includes_a_function_called_by_a_returned_function(t *testing.T) {
	inner := passTestFunction(t, passTestBlock(10, &ReturnTerminal{Id: 1, ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}))
	innerLowered := &LoweredFunction{Func: inner}
	f, g := scopeDepsIdentifier(1, ""), scopeDepsIdentifier(2, "")
	callResult := scopeDepsIdentifier(3, "")
	callerBody := passTestFunction(t, passTestBlock(11, &ReturnTerminal{Id: 2, ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource},
		scopeDepsInstr(1, callResult, &CallExpression{Callee: scopeDepsPlace(f), Loc: GeneratedSource})))
	callerLowered := &LoweredFunction{Func: callerBody}
	fn := passTestFunction(t,
		passTestBlock(0, &ReturnTerminal{Id: 3, ReturnVariant: ReturnVariantExplicit, Value: scopeDepsPlace(g), Loc: GeneratedSource},
			scopeDepsInstr(1, f, &FunctionExpression{LoweredFunc: innerLowered, Type: "ArrowFunctionExpression", Loc: GeneratedSource}),
			scopeDepsInstr(2, g, &FunctionExpression{LoweredFunc: callerLowered, Type: "ArrowFunctionExpression", Loc: GeneratedSource})),
	)
	invoked := getAssumedInvokedFunctions(fn, nil)
	if !invoked.Has(callerLowered) || !invoked.Has(innerLowered) || invoked.Len() != 2 {
		t.Errorf("assumed invoked: caller %v, inner %v, %d functions; want both", invoked.Has(callerLowered), invoked.Has(innerLowered), invoked.Len())
	}
}

// hirAtPassLogger runs a function on the HIR of each compiled function
// when the pipeline logs the named pass.
type hirAtPassLogger struct {
	pass string
	fn   func(*HIRFunction)
}

func (l *hirAtPassLogger) LogEvent(_ *string, event LoggerEvent) {}

func (l *hirAtPassLogger) DebugLogIRs(value CompilerPipelineValue) {
	if value.Kind == "hir" && value.Name == l.pass {
		l.fn(value.HIR)
	}
}

func withHIRAtPass(t *testing.T, code, pass string, fn func(*HIRFunction)) {
	t.Helper()
	options, err := ParsePluginOptions(MergeRuleOptions(nil))
	if err != nil {
		t.Fatal(err)
	}
	ast, err := babel.Parse(code, "/project/test.js")
	if err != nil {
		t.Fatal(err)
	}
	called := false
	runBabelPlugin(ast, code, "/project/test.js", options, &hirAtPassLogger{pass: pass, fn: func(hir *HIRFunction) {
		called = true
		fn(hir)
	}})
	if !called {
		t.Fatalf("the pipeline did not log %s", pass)
	}
}

func TestCollectOptionalChainSidemap_maps_the_temporaries_of_an_optional_chain_to_its_paths(t *testing.T) {
	withHIRAtPass(t, "function Component(props) {\n  const a = props.a;\n  return <div>{a?.b.c}</div>;\n}\n", "InferReactiveScopeVariables", func(fn *HIRFunction) {
		sidemap := CollectOptionalChainSidemap(fn)
		paths := map[string]bool{}
		for _, dep := range sidemap.TemporariesReadInOptional.All() {
			paths[printName(dep.Identifier.Name)+printDependencyPath(dep.Path)] = true
		}
		if want := map[string]bool{"a?.b": true, "a?.b.c": true}; !reflect.DeepEqual(paths, want) {
			t.Errorf("paths = %v, want %v", paths, want)
		}
		var hoistable []string
		for _, dep := range sidemap.HoistableObjects.All() {
			hoistable = append(hoistable, printName(dep.Identifier.Name)+printDependencyPath(dep.Path))
		}
		if want := []string{"a?.b"}; !reflect.DeepEqual(hoistable, want) {
			t.Errorf("hoistable objects = %v, want %v", hoistable, want)
		}
		// Each matched optional records its StoreLocal and test terminal.
		if n := sidemap.ProcessedInstrsInOptional.Len(); n != 4 {
			t.Errorf("%d processed instructions and terminals, want 4", n)
		}
	})
}

func TestCollectTemporariesSidemap_maps_loads_to_their_paths_and_skips_inner_function_loads_of_locals(t *testing.T) {
	withHIRAtPass(t, "function Component(props) {\n  const a = props.a;\n  const f = () => a.b.c;\n  return <div x={a.x} f={f} />;\n}\n", "InferReactiveScopeVariables", func(fn *HIRFunction) {
		temporaries := CollectTemporariesSidemap(fn, NewJSSet[DeclarationId]())
		paths := map[string]bool{}
		for _, dep := range temporaries.All() {
			paths[printName(dep.Identifier.Name)+printDependencyPath(dep.Path)] = true
		}
		for _, want := range []string{"props.a", "a", "a.x", "a.b", "a.b.c", "f"} {
			if !paths[want] {
				t.Errorf("no temporary loads %s; paths %v", want, paths)
			}
		}
	})
}
