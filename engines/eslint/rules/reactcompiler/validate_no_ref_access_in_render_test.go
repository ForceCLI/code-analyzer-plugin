package reactcompiler

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// refAccessReasons match the reasons of the errors that
// ValidateNoRefAccessInRender raises.
var refAccessReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("Cannot access refs during render"),
	regexp.QuoteMeta("Expected identifier id to be a non-negative integer"),
	regexp.QuoteMeta("Expected ref value"),
	regexp.QuoteMeta("Expected structure"),
	regexp.QuoteMeta("Ref type environment did not converge"),
}, "|") + `)$`)

// refAccessMessages compiles code and returns the messages of the error
// details of its Refs errors.
func refAccessMessages(t *testing.T, code string) []string {
	t.Helper()
	c := compileForTest(code, "/project/test.js", nil)
	if c.parseError != nil || c.thrown != nil || len(c.functions) == 0 {
		t.Fatalf("parse error %v, thrown %v, %d functions", c.parseError, c.thrown, len(c.functions))
	}
	var messages []string
	for _, e := range c.functions[0].events {
		ce, ok := e.(*CompileErrorEvent)
		if !ok || ce.Detail.Category() != ErrorCategoryRefs {
			continue
		}
		for _, d := range ce.Detail.(*CompilerDiagnostic).Options.Details {
			if d.Kind == DiagnosticDetailError {
				messages = append(messages, *d.Message)
			}
		}
	}
	return messages
}

func TestValidateNoRefAccessInRender_reports_a_read_of_the_ref_value_during_render(t *testing.T) {
	got := refAccessMessages(t, "function Component() {\n  const ref = useRef(null);\n  return <div>{ref.current}</div>;\n}\n")
	if !slices.Equal(got, []string{"Cannot access ref value during render"}) {
		t.Errorf("messages %q", got)
	}
}

func TestValidateNoRefAccessInRender_allows_initializing_a_ref_inside_a_null_check(t *testing.T) {
	got := refAccessMessages(t, "function Component(props) {\n  const ref = useRef(null);\n  if (ref.current == null) {\n    ref.current = props.value;\n  }\n  return <div />;\n}\n")
	if len(got) != 0 {
		t.Errorf("messages %q, want none", got)
	}
}

func TestValidateNoRefAccessInRender_allows_reading_the_ref_value_in_an_event_handler(t *testing.T) {
	got := refAccessMessages(t, "function Component() {\n  const ref = useRef(null);\n  const onClick = () => {\n    console.log(ref.current);\n  };\n  return <button onClick={onClick} />;\n}\n")
	if len(got) != 0 {
		t.Errorf("messages %q, want none", got)
	}
}

func TestValidateNoRefAccessInRender_reports_a_call_of_a_function_that_reads_a_ref(t *testing.T) {
	got := refAccessMessages(t, "function Component() {\n  const ref = useRef(null);\n  const read = () => ref.current;\n  const value = read();\n  return <div>{value}</div>;\n}\n")
	if !slices.Contains(got, "This function accesses a ref value") {
		t.Errorf("messages %q", got)
	}
}

func TestValidateNoRefAccessInRender_reports_a_ref_passed_to_an_unknown_function(t *testing.T) {
	got := refAccessMessages(t, "function Component() {\n  const ref = useRef(null);\n  consume(ref);\n  return <div />;\n}\n")
	if !slices.Equal(got, []string{"Passing a ref to a function may read its value during render"}) {
		t.Errorf("messages %q", got)
	}
}

func TestJoinRefAccessTypes_widens_guards_and_refs_as_upstream(t *testing.T) {
	guard := func(id int64) *refAccessType { return &refAccessType{kind: refAccessGuard, refId: id} }
	ref := func(id int64) *refAccessType { return &refAccessType{kind: refAccessRef, refId: id} }
	nullable := &refAccessType{kind: refAccessNullable}
	cases := []struct {
		name      string
		types     []*refAccessType
		want      refAccessKind
		sameRefId int64
		newRefId  bool
	}{
		{name: "nothing", want: refAccessNone},
		{name: "guards of one ref", types: []*refAccessType{guard(1), guard(1)}, want: refAccessGuard, sameRefId: 1},
		{name: "guards of two refs", types: []*refAccessType{guard(1), guard(2)}, want: refAccessNone},
		{name: "a guard and null", types: []*refAccessType{guard(1), nullable}, want: refAccessNone},
		{name: "null and a guard", types: []*refAccessType{nullable, guard(1)}, want: refAccessNone},
		{name: "a ref and a guard", types: []*refAccessType{ref(1), guard(2)}, want: refAccessGuard, sameRefId: 2},
		{name: "null and a ref", types: []*refAccessType{nullable, ref(3)}, want: refAccessRef, sameRefId: 3},
		{name: "two refs", types: []*refAccessType{ref(1), ref(2)}, want: refAccessRef, newRefId: true},
	}
	for _, c := range cases {
		got := joinRefAccessTypes(c.types...)
		if got.kind != c.want {
			t.Errorf("%s: kind %d, want %d", c.name, got.kind, c.want)
			continue
		}
		if c.sameRefId != 0 && got.refId != c.sameRefId {
			t.Errorf("%s: refId %d, want %d", c.name, got.refId, c.sameRefId)
		}
		if c.newRefId && (got.refId == 1 || got.refId == 2) {
			t.Errorf("%s: refId %d, want a new id", c.name, got.refId)
		}
	}
}

func TestRefAccessTyEqual_compares_ref_values_by_the_identity_of_their_locations(t *testing.T) {
	loc := &SourceLocation{}
	other := &SourceLocation{}
	a := &refAccessType{kind: refAccessRefValue, loc: loc}
	if !refAccessTyEqual(a, &refAccessType{kind: refAccessRefValue, loc: loc}) {
		t.Error("ref values with the same location differ")
	}
	if refAccessTyEqual(a, &refAccessType{kind: refAccessRefValue, loc: other}) {
		t.Error("ref values with different locations are equal")
	}
	if !refAccessTyEqual(&refAccessType{kind: refAccessRefValue}, &refAccessType{kind: refAccessRefValue}) {
		t.Error("ref values without locations differ")
	}
}

func TestValidateNoRefAccessInRender_keeps_iterating_when_a_function_expression_follows_a_change_in_a_loop(t *testing.T) {
	code := "function Component(props) {\n  const ref = useRef(null);\n  let a = null;\n  let b = null;\n  let c = null;\n  let d = null;\n  for (let i = 0; i < props.n; i++) {\n    consume(a);\n    a = [b][0];\n    b = [c][0];\n    c = [d][0];\n    d = [ref][0];\n    const f = () => {};\n    consume(f);\n  }\n  return <div />;\n}\n"
	got := refAccessMessages(t, code)
	if !slices.Equal(got, []string{"Cannot access ref value during render"}) {
		t.Errorf("messages %q, want the read of the ref value that reaches a on the fourth iteration", got)
	}
}
