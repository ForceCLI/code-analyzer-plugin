package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

// inferTypesReasons matches the reasons of the errors raised while InferTypes
// runs: its own invariant and those of the Environment lookups it calls.
var inferTypesReasons = regexp.MustCompile(`^(?:there should be at least one operand|Invalid type configuration for module|\[HIR\] Forget internal error: cannot resolve shape .*)$`)

// inferTypesDumps compiles code with the lint options and returns the
// InferTypes dump of each compiled function.
func inferTypesDumps(t *testing.T, code string) []string {
	t.Helper()
	c := compileForTest(code, "/project/test.js", nil)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	var out []string
	for _, fn := range c.functions {
		if text := findTestPass(fn.passes, "InferTypes"); text != nil {
			out = append(out, *text)
		}
	}
	return out
}

func TestInferTypes_types_props_hooks_jsx_arrays_and_objects_of_a_component(t *testing.T) {
	code := strings.Join([]string{
		"function Component(props) {",
		"  const ref = useRef(null);",
		"  const [state, setState] = useState(0);",
		"  const x = props.a + 1;",
		"  const arr = [x];",
		"  const obj = {arr};",
		"  return <div ref={ref}>{obj}{state}</div>;",
		"}",
	}, "\n")
	got := inferTypesDumps(t, code)
	if len(got) != 1 {
		t.Fatalf("%d functions", len(got))
	}
	for _, want := range []string{
		`props\$\d+:TObject<BuiltInProps>`,
		`ref\$\d+:TObject<BuiltInUseRefId>`,
		`setState\$\d+:TFunction<BuiltInSetState>`,
		`x\$\d+:TPrimitive`,
		`arr\$\d+:TObject<BuiltInArray>`,
		`obj\$\d+:TObject<BuiltInObject>`,
		`:TObject<BuiltInJsx>`,
	} {
		if !regexp.MustCompile(want).MatchString(got[0]) {
			t.Errorf("no %s in\n%s", want, got[0])
		}
	}
}

func TestInferTypes_treats_current_of_a_ref_like_name_as_a_ref_value(t *testing.T) {
	code := "function useThing(fooRef) {\n  useFoo();\n  const v = fooRef.current;\n  return v;\n}"
	got := inferTypesDumps(t, code)
	if len(got) != 1 {
		t.Fatalf("%d functions", len(got))
	}
	for _, want := range []string{`fooRef\$\d+:TObject<BuiltInUseRefId>`, `v\$\d+:TObject<BuiltInRefValue>`} {
		if !regexp.MustCompile(want).MatchString(got[0]) {
			t.Errorf("no %s in\n%s", want, got[0])
		}
	}
}

func newInferTypesUnifier() *inferTypesUnifier {
	return &inferTypesUnifier{
		substitutions: map[TypeId]Type{},
		env:           NewEnvironment(ReactFunctionComponent, OutputModeLint, DefaultEnvironmentConfig(), nil, nil, nil),
	}
}

func TestInferTypes_unifier_resolves_a_phi_of_equal_operands_to_the_operand_type(t *testing.T) {
	u := newInferTypesUnifier()
	a, b, v := MakeType(), MakeType(), MakeType()
	u.unify(a, &PrimitiveType{})
	u.unify(b, &PrimitiveType{})
	u.unify(v, &PhiType{Operands: []Type{a, b}})
	if _, ok := u.get(v).(*PrimitiveType); !ok {
		t.Errorf("got %s", PrintType(u.get(v)))
	}
}

func TestInferTypes_unifier_unions_mixed_readonly_with_a_primitive_and_with_an_array(t *testing.T) {
	u := newInferTypesUnifier()
	a, b, v := MakeType(), MakeType(), MakeType()
	u.unify(a, &ObjectType{ShapeId: BuiltInMixedReadonlyId})
	u.unify(b, &PrimitiveType{})
	u.unify(v, &PhiType{Operands: []Type{a, b}})
	if o, ok := u.get(v).(*ObjectType); !ok || o.ShapeId != BuiltInMixedReadonlyId {
		t.Errorf("mixed readonly and primitive: got %s", PrintType(u.get(v)))
	}
	c, w := MakeType(), MakeType()
	u.unify(c, &ObjectType{ShapeId: BuiltInArrayId})
	u.unify(w, &PhiType{Operands: []Type{a, c}})
	if o, ok := u.get(w).(*ObjectType); !ok || o.ShapeId != BuiltInArrayId {
		t.Errorf("mixed readonly and array: got %s", PrintType(u.get(w)))
	}
}

func TestInferTypes_unifier_keeps_a_phi_of_different_types_unresolved(t *testing.T) {
	u := newInferTypesUnifier()
	a, b, v := MakeType(), MakeType(), MakeType()
	u.unify(a, &PrimitiveType{})
	u.unify(b, &ObjectType{ShapeId: BuiltInArrayId})
	u.unify(v, &PhiType{Operands: []Type{a, b}})
	if _, ok := u.get(v).(*PhiType); !ok {
		t.Errorf("got %s", PrintType(u.get(v)))
	}
}

func TestInferTypes_unifier_removes_the_variable_from_a_phi_that_refers_to_it(t *testing.T) {
	u := newInferTypesUnifier()
	a, v := MakeType(), MakeType()
	u.unify(v, &PhiType{Operands: []Type{a, &PhiType{Operands: []Type{MakeType(), v}}}})
	phi, ok := u.get(v).(*PhiType)
	if !ok || len(phi.Operands) != 2 || len(phi.Operands[1].(*PhiType).Operands) != 1 {
		t.Errorf("got %#v", u.get(v))
	}
}

func TestInferTypes_unifier_ignores_poly_types_and_unifies_function_returns(t *testing.T) {
	u := newInferTypesUnifier()
	v := MakeType()
	u.unify(v, &PolyType{})
	if _, ok := u.substitutions[v.Id]; ok {
		t.Errorf("a poly type was bound")
	}
	r1, r2 := MakeType(), &PrimitiveType{}
	u.unify(&FunctionType{Return: r1}, &FunctionType{Return: r2})
	if _, ok := u.get(r1).(*PrimitiveType); !ok {
		t.Errorf("return: got %s", PrintType(u.get(r1)))
	}
	r3 := MakeType()
	u.unify(&FunctionType{Return: r3}, &FunctionType{Return: &PrimitiveType{}, IsConstructor: true})
	if _, ok := u.substitutions[r3.Id]; ok {
		t.Errorf("a constructor and a function were unified")
	}
}
