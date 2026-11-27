package astutils

import "testing"

// TestCanTokensBeAdjacent_with_fragments checks cases of ESLint's
// tests/lib/rules/utils/ast-utils.js (canTokensBeAdjacent) that pass code
// fragments, and fragments that are one keyword.
func TestCanTokensBeAdjacent_with_fragments(t *testing.T) {
	cases := []struct {
		left, right string
		want        bool
	}{
		{"a", "b", false},
		{"a", "(b)", true},
		{"(a)", "b", true},
		{"a", "`b`", true},
		{"a", "/*b*/", true},
		{"a", "// b", true},
		{"1", ".5", false},
		{"a", ".5", true},
		{"+", "+b", false},
		{"-", "-b", false},
		{"++", "+b", false},
		{"+", "-b", true},
		{"/", "/b/", false},
		{"a", "#b", true},
		{"catch", "(e)", true},
		{"do", "foo", false},
		{"do", "{}", true},
		{"typeof", "!a", true},
	}
	for _, c := range cases {
		left, okL := LastTokenOf(c.left)
		right, okR := FirstTokenOf(c.right)
		got := okL && okR && CanTokensBeAdjacent(left, right)
		if got != c.want {
			t.Errorf("canTokensBeAdjacent(%q, %q) = %v, want %v (tokens %+v %+v)", c.left, c.right, got, c.want, left, right)
		}
	}
}
