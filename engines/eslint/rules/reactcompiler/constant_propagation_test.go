package reactcompiler

import (
	"math"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// compileThroughConstantPropagation compiles code with the pipeline and
// returns the dumps of the first function by name (the first dump of each
// name).
func compileThroughConstantPropagation(t *testing.T, code string) map[string]string {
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
		if _, ok := dumps[p.name]; !ok {
			dumps[p.name] = p.text
		}
	}
	return dumps
}

func TestConstantPropagation_folds_known_values_and_removes_the_branch_of_a_known_test(t *testing.T) {
	d := compileThroughConstantPropagation(t, "function Component(props) {\n  const x = 1 + 2;\n  const s = `a${x}b`;\n  if (x > 2) {\n    return <div>{s.length}</div>;\n  }\n  return <div>{props.y}</div>;\n}\n")
	got := d["ConstantPropagation"]
	for _, want := range []string{"$24 = 3\n", "$28 = \"a3b\"\n", "$33 = true\n", "$35 = 3\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("ConstantPropagation lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "If (") || strings.Contains(got, "props$21") && strings.Contains(got, "PropertyLoad") {
		t.Errorf("the branch of the known test is still there:\n%s", got)
	}
}

func TestEnterSSA_adds_a_phi_where_a_reassigned_variable_meets_and_constant_propagation_keeps_it_unknown(t *testing.T) {
	d := compileThroughConstantPropagation(t, "function Component(props) {\n  let x = 1;\n  if (props.a) {\n    x = 2;\n  }\n  return <div>{x}</div>;\n}\n")
	if !strings.Contains(d["SSA"], ": phi(") {
		t.Errorf("SSA has no phi:\n%s", d["SSA"])
	}
	if !strings.Contains(d["ConstantPropagation"], ": phi(") {
		t.Errorf("ConstantPropagation removed the phi of two different values:\n%s", d["ConstantPropagation"])
	}
}

func TestEliminateRedundantPhi_removes_a_phi_whose_operands_are_one_identifier(t *testing.T) {
	d := compileThroughConstantPropagation(t, "function Component(props) {\n  const x = props.x;\n  let y = 0;\n  for (let i = 0; i < props.n; i++) {\n    y = y + x;\n  }\n  return <div>{y}</div>;\n}\n")
	ssaPhis := strings.Count(d["SSA"], ": phi(")
	phis := strings.Count(d["EliminateRedundantPhi"], ": phi(")
	if phis >= ssaPhis {
		t.Errorf("EliminateRedundantPhi kept %d of %d phis:\n%s", phis, ssaPhis, d["EliminateRedundantPhi"])
	}
}

func TestConstantPropagation_binary_operators_follow_javascript(t *testing.T) {
	nan := math.NaN()
	inf := math.Inf(1)
	cases := []struct {
		op       string
		lhs, rhs any
		want     any
		folded   bool
	}{
		{"+", 1.0, 2.0, 3.0, true},
		{"+", "a", "b", "ab", true},
		{"+", "a", 1.0, nil, false},
		{"+", 1.0, "a", nil, false},
		{"-", 1.0, 3.0, -2.0, true},
		{"*", 0.1, 3.0, 0.30000000000000004, true},
		{"/", 1.0, 0.0, inf, true},
		{"/", "4", 2.0, nil, false},
		{"%", 5.5, 2.0, 1.5, true},
		{"%", -1.0, 1.0, math.Copysign(0, -1), true},
		{"%", 5.0, 0.0, nan, true},
		{"%", 5.0, inf, 5.0, true},
		{"**", 2.0, 10.0, 1024.0, true},
		{"**", 1.0, inf, nan, true},
		{"**", -1.0, math.Inf(-1), nan, true},
		{"**", 1.0, nan, nan, true},
		{"**", nan, 0.0, 1.0, true},
		{"|", 4294967297.0, 0.0, 1.0, true},
		{"|", 2147483648.0, 0.0, -2147483648.0, true},
		{"|", -0.5, 0.0, 0.0, true},
		{"|", nan, 3.0, 3.0, true},
		{"&", -1.0, 255.0, 255.0, true},
		{"^", 5.0, 3.0, 6.0, true},
		{"<<", 1.0, 31.0, -2147483648.0, true},
		{"<<", 1.0, 32.0, 1.0, true},
		{"<<", 1.0, -1.0, -2147483648.0, true},
		{">>", -8.0, 1.0, -4.0, true},
		{">>>", -1.0, 0.0, 4294967295.0, true},
		{">>>", -8.0, 33.0, 2147483644.0, true},
		{"<", 1.0, 2.0, true, true},
		{"<", nan, 1.0, false, true},
		{"<", "a", "b", nil, false},
		{">=", 2.0, 2.0, true, true},
		{"==", "1", 1.0, true, true},
		{"==", " \n12\t", 12.0, true, true},
		{"==", "0x10", 16.0, true, true},
		{"==", "", 0.0, true, true},
		{"==", "1e3", 1000.0, true, true},
		{"==", "abc", nan, false, true},
		{"==", true, "1", true, true},
		{"==", false, 0.0, true, true},
		{"==", nil, babel.Undefined, true, true},
		{"==", nil, 0.0, false, true},
		{"==", babel.Undefined, false, false, true},
		{"==", nan, nan, false, true},
		{"===", 0.0, math.Copysign(0, -1), true, true},
		{"===", "1", 1.0, false, true},
		{"===", babel.Undefined, babel.Undefined, true, true},
		{"===", nil, babel.Undefined, false, true},
		{"!=", nil, babel.Undefined, false, true},
		{"!==", nil, babel.Undefined, true, true},
		{"in", "a", "b", nil, false},
	}
	for _, c := range cases {
		got, folded := constantPropagationBinary(c.op, c.lhs, c.rhs)
		if folded != c.folded {
			t.Errorf("%v %s %v: folded %v, want %v", c.lhs, c.op, c.rhs, folded, c.folded)
			continue
		}
		if !folded {
			continue
		}
		if w, ok := c.want.(float64); ok {
			g, ok := got.(float64)
			if !ok || !(g == w && math.Signbit(g) == math.Signbit(w) || math.IsNaN(g) && math.IsNaN(w)) {
				t.Errorf("%v %s %v = %v, want %v", c.lhs, c.op, c.rhs, got, w)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%v %s %v = %v, want %v", c.lhs, c.op, c.rhs, got, c.want)
		}
	}
}

func TestConstantPropagation_truthiness_follows_javascript(t *testing.T) {
	for _, c := range []struct {
		v    any
		want bool
	}{
		{0.0, false}, {math.Copysign(0, -1), false}, {math.NaN(), false}, {"", false}, {nil, false},
		{babel.Undefined, false}, {false, false}, {1.0, true}, {"0", true}, {" ", true}, {true, true},
	} {
		if got := constantPropagationTruthy(c.v); got != c.want {
			t.Errorf("truthiness of %#v = %v, want %v", c.v, got, c.want)
		}
	}
}

func TestConstantPropagation_concatenation_joins_lone_surrogates_into_one_character(t *testing.T) {
	high := constantPropagationFromUTF16([]uint16{0xD83D})
	low := constantPropagationFromUTF16([]uint16{0xDE00})
	if got := constantPropagationConcat(high, low); got != "\U0001F600" {
		t.Errorf("got %q", got)
	}
	if got := constantPropagationConcat("é", "\U0001F600"); got != "é\U0001F600" {
		t.Errorf("got %q", got)
	}
	if got := constantPropagationConcat(low, high); got != low+high {
		t.Errorf("a low surrogate before a high one stays two lone surrogates, got %q", got)
	}
}

func TestConstantPropagation_template_literals_and_string_length_count_utf16_code_units(t *testing.T) {
	d := compileThroughConstantPropagation(t, "function Component() {\n  const n = 1 / 3;\n  const s = `x${n}${null}${true}${\"\U0001F600\"}`;\n  return <div>{s.length}</div>;\n}\n")
	got := d["ConstantPropagation"]
	for _, want := range []string{"\"x0.3333333333333333nulltrue\U0001F600\"", " = 29\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("ConstantPropagation lacks %q:\n%s", want, got)
		}
	}
}
