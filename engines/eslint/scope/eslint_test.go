package scope

import (
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func mustAnalyze(t *testing.T, src string, opts Options) (*ScopeManager, *ast.Program) {
	t.Helper()
	sourceType := opts.SourceType
	if sourceType != "module" && sourceType != "commonjs" {
		sourceType = "script"
	}
	program, err := estree.Parse(src, estree.Options{SourceType: sourceType})
	if err != nil {
		t.Fatal(err)
	}
	sm, err := Analyze(program, opts)
	if err != nil {
		t.Fatal(err)
	}
	return sm, program
}

// findNode returns the first node of type typ, depth first.
func findNode(root ast.Node, typ string) ast.Node {
	var found ast.Node
	ast.Walk(root, func(n ast.Node) bool {
		if found == nil && n.Type() == typ {
			found = n
		}
		return found == nil
	}, nil)
	return found
}

func TestNormalizeConfigGlobal_maps_config_values_as_eslint_does(t *testing.T) {
	cases := []struct {
		in   any
		want string
		err  bool
	}{
		{"off", "off", false},
		{true, "writable", false},
		{"true", "writable", false},
		{"writeable", "writable", false},
		{"writable", "writable", false},
		{nil, "readonly", false},
		{false, "readonly", false},
		{"false", "readonly", false},
		{"readable", "readonly", false},
		{"readonly", "readonly", false},
		{"sometimes", "", true},
		{3, "", true},
	}
	for _, c := range cases {
		got, err := NormalizeConfigGlobal(c.in)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("NormalizeConfigGlobal(%v) = %q, %v; want %q, error %v", c.in, got, err, c.want, c.err)
		}
	}
}

func TestMergeGlobals_keeps_first_position_and_last_value(t *testing.T) {
	got := MergeGlobals([]Global{{"a", "readonly"}, {"b", "readonly"}}, []Global{{"c", "writable"}, {"a", "writable"}})
	want := []Global{{"a", "writable"}, {"b", "readonly"}, {"c", "writable"}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestGlobalsForEcmaVersion_accepts_years_and_edition_numbers(t *testing.T) {
	if len(GlobalsForEcmaVersion(6)) == 0 || len(GlobalsForEcmaVersion(6)) != len(GlobalsForEcmaVersion(2015)) {
		t.Error("ecmaVersion 6 should give the es2015 globals")
	}
	if len(GlobalsForEcmaVersion(3)) == 0 || len(GlobalsForEcmaVersion(5)) == 0 || len(GlobalsForEcmaVersion(2026)) == 0 {
		t.Error("missing globals for 3, 5 or 2026")
	}
	if GlobalsForEcmaVersion(2099) != nil {
		t.Error("an unknown version should have no globals")
	}
}

func TestAddDeclaredGlobals_resolves_through_references_and_removes_implicit_globals(t *testing.T) {
	sm, program := mustAnalyze(t, "/* global fromComment:writable */\nfoo; fromComment = 1; window; offGlobal; implicitOne = 2;", Options{EcmaVersion: 2022})
	g := sm.GlobalScope
	if len(g.Implicit.Variables) != 2 {
		t.Fatalf("implicit globals before: %d", len(g.Implicit.Variables))
	}
	comment := &program.Comments[0]
	AddDeclaredGlobals(g, []Global{{"foo", "readonly"}, {"window", "writable"}, {"offGlobal", "off"}},
		[]InlineGlobal{{Name: "fromComment", Value: "writable", Comments: []*ast.Comment{comment}}})

	foo := g.Set["foo"]
	if foo == nil || len(foo.References) != 1 || foo.References[0].Resolved != foo {
		t.Fatalf("foo is not resolved: %+v", foo)
	}
	if foo.EslintImplicitGlobalSetting != "readonly" || foo.Writeable == nil || *foo.Writeable || foo.EslintExplicitGlobal {
		t.Errorf("foo settings: %+v", foo)
	}
	fc := g.Set["fromComment"]
	if fc == nil || !fc.EslintExplicitGlobal || len(fc.EslintExplicitGlobalComments) != 1 || fc.Writeable == nil || !*fc.Writeable || fc.EslintImplicitGlobalSetting != "" {
		t.Errorf("fromComment settings: %+v", fc)
	}
	if _, ok := g.Set["offGlobal"]; ok {
		t.Error("a global configured off should not be declared")
	}
	var through []string
	for _, r := range g.Through {
		through = append(through, r.Name())
	}
	if len(through) != 2 || through[0] != "offGlobal" || through[1] != "implicitOne" {
		t.Errorf("through = %v", through)
	}
	if len(g.Implicit.Variables) != 1 || g.Implicit.Variables[0].Name != "implicitOne" {
		t.Errorf("implicit globals after: %v", g.Implicit.Variables)
	}
	if _, ok := g.Implicit.Set["fromComment"]; ok {
		t.Error("fromComment is still an implicit global")
	}
	for _, r := range g.Implicit.Left {
		if r.Name() == "foo" || r.Name() == "fromComment" {
			t.Errorf("implicit.left still holds %s", r.Name())
		}
	}
}

func TestMarkVariableAsUsed_finds_top_level_variables_of_a_module(t *testing.T) {
	sm, program := mustAnalyze(t, "var top = 1; function f(param) { return param; }", Options{EcmaVersion: 2022, SourceType: "module"})
	if !sm.MarkVariableAsUsed(program, "top", nil) {
		t.Fatal("top not found from the Program")
	}
	top := sm.Scopes[1].Set["top"]
	if top == nil || !top.EslintUsed {
		t.Fatal("top is not marked used")
	}
	ret := findNode(program, "ReturnStatement")
	if !sm.MarkVariableAsUsed(program, "param", ret) {
		t.Fatal("param not found from inside f")
	}
	if sm.MarkVariableAsUsed(program, "missing", ret) {
		t.Fatal("found a variable that does not exist")
	}
}

func TestMarkExportedVariables_marks_global_variables(t *testing.T) {
	sm, _ := mustAnalyze(t, "var shared = 1;", Options{})
	MarkExportedVariables(sm.GlobalScope, []string{"shared", "absent"})
	v := sm.GlobalScope.Set["shared"]
	if !v.EslintUsed || !v.EslintExported {
		t.Errorf("shared: %+v", v)
	}
}

func TestIsGlobalReference_is_true_only_for_undeclared_globals(t *testing.T) {
	sm, program := mustAnalyze(t, "var declared; declared; configured;", Options{})
	AddDeclaredGlobals(sm.GlobalScope, []Global{{"configured", "readonly"}}, nil)
	var ids []*ast.Identifier
	ast.Walk(program, func(n ast.Node) bool {
		if id, ok := n.(*ast.Identifier); ok {
			ids = append(ids, id)
		}
		return true
	}, nil)
	want := map[string]bool{"declared": false, "configured": true}
	for _, id := range ids[1:] {
		if got := sm.IsGlobalReference(id); got != want[id.Name] {
			t.Errorf("IsGlobalReference(%s) = %v", id.Name, got)
		}
	}
	if sm.IsGlobalReference(program) {
		t.Error("a Program is not a global reference")
	}
}

func TestGetScope_returns_the_function_scope_for_a_named_function_expression(t *testing.T) {
	sm, program := mustAnalyze(t, "var f = function named() { return 1; };", Options{EcmaVersion: 6, SourceType: "module"})
	fn := findNode(program, "FunctionExpression")
	s := sm.GetScope(fn)
	if s.Type != TypeFunction || s.Block != fn {
		t.Errorf("scope of the function expression: %s", s.Type)
	}
	if sm.GetScope(program) != sm.GlobalScope {
		t.Error("the scope of the Program should be the global scope")
	}
	lit := findNode(program, "Literal")
	if sm.GetScope(lit) != s {
		t.Error("the scope of the returned literal should be the function scope")
	}
	if got := sm.Acquire(fn, false); got.Type != TypeFunctionExpressionName {
		t.Errorf("Acquire(fn, false) = %s", got.Type)
	}
	if got := sm.Acquire(fn, true); got.Type != TypeFunction {
		t.Errorf("Acquire(fn, true) = %s", got.Type)
	}
	// The upper scope of the function expression name scope is the module
	// scope, whose block, the Program, also creates the global scope;
	// Release returns the first scope of that block.
	if got := sm.Release(fn, false); got != sm.GlobalScope {
		t.Errorf("Release(fn) = %s", got.Type)
	}
}

func TestAnalyze_rejects_an_import_in_a_script(t *testing.T) {
	program, err := estree.Parse("import x from 'y';", estree.Options{SourceType: "module"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Analyze(program, Options{EcmaVersion: 6, SourceType: "script"}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAnalyzeTS_resolves_references_by_kind(t *testing.T) {
	program, err := estree.Parse("type T = string; const T = 1; let a: T = T;", estree.Options{TypeScript: true})
	if err != nil {
		t.Fatal(err)
	}
	sm, err := AnalyzeTS(program, TSOptions{SourceType: "module"})
	if err != nil {
		t.Fatal(err)
	}
	v := sm.Scopes[1].Set["T"]
	if v == nil || !v.IsTypeVariable() || !v.IsValueVariable() {
		t.Fatalf("T: %+v", v)
	}
	var typeRefs, valueRefs int
	for _, r := range v.References {
		if r.IsTypeReference {
			typeRefs++
		}
		if r.IsValueReference {
			valueRefs++
		}
	}
	if typeRefs != 1 || valueRefs != 2 {
		t.Errorf("type references %d, value references %d", typeRefs, valueRefs)
	}
	// A name is a type if any lib declares it as a type and a value if any
	// declares it as a value: of the libs that esnext includes, an es2015
	// lib declares Array as a type and es5 declares it as a type and a value.
	arr := sm.GlobalScope.Set["Array"]
	if arr == nil || !arr.IsTypeVariable() || !arr.IsValueVariable() || arr.EslintImplicitGlobalSetting != "readonly" {
		t.Errorf("Array: %+v", arr)
	}
	sm5, err := AnalyzeTS(program, TSOptions{SourceType: "module", Lib: []string{"ES5"}})
	if err != nil {
		t.Fatal(err)
	}
	if arr := sm5.GlobalScope.Set["Array"]; arr == nil || !arr.IsValueVariable() {
		t.Errorf("Array with lib es5: %+v", arr)
	}
	if _, err := AnalyzeTS(program, TSOptions{Lib: []string{"nolib"}}); err == nil {
		t.Error("expected an error for an unknown lib")
	}
}
