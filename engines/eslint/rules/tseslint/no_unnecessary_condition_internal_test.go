package tseslint

import (
	"math/big"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

func TestLiteralComparison_compares_literal_values_as_javascript_does(t *testing.T) {
	one := big.NewInt(1)
	for _, c := range []struct {
		left     any
		operator string
		right    any
		want     bool
	}{
		{true, "===", false, false},
		{true, "==", 1.0, true},
		{nil, "==", jsvalue.Undefined, true},
		{nil, "===", jsvalue.Undefined, false},
		{nil, "==", 0.0, false},
		{nil, ">=", 0.0, true},
		{jsvalue.Undefined, "<", 1.0, false},
		{jsvalue.Undefined, ">=", 1.0, false},
		{"1", "==", 1.0, true},
		{"1", "===", 1.0, false},
		{"a", "<", "b", true},
		{"10", "<", "9", true},
		{"10", "<", 9.0, false},
		{one, "==", 1.0, true},
		{one, "===", 1.0, false},
		{one, "===", big.NewInt(1), true},
		{one, "==", "1", true},
		{one, "==", "0x1", true},
		{one, "==", "1.0", false},
		{one, "<", "2", true},
		{one, "<", "x", false},
		{one, ">=", "x", false},
		{one, "<", 1.5, true},
		{"", "==", 0.0, true},
		{"", "!=", false, false},
	} {
		if got := literalComparison(c.left, c.operator, c.right); got != c.want {
			t.Errorf("%v %s %v: %v, want %v", c.left, c.operator, c.right, got, c.want)
		}
	}
}

func TestJSStringToBigInt_takes_the_integers_of_bigint_strings(t *testing.T) {
	for s, want := range map[string]string{
		" 12 ": "12", "+12": "12", "-12": "-12", "": "0", "0x1f": "31", "0o17": "15", "0b101": "5",
		"-0x1f": "", "1_0": "", "1.5": "", "1e3": "", "0x": "", "+-1": "",
	} {
		got := jsStringToBigInt(s)
		switch {
		case want == "" && got != nil:
			t.Errorf("%q: %v, want none", s, got)
		case want != "" && (got == nil || got.String() != want):
			t.Errorf("%q: %v, want %s", s, got, want)
		}
	}
}
