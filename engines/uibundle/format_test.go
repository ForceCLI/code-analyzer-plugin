package uibundle

import "testing"

// The expected strings are those of Number.prototype.toFixed in Node.js.
func TestToFixed_matches_JavaScript(t *testing.T) {
	cases := []struct {
		x      float64
		digits int
		want   string
	}{
		{0.125, 2, "0.13"}, {1.005, 2, "1.00"}, {33.333333, 2, "33.33"}, {-0.001, 2, "-0.00"},
		{2.5, 0, "3"}, {0.05, 1, "0.1"}, {99.95, 1, "100.0"}, {1e21, 2, "1e+21"}, {100, 0, "100"}, {0, 1, "0.0"},
	}
	for _, c := range cases {
		if got := toFixed(c.x, c.digits); got != c.want {
			t.Errorf("toFixed(%v, %d) = %q, want %q", c.x, c.digits, got, c.want)
		}
	}
}
