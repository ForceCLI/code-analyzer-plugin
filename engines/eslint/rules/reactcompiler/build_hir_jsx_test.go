package reactcompiler

import "testing"

func TestTrimJsxText_trims_lines_as_babel_cleans_jsx_text(t *testing.T) {
	cases := []struct {
		in   string
		want *string
	}{
		{"hello", Str("hello")},
		{"  hello  ", Str("  hello  ")},
		{"\n  hello\n  ", Str("hello")},
		{"a\n  b\r\n\tc  \rd", Str("a b c d")},
		{"\n   \n\t\n", nil},
		{"", nil},
		{"a\t\tb", Str("a  b")},
		{" \nx", Str("  x")},
		{"x \n\n y", Str("x y")},
	}
	for _, c := range cases {
		got := trimJsxText(c.in)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("trimJsxText(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
