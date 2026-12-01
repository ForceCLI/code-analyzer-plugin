package reactcompiler

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// codegenReasons are the reasons of the errors that codegen (phase 10 of
// CHECKLIST.md) raises: CodegenReactiveFunction.ts, the conflicting global
// of enableEmitInstrumentForget (ProgramContext.assertGlobalBinding) and
// ValidateSourceLocations, which runs after codegen. Each ${...} of a
// template literal matches any text.
var codegenReasons = regexp.MustCompile("^(?:" +
	"Bad config not caught! Expected at least one of gating or globalGating" +
	"|Expected temporary value to be unchanged" +
	"|Expected scope declaration identifier to be named" +
	"|Expected scope to have at least one declaration" +
	"|Expected early return value to be promoted to a named variable" +
	"|Expected a sequence expression init for for\\.\\.in" +
	"|Support non-trivial for\\.\\.(?:in|of) inits" +
	"|Expected a StoreLocal or Destructure to be assigned to the collection" +
	"|Destructure should never be Reassign as it would be an Object/ArrayPattern" +
	"|Unexpected .*? variable in for\\.\\.(?:in|of) collection" +
	"|Expected a single-expression sequence expression init for for\\.\\.of" +
	"|Expected a sequence expression test for for\\.\\.of" +
	"|Const declaration cannot be referenced as an expression" +
	"|Function declaration cannot be referenced as an expression" +
	"|Expected an identifier as a function declaration lvalue" +
	"|Expected a function as a function declaration value" +
	"|Expected a value for reassignment" +
	"|Expected .*? to have been pruned in PruneHoistedContexts" +
	"|Expected object methods to have a temp lvalue" +
	"|Expected a variable declaration" +
	"|v8 intrinsics are validated during lowering" +
	"|Private names are validated during lowering" +
	"|Expected an optional value to resolve to a call expression or member expression" +
	"|\\[Codegen\\] Internal error: MethodCall::property must be an unpromoted \\+ unmemoized MemberExpression" +
	"|\\[Codegen\\] Internal error: Forget should always generate MethodCall::property as a MemberExpression of MethodCall::receiver" +
	"|Expected ObjectMethod instruction" +
	"|Expected JSX tag to be an identifier or string, got `.*?`" +
	"|Expected fbt element to have children" +
	"|\\(CodegenReactiveFunction::codegenInstructionValue\\) Cannot declare variables in a value block, tried to declare '.*?'" +
	"|\\(CodegenReactiveFunction::codegenInstructionValue\\) Handle conversion of .*? to expression" +
	"|Unexpected StoreLocal in codegenInstructionValue" +
	"|Unexpected .*? in codegenInstructionValue" +
	"|Expected JSX member expression property to be a string" +
	"|Expected JSX member expression to be an identifier or nested member expression" +
	"|Expected object property key to be an expression" +
	"|\\[Codegen\\] No value found for temporary" +
	"|Expected temporaries to be promoted to named identifiers in an earlier pass" +
	"|\\[Codegen\\] Expected named identifier for (?:dependency|declaration)" +
	"|Encountered conflicting global in generated program" +
	"|Important source location missing in generated code" +
	"|Important source location has wrong node type in generated code" +
	")$")

// codegenFunctionJSON writes a compiled function as record-compiler-ir.js
// records it: JSON.stringify of the CodegenFunction with the keys of every
// object sorted, without the properties whose value is GeneratedSource.
func codegenFunctionJSON(fn *CodegenFunction) string {
	return babel.JSON(codegenFunctionObject(fn, map[*babel.Node]*babel.Node{}), true)
}

func codegenFunctionObject(fn *CodegenFunction, copies map[*babel.Node]*babel.Node) *babel.Object {
	o := &babel.Object{}
	o.Set("type", "CodegenFunction")
	switch {
	case fn.Loc == nil:
		o.Set("loc", nil)
	case !fn.Loc.IsGenerated():
		o.Set("loc", babelLoc(fn.Loc))
	}
	o.Set("id", copyForJSON(fn.Id, copies))
	if fn.NameHint != nil {
		o.Set("nameHint", *fn.NameHint)
	} else {
		o.Set("nameHint", nil)
	}
	o.Set("params", copyForJSON(fn.Params, copies))
	o.Set("body", copyForJSON(fn.Body, copies))
	o.Set("generator", fn.Generator)
	o.Set("async", fn.Async)
	o.Set("memoSlotsUsed", fn.MemoSlotsUsed)
	o.Set("memoBlocks", fn.MemoBlocks)
	o.Set("memoValues", fn.MemoValues)
	o.Set("prunedMemoBlocks", fn.PrunedMemoBlocks)
	o.Set("prunedMemoValues", fn.PrunedMemoValues)
	outlined := []any{}
	for _, f := range fn.Outlined {
		entry := &babel.Object{}
		entry.Set("fn", codegenFunctionObject(f.Fn, copies))
		if f.Type != "" {
			entry.Set("type", string(f.Type))
		} else {
			entry.Set("type", nil)
		}
		outlined = append(outlined, entry)
	}
	o.Set("outlined", outlined)
	return o
}

// copyForJSON copies a value of the generated AST, leaving out the
// locations that stand for GeneratedSource, which JSON.stringify leaves
// out. A node shared by several parents is copied once.
func copyForJSON(v any, copies map[*babel.Node]*babel.Node) any {
	switch v := v.(type) {
	case *babel.Node:
		if v == nil {
			return nil
		}
		if c, ok := copies[v]; ok {
			return c
		}
		c := &babel.Node{Type: v.Type, Start: v.Start, End: v.End, HasOffsets: v.HasOffsets, Loc: v.Loc}
		if c.Loc == codegenGeneratedLoc {
			c.Loc = nil
		}
		copies[v] = c
		for _, p := range v.Props {
			c.Props = append(c.Props, babel.Prop{Key: p.Key, Value: copyForJSON(p.Value, copies)})
		}
		return c
	case []*babel.Node:
		out := make([]*babel.Node, len(v))
		for i, n := range v {
			if n != nil {
				out[i] = copyForJSON(n, copies).(*babel.Node)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = copyForJSON(e, copies)
		}
		return out
	case *babel.Object:
		if v == nil {
			return nil
		}
		out := &babel.Object{}
		for _, p := range v.Props {
			out.Props = append(out.Props, babel.Prop{Key: p.Key, Value: copyForJSON(p.Value, copies)})
		}
		return out
	}
	return v
}

// compiledFunction compiles code and returns the codegen result of its
// first function, failing on an error or a PipelineError.
func compiledFunction(t *testing.T, code, filename string, options map[string]any) *CodegenFunction {
	t.Helper()
	var opts any
	if options != nil {
		opts = options
	}
	c := compileForTest(code, filename, opts)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	if len(c.functions) == 0 {
		t.Fatal("no function was compiled")
	}
	for _, e := range c.functions[0].events {
		switch e := e.(type) {
		case *PipelineErrorEvent:
			t.Fatalf("pipeline error: %s", e.Data)
		case *CompileErrorEvent:
			t.Fatalf("compile error: %s", e.Detail.Reason())
		}
	}
	if c.functions[0].codegen == nil {
		t.Fatal("no Codegen value was logged")
	}
	return c.functions[0].codegen
}

// functionEvents compiles code and returns the events of its first
// function.
func functionEvents(t *testing.T, code, filename string, options map[string]any) []LoggerEvent {
	t.Helper()
	var opts any
	if options != nil {
		opts = options
	}
	c := compileForTest(code, filename, opts)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	if len(c.functions) == 0 {
		t.Fatal("no function was compiled")
	}
	return c.functions[0].events
}

func TestCodegen_memoizes_a_scope_behind_a_comparison_of_its_dependencies_with_the_cache(t *testing.T) {
	fn := compiledFunction(t, `function Component(props) {
  const value = [props.a];
  return <div>{value}</div>;
}
`, "/project/test.js", nil)
	// The array and the element merge into one scope with one dependency
	// (props.a) and one output.
	if fn.MemoSlotsUsed != 2 || fn.MemoBlocks != 1 || fn.MemoValues != 1 {
		t.Errorf("memo slots %d, blocks %d, values %d; want 2, 1, 1", fn.MemoSlotsUsed, fn.MemoBlocks, fn.MemoValues)
	}
	text := codegenFunctionJSON(fn)
	for _, want := range []string{
		`"callee":{"name":"_c","type":"Identifier"}`,
		`"operator":"!=="`,
		`{"name":"$","type":"Identifier"}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the generated function does not contain %s:\n%s", want, text)
		}
	}
}

func TestCodegen_resets_the_cache_on_a_change_of_the_source_with_enableResetCacheOnSourceFileChanges(t *testing.T) {
	code := `function Component(props) {
  const value = [props.a];
  return <div>{value}</div>;
}
`
	fn := compiledFunction(t, code, "/project/test.js", map[string]any{"environment": map[string]any{"enableResetCacheOnSourceFileChanges": true}})
	// The hash slot comes first, so the cache has one slot more.
	if fn.MemoSlotsUsed != 3 {
		t.Errorf("memo slots %d, want 3", fn.MemoSlotsUsed)
	}
	text := codegenFunctionJSON(fn)
	// HMAC-SHA256 with the source as the key and an empty message, as
	// createHmac('sha256', code).digest('hex') gives.
	if !strings.Contains(text, `{"name":"$i","type":"Identifier"}`) || !strings.Contains(text, `"value":"`) {
		t.Errorf("the generated function has no cache reset:\n%s", text)
	}
}

func TestCodegen_records_a_todo_for_a_for_in_loop_over_a_context_variable(t *testing.T) {
	events := functionEvents(t, `function Component(props) {
  let key;
  const keys = [];
  for (key in props.obj) {
    keys.push(key);
  }
  const f = () => { key = null; };
  return <div f={f}>{keys}</div>;
}
`, "/project/test.js", nil)
	found := false
	for _, e := range events {
		if ce, ok := e.(*CompileErrorEvent); ok && ce.Detail.Reason() == "Support non-trivial for..in inits" {
			found = true
		}
	}
	if !found {
		t.Errorf("no Todo error for the for..in loop: %v", describeEvents(events))
	}
}

func TestCodegen_raises_an_invariant_for_a_for_statement_without_a_variable_declaration(t *testing.T) {
	events := functionEvents(t, `function Component(props) {
  let i = 0;
  const x = [];
  for (; i < props.n; i += 1) {
    x.push(i);
  }
  return <div x={x} />;
}
`, "/project/test.js", nil)
	var reasons []string
	for _, e := range events {
		if ce, ok := e.(*CompileErrorEvent); ok {
			reasons = append(reasons, ce.Detail.Reason())
		}
	}
	if len(reasons) != 1 || reasons[0] != "Expected a variable declaration" {
		t.Errorf("errors %q, want the invariant Expected a variable declaration", reasons)
	}
}

func TestCodegen_keeps_the_brackets_of_a_computed_object_method_key(t *testing.T) {
	// Upstream passes computed false to t.objectMethod, which fails the
	// builder's check for this key and drops the function's diagnostics
	// (testdata/differences.json, bug objectMethodComputed).
	fn := compiledFunction(t, `function Component(props) {
  const x = {[props.a]() { return 1; }};
  return <div x={x} />;
}
`, "/project/test.js", nil)
	if text := codegenFunctionJSON(fn); !strings.Contains(text, `"computed":true,"generator":false,"key":{"computed":false,`) {
		t.Errorf("the object method is not computed:\n%s", text)
	}
}

func TestCodegen_puts_a_jsx_attribute_string_with_a_quote_or_non_ascii_character_in_an_expression_container(t *testing.T) {
	for _, tc := range []struct {
		value     string
		container bool
	}{
		{`"plain"`, false},
		{`'say "hi"'`, true},
		{`"café"`, true},
		{`"back\\slash"`, true},
		{"\"tab\there\"", true},
	} {
		fn := compiledFunction(t, "function Component(props) {\n  return <div title="+tc.value+" />;\n}\n", "/project/test.js", nil)
		text := codegenFunctionJSON(fn)
		if got := strings.Contains(text, `"type":"JSXExpressionContainer"`); got != tc.container {
			t.Errorf("title=%s: expression container %v, want %v", tc.value, got, tc.container)
		}
	}
}

func TestCodegen_splits_a_namespaced_jsx_tag_at_its_first_colon_and_drops_the_rest(t *testing.T) {
	namespace, name := splitJsxName("a:b:c")
	if namespace != "a" || name != "b" {
		t.Errorf("splitJsxName(a:b:c) = %q, %q; want a, b as 'a:b:c'.split(':', 2) gives", namespace, name)
	}
}

func TestCodegen_sorts_dependencies_by_name_and_path_in_utf16_order(t *testing.T) {
	named := func(name string) *Identifier {
		return &Identifier{Name: &IdentifierName{Kind: "named", Value: name}}
	}
	a := &ReactiveScopeDependency{Identifier: named("a"), Path: DependencyPath{{Property: MakeStringPropertyLiteral("b"), Optional: true}}}
	b := &ReactiveScopeDependency{Identifier: named("a"), Path: DependencyPath{{Property: MakeStringPropertyLiteral("b")}}}
	// "a.?b" sorts before "a.b" because ? (0x3F) is before b.
	if compareScopeDependency(a, b) != -1 || compareScopeDependency(b, a) != 1 {
		t.Errorf("compareScopeDependency(a.?b, a.b) = %d", compareScopeDependency(a, b))
	}
	// U+FF21 is one UTF-16 code unit, U+1F600 two surrogates (0xD83D...),
	// so the emoji sorts first by code units though its code point is
	// greater.
	if compareJSStrings("\U0001F600", "\uFF21") != -1 {
		t.Errorf("compareJSStrings does not compare by UTF-16 code units")
	}
}

func TestCodegen_logs_the_outlined_functions_after_the_function(t *testing.T) {
	c := compileForTest(`function Component(props) {
  const sorted = props.list.toSorted((a, b) => a - b);
  return <div>{sorted}</div>;
}
`, "/project/test.js", nil)
	if c.thrown != nil || len(c.functions) != 1 {
		t.Fatalf("thrown %v, %d functions", c.thrown, len(c.functions))
	}
	var names []string
	for _, p := range c.functions[0].passes {
		if p.kind == "ast" {
			names = append(names, p.name)
		}
	}
	if strings.Join(names, ",") != "Codegen,Codegen (outlined)" {
		t.Errorf("ast values %q", names)
	}
	if fn := c.functions[0].codegen; len(fn.Outlined) != 1 || fn.Outlined[0].Fn.Id.Name() != "_temp" {
		t.Errorf("outlined functions %+v", fn.Outlined)
	}
}

func TestCodegen_imports_the_memo_cache_function_once_per_file_under_a_free_name(t *testing.T) {
	c := compileForTest(`const _c = 1;
function Component(props) {
  return <div>{props.a}</div>;
}
function Other(props) {
  return <div>{props.b}</div>;
}
`, "/project/test.js", nil)
	if c.thrown != nil || len(c.functions) != 2 {
		t.Fatalf("thrown %v, %d functions", c.thrown, len(c.functions))
	}
	for i := range c.functions {
		if text := codegenFunctionJSON(c.functions[i].codegen); !strings.Contains(text, `"callee":{"name":"_c2","type":"Identifier"}`) {
			t.Errorf("function %d does not call _c2:\n%s", i, text)
		}
	}
}

func TestValidateSourceLocations_reports_the_important_locations_that_the_generated_code_lacks(t *testing.T) {
	events := functionEvents(t, `function Component(props) {
  const x = useMemo(() => props.a, [props.a]);
  return <div>{x}</div>;
}
`, "/project/test.js", map[string]any{"environment": map[string]any{"validateSourceLocations": true}})
	var reasons []string
	for _, e := range events {
		if ce, ok := e.(*CompileErrorEvent); ok {
			reasons = append(reasons, ce.Detail.Reason())
		}
	}
	if len(reasons) == 0 {
		t.Fatal("no error")
	}
	for _, r := range reasons {
		if !codegenReasons.MatchString(r) {
			t.Errorf("unexpected reason %q", r)
		}
	}
}

func describeEvents(events []LoggerEvent) string {
	var out []string
	for _, e := range events {
		switch e := e.(type) {
		case *CompileErrorEvent:
			out = append(out, e.EventKind()+": "+e.Detail.Reason())
		case *PipelineErrorEvent:
			out = append(out, e.EventKind()+": "+firstLine(e.Data))
		default:
			out = append(out, e.EventKind())
		}
	}
	return strings.Join(out, "; ")
}
