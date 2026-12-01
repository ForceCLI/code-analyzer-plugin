package reactcompiler

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// hooksAndCapitalizedCallsReasons matches every reason that ValidateHooksUsage,
// ValidateNoCapitalizedCalls and OptimizePropsMethodCalls raise.
var hooksAndCapitalizedCallsReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta(hooksUsageConditionalReason),
	regexp.QuoteMeta(hooksUsageInvalidReason),
	regexp.QuoteMeta(hooksUsageDynamicReason),
	regexp.QuoteMeta(hooksUsageNestedReason),
	regexp.QuoteMeta(noCapitalizedCallsReason),
}, "|") + `)$`)

// hooksAndCapitalizedCallsErrors compiles code with the pipeline and the given rule options and
// returns, for each function, its Hooks and CapitalizedCalls errors as
// "<line>:<column> <reason up to the first comma or period> | <description>".
func hooksAndCapitalizedCallsErrors(t *testing.T, code string, userOpts any) [][]string {
	t.Helper()
	c := compileForTest(code, "/project/test.js", userOpts)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	var out [][]string
	for _, fn := range c.functions {
		var errs []string
		for _, e := range fn.events {
			if pe, ok := e.(*PipelineErrorEvent); ok {
				t.Fatalf("PipelineError: %s", pe.Data)
			}
			ce, ok := e.(*CompileErrorEvent)
			if !ok {
				continue
			}
			if c := ce.Detail.Category(); c != ErrorCategoryHooks && c != ErrorCategoryCapitalizedCalls {
				continue
			}
			reason := ce.Detail.Reason()
			if i := strings.IndexAny(reason, ",."); i >= 0 {
				reason = reason[:i]
			}
			desc := ""
			if d := ce.Detail.Description(); d != nil {
				desc = *d
			}
			loc := ce.Detail.PrimaryLocation()
			errs = append(errs, itoa(loc.Start.Line)+":"+itoa(loc.Start.Column)+" "+reason+" | "+desc)
		}
		out = append(out, errs)
	}
	return out
}

func TestValidateHooksUsage_reports_a_conditional_call_of_a_hook_named_local(t *testing.T) {
	code := strings.Join([]string{
		"function Component({cond, useFoo}) {",
		"  if (cond) {",
		"    useFoo();",
		"  }",
		"  return <div />;",
		"}",
	}, "\n")
	got := hooksAndCapitalizedCallsErrors(t, code, nil)
	want := [][]string{{"3:4 Hooks must always be called in a consistent order | "}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidateHooksUsage_reports_an_unconditional_call_of_a_hook_named_local_as_dynamic(t *testing.T) {
	code := strings.Join([]string{
		"function Component(props) {",
		"  const useFoo = props.useFoo;",
		"  useFoo();",
		"  return <div />;",
		"}",
	}, "\n")
	got := hooksAndCapitalizedCallsErrors(t, code, nil)
	want := [][]string{{"3:2 Hooks must be the same function on every render | "}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidateHooksUsage_reports_known_hooks_used_as_values_and_called_in_function_expressions(t *testing.T) {
	code := strings.Join([]string{
		"function Component() {",
		"  const x = [useState];",
		"  const f = () => useEffect(() => {});",
		"  const g = () => useCustom();",
		"  return <div>{x}{f}{g}</div>;",
		"}",
	}, "\n")
	got := hooksAndCapitalizedCallsErrors(t, code, nil)
	// The nested-call errors are recorded as the function expressions are
	// visited; the value error is kept in the map until the end.
	want := [][]string{{
		"3:18 Hooks must be called at the top level in the body of a function component or custom hook | Cannot call useEffect within a function expression",
		"4:18 Hooks must be called at the top level in the body of a function component or custom hook | Cannot call hook within a function expression",
		"2:13 Hooks may not be referenced as normal values | ",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidateHooksUsage_reports_one_error_for_a_conditional_known_hook_call(t *testing.T) {
	code := strings.Join([]string{
		"function Component({cond}) {",
		"  if (cond) {",
		"    useState(0);",
		"    useState(1);",
		"  }",
		"  return <div />;",
		"}",
	}, "\n")
	got := hooksAndCapitalizedCallsErrors(t, code, nil)
	want := [][]string{{
		"3:4 Hooks must always be called in a consistent order | ",
		"4:4 Hooks must always be called in a consistent order | ",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidateNoCapitalizedCalls_reports_calls_of_capitalized_globals_and_methods(t *testing.T) {
	code := strings.Join([]string{
		"function Component(props) {",
		"  const a = Foo();",
		"  const b = FOO_BAR();",
		"  const c = Boolean(props.x);",
		"  const d = props.obj.Bar();",
		"  const e = Allowed();",
		"  return <div>{a}{b}{c}{d}{e}</div>;",
		"}",
	}, "\n")
	got := hooksAndCapitalizedCallsErrors(t, code, decodeOrdered(t, `{"environment": {"validateNoCapitalizedCalls": ["Allowed"]}}`))
	want := [][]string{{
		"2:12 Capitalized functions are reserved for components | Foo may be a component",
		"5:12 Capitalized functions are reserved for components | Bar may be a component",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidateNoCapitalizedCalls_treats_a_name_as_capitals_only_by_javascript_upper_casing(t *testing.T) {
	// "Aß".toUpperCase() is "ASS" in JavaScript, so the name is not in
	// capitals only and its call is reported.
	code := "function Component() {\n  const a = Aß();\n  const b = AB();\n  return <div>{a}{b}</div>;\n}"
	got := hooksAndCapitalizedCallsErrors(t, code, nil)
	want := [][]string{{"2:12 Capitalized functions are reserved for components | Aß may be a component"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOptimizePropsMethodCalls_turns_method_calls_on_props_into_calls(t *testing.T) {
	code := "function Component(props) {\n  props.onClick(1);\n  other.onClick(2);\n  return <div />;\n}"
	c := compileForTest(code, "/project/test.js", nil)
	if c.parseError != nil || c.thrown != nil || len(c.functions) != 1 {
		t.Fatalf("parse error %v, thrown %v, %d functions", c.parseError, c.thrown, len(c.functions))
	}
	before := findTestPass(c.functions[0].passes, "InferTypes")
	after := findTestPass(c.functions[0].passes, "OptimizePropsMethodCalls")
	if before == nil || after == nil {
		t.Fatal("the InferTypes or OptimizePropsMethodCalls dump is missing")
	}
	// The call on props (whose type InferTypes gives the first parameter of
	// a component) becomes a CallExpression; the call on other stays.
	if b, a := strings.Count(*before, "MethodCall"), strings.Count(*after, "MethodCall"); b != 2 || a != 1 {
		t.Errorf("MethodCall instructions: %d before, %d after; want 2 and 1\n%s", b, a, *after)
	}
}

func TestValidateHooksUsage_replaces_the_value_error_of_an_optional_hook_call_by_the_conditional_call_error(t *testing.T) {
	// The callee of useState?.() is first read as a value by the optional
	// test and then called conditionally; both places come from the same
	// Babel node, so the second error replaces the first, as upstream's
	// map keyed by the location object does.
	code := "function Component() {\n  useState?.();\n  return <div />;\n}"
	got := hooksAndCapitalizedCallsErrors(t, code, nil)
	want := [][]string{{"2:2 Hooks must always be called in a consistent order | "}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
