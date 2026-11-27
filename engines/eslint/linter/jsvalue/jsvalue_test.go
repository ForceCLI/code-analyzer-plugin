package jsvalue

import (
	"math"
	"testing"
)

func TestNumberToString(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0"}, {1, "1"}, {-1.5, "-1.5"}, {21.35, "21.35"}, {1e21, "1e+21"}, {1e-7, "1e-7"},
		{0.000001, "0.000001"}, {123456789012345680000, "123456789012345680000"},
		{math.NaN(), "NaN"}, {math.Inf(1), "Infinity"}, {math.Inf(-1), "-Infinity"},
	}
	for _, tt := range tests {
		if got := NumberToString(tt.in); got != tt.want {
			t.Errorf("NumberToString(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestStringToNumber(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"", 0}, {"  12 ", 12}, {"0x1F", 31}, {"0b101", 5}, {"0o17", 15}, {"1e3", 1000}, {".5", 0.5},
		{"5.", 5}, {"+5", 5}, {"-5", -5}, {"Infinity", math.Inf(1)}, {"-Infinity", math.Inf(-1)},
	}
	for _, tt := range tests {
		if got := StringToNumber(tt.in); got != tt.want {
			t.Errorf("StringToNumber(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
	for _, in := range []string{"abc", "1_000", "-0x10", "0x", "1e", ".", "e5", "+-1", "inf", "nan"} {
		if got := StringToNumber(in); !math.IsNaN(got) {
			t.Errorf("StringToNumber(%q) = %v, want NaN", in, got)
		}
	}
}

func TestRelationalOperators(t *testing.T) {
	if !LessThan("a", "b") || LessThan("b", "a") || !LessThan(1.0, "2") || LessThan(Undefined, 1.0) || LessThan(1.0, Undefined) {
		t.Error("LessThan")
	}
	if !GreaterOrEqual(nil, 0.0) || !LessOrEqual(2.0, 2.0) || GreaterThan("10", "9") || !GreaterThan(10.0, "9") {
		t.Error("comparison of mixed values")
	}
}

func TestToStringAndTypeOf(t *testing.T) {
	if ToString(nil) != "null" || ToString(Undefined) != "undefined" || ToString(true) != "true" || ToString([]any{1.0, nil, "a"}) != "1,,a" {
		t.Error("ToString")
	}
	if TypeOf(nil) != "object" || TypeOf(Undefined) != "undefined" || TypeOf(1.0) != "number" || TypeOf("") != "string" || TypeOf(RegExp{}) != "object" {
		t.Error("TypeOf")
	}
}
