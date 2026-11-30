package tsutil

import "testing"

func TestRequiresQuotingForTarget_uses_the_es5_identifier_tables_before_es2015(t *testing.T) {
	cases := []struct {
		name      string
		es5, want bool
	}{
		{"foo", true, false},
		{"foo", false, false},
		{"1foo", true, true},
		{"", true, true},
		{"ℵ", true, false},
		// U+2118 is an identifier start of Unicode's Other_ID_Start, which
		// TypeScript 5.9's ES5 table does not have.
		{"℘", true, true},
		{"℘", false, false},
		{"a‌", true, false},
	}
	for _, c := range cases {
		if got := RequiresQuotingForTarget(c.name, c.es5); got != c.want {
			t.Errorf("RequiresQuotingForTarget(%q, %v) = %v, want %v", c.name, c.es5, got, c.want)
		}
	}
}
