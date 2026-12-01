package reactcompiler

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// inferenceReasons match the reasons of the errors that the passes of
// phase 6 raise: AnalyseFunctions, InferMutationAliasingEffects,
// DeadCodeElimination, InferMutationAliasingRanges, and, for inner
// functions, RewriteInstructionKindsBasedOnReassignment,
// InferReactiveScopeVariables and DisjointSet.
var inferenceReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("Expected React component to have not more than two parameters: one for props and for ref"),
	regexp.QuoteMeta("[InferMutationAliasingEffects] Potential infinite loop"),
	regexp.QuoteMeta("Expected catch binding to be initialized with a DeclareLocal Catch instruction"),
	regexp.QuoteMeta("Expected instruction lvalue to be initialized"),
	regexp.QuoteMeta("Cannot re-initialize variable within an instruction"),
	regexp.QuoteMeta("Expected destination to already be initialized within this instruction"),
	regexp.QuoteMeta("This value cannot be modified"),
	regexp.QuoteMeta("Cannot access variable before it is declared"),
	regexp.QuoteMeta("[InferMutationAliasingEffects] Expected all top-level identifiers to be defined as variables, not values"),
	regexp.QuoteMeta("[InferMutationAliasingEffects] Expected value kind to be initialized"),
	regexp.QuoteMeta("[InferMutationAliasingEffects] Expected at least one value"),
	regexp.QuoteMeta("[InferMutationAliasingEffects] Expected value for identifier to be initialized"),
	regexp.QuoteMeta("[InferMutationAliasingEffects] Expected value to be initialized"),
	regexp.QuoteMeta("Cannot reassign variables declared outside of the component/hook"),
	regexp.QuoteMeta("Cannot call impure function during render"),
	regexp.QuoteMeta("Use of incompatible library"),
	regexp.QuoteMeta("Support spread syntax for hook arguments"),
	regexp.QuoteMeta("Support CreateFrom effects in signatures"),
	regexp.QuoteMeta("Unexpected value kind in mergeValues()"),
	regexp.QuoteMeta("[AnalyzeFunctions] Expected Apply effects to be replaced with more precise effects"),
	`Unexpected '.*?' effect for MaybeThrow terminal`,
	regexp.QuoteMeta("Expected a node to exist for all parameters and context variables"),
	regexp.QuoteMeta("Expected variable not to be defined prior to declaration"),
	regexp.QuoteMeta("Expected consistent kind for destructuring"),
	regexp.QuoteMeta("TODO: Handle reassignment in a value block where the original declaration was removed by dead code elimination (DCE)"),
	regexp.QuoteMeta("Expected at least one operand"),
	regexp.QuoteMeta("Expected variable to have been defined"),
	regexp.QuoteMeta("Invalid mutable range for scope"),
	regexp.QuoteMeta("Expected set to be non-empty"),
}, "|") + `)$`)

// compileFunctionDumps compiles code with the pipeline and returns the
// dumps of the first compiled function by name (the last dump of each
// name) and its CompileError reasons.
func compileFunctionDumps(t *testing.T, code string) (map[string]string, []string) {
	t.Helper()
	c := compileForTest(code, "/project/test.js", nil)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	if len(c.functions) == 0 {
		t.Fatal("no function compiled")
	}
	dumps := map[string]string{}
	for _, p := range c.functions[0].passes {
		dumps[p.name] = p.text
	}
	var reasons []string
	for _, e := range c.functions[0].events {
		if ce, ok := e.(*CompileErrorEvent); ok {
			reasons = append(reasons, ce.Detail.Reason())
		}
	}
	return dumps, reasons
}

func TestInferMutationAliasingEffects_reports_a_mutation_of_props_with_the_reason_of_the_frozen_value(t *testing.T) {
	d, reasons := compileFunctionDumps(t, "function Component(props) {\n  props.value = 1;\n  return <div />;\n}\n")
	if !slices.Contains(reasons, "This value cannot be modified") {
		t.Errorf("reasons %q lack the mutation of props", reasons)
	}
	if !strings.Contains(d["InferMutationAliasingEffects"], `MutateFrozen $`) {
		t.Errorf("the PropertyStore has no MutateFrozen effect:\n%s", d["InferMutationAliasingEffects"])
	}
}

func TestInferMutationAliasingEffects_records_a_create_function_effect_with_the_captured_context(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const items = [];\n  const add = () => {\n    items.push(props.a);\n  };\n  add();\n  return <List items={items} />;\n}\n")
	got := d["InferMutationAliasingEffects"]
	if !regexp.MustCompile(`Function \$\d+ = Function captures=\[items\$\d+, props\$\d+\]`).MatchString(got) {
		t.Errorf("no CreateFunction effect that captures items:\n%s", got)
	}
}

func TestInferMutationAliasingEffects_throws_the_incompatible_library_error_of_a_known_signature(t *testing.T) {
	_, reasons := compileFunctionDumps(t, "import {useForm} from 'react-hook-form';\nfunction Component() {\n  const form = useForm();\n  return <div>{form.watch('a')}</div>;\n}\n")
	if !slices.Equal(reasons, []string{"Use of incompatible library"}) {
		t.Errorf("reasons %q, want only the incompatible library", reasons)
	}
}

func TestMergeValueKinds_joins_kinds_as_the_lattice_of_upstream(t *testing.T) {
	cases := []struct{ a, b, want ValueKind }{
		{ValueKindPrimitive, ValueKindPrimitive, ValueKindPrimitive},
		{ValueKindPrimitive, ValueKindMutable, ValueKindMutable},
		{ValueKindFrozen, ValueKindMutable, ValueKindMaybeFrozen},
		{ValueKindPrimitive, ValueKindFrozen, ValueKindFrozen},
		{ValueKindGlobal, ValueKindMaybeFrozen, ValueKindMaybeFrozen},
		{ValueKindContext, ValueKindMutable, ValueKindContext},
		{ValueKindContext, ValueKindPrimitive, ValueKindContext},
		{ValueKindContext, ValueKindFrozen, ValueKindMaybeFrozen},
		{ValueKindGlobal, ValueKindPrimitive, ValueKindGlobal},
	}
	for _, c := range cases {
		if got := mergeValueKinds(c.a, c.b); got != c.want {
			t.Errorf("mergeValueKinds(%s, %s) = %s, want %s", c.a, c.b, got, c.want)
		}
		if got := mergeValueKinds(c.b, c.a); got != c.want {
			t.Errorf("mergeValueKinds(%s, %s) = %s, want %s", c.b, c.a, got, c.want)
		}
	}
}

func TestMergeAliasingAbstractValues_returns_the_first_value_when_the_join_adds_nothing(t *testing.T) {
	a := newAliasingAbstractValue(ValueKindFrozen, ValueReasonJsxCaptured, ValueReasonGlobal)
	b := newAliasingAbstractValue(ValueKindFrozen, ValueReasonGlobal)
	if got := mergeAliasingAbstractValues(a, b); got != a {
		t.Errorf("merge made a new value %v", got)
	}
	got := mergeAliasingAbstractValues(b, a)
	if got == b || !slices.Equal(got.Reason, []ValueReason{ValueReasonGlobal, ValueReasonJsxCaptured}) {
		t.Errorf("merge gave %v, want a new value with the reasons in insertion order", got)
	}
}

func TestHashEffect_keys_effects_by_kind_and_identifiers(t *testing.T) {
	place := func(id int) *Place { return &Place{Identifier: &Identifier{Id: IdentifierId(id)}} }
	cases := []struct {
		effect AliasingEffect
		want   string
	}{
		{&CaptureEffect{From: place(1), Into: place(2)}, "Capture:1:2"},
		{&CreateEffect{Into: place(3), Value: ValueKindMutable, Reason: ValueReasonOther}, "Create:3:mutable:other"},
		{&FreezeEffect{Value: place(4), Reason: ValueReasonJsxCaptured}, "Freeze:4:jsx-captured"},
		{&ApplyEffect{Receiver: place(5), Function: place(6), MutatesFunction: true, Args: []Argument{place(7), &Hole{}, &SpreadPattern{Place: place(8)}}, Into: place(9)}, "Apply:5:6:true:7,,...8:9"},
		{&MutateEffect{Value: place(10), Reason: &MutationReason{Kind: "AssignCurrentProperty"}}, "Mutate:10"},
	}
	for _, c := range cases {
		if got := HashEffect(c.effect); got != c.want {
			t.Errorf("HashEffect(%s) = %q, want %q", c.effect.AliasingEffectKind(), got, c.want)
		}
	}
}
