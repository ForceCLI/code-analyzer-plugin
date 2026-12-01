package importplugin

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// orderTestSorter is the comparison of order's alphabetize option for
// paths, which is not consistent: "./z" sorts before "../a/b" by its
// number of segments, "../a/b" before "./a/b/c", and "./a/b/c" before
// "./z" by name.
func orderTestSorter(importA, importB string) float64 {
	return orderSorter(nil, orderAlphabetize{order: "asc", orderImportKind: "ignore"})(&orderEntry{value: importA}, &orderEntry{value: importB})
}

// The expected orders are those of Node.js 25's Array#sort with the
// same comparison.
func TestV8Sort_orders_items_as_v8_does_for_an_inconsistent_comparison(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"./z", "../a/b", "./a/b/c"}, []string{"./z", "../a/b", "./a/b/c"}},
		{[]string{"./a/b/c", "./z", "../a/b", "../q", "./b"}, []string{"./a/b/c", "./b", "./z", "../a/b", "../q"}},
		{[]string{"../a/b/c/d", "./z", "./y/x", "../c", "./a/b", "../a"}, []string{"./a/b", "./y/x", "./z", "../a", "../a/b/c/d", "../c"}},
		{[]string{"./z", "../a/b", "./a/b/c", "../q", "./b", "../c", "./y/x", "../a", "./a"}, []string{"./z", "../a", "../a/b", "../c", "../q", "./a", "./a/b/c", "./b", "./y/x"}},
		{[]string{"./a", "./b", "../x/y", "./c/d/e", "../a", "./z", "../b/c", "./q", "../m"}, []string{"./a", "./b", "../a", "./q", "../b/c", "../m", "../x/y", "./c/d/e", "./z"}},
	}
	for _, c := range cases {
		got := append([]string{}, c.in...)
		v8V8Sort(got, orderTestSorter)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("sort %q: got %q, want %q", c.in, got, c.want)
		}
	}
}

// The expected results are those of minimatch 3.1.5, the version
// eslint-plugin-import 2.32.0 uses.
func TestImportMinimatch_matches_minimatch_3_with_the_options_of_path_groups(t *testing.T) {
	cases := []struct {
		path, pattern string
		options       map[string]any
		want          bool
	}{
		{"#a", "#a", map[string]any{"nocomment": true}, true},
		{"#a", "#a", map[string]any{}, false},
		{"a", " a ", map[string]any{}, true},
		{"!a", "!a", map[string]any{"nonegate": true}, true},
		{"b", "!a", map[string]any{}, true},
		{"a", "!a", map[string]any{"flipNegate": true}, true},
		{"b", "!a", map[string]any{"flipNegate": true}, false},
		{"x/.h", "x/*", map[string]any{"dot": true}, true},
		{"x/.h", "x/*", map[string]any{}, false},
		{"x/y/z.css", "*.css", map[string]any{"matchBase": true}, true},
		{"x/y/z.css", "*.css", map[string]any{}, false},
		{"a//b", "a/b", map[string]any{}, true},
		{"", "", map[string]any{}, true},
		{"a", " ", map[string]any{}, false},
	}
	for _, c := range cases {
		if got := importMinimatch(c.path, c.pattern, c.options); got != c.want {
			t.Errorf("importMinimatch(%q, %q, %v) = %v, want %v", c.path, c.pattern, c.options, got, c.want)
		}
	}
}

func TestOrderParseInt_truncates_the_string_of_a_rank_as_parseInt_does(t *testing.T) {
	cases := map[string]float64{"2": 2, "2.1": 2, "-0.1": 0, "100.5": 100, "1e-7": 1}
	for s, want := range cases {
		if got := orderParseInt(s); got != want {
			t.Errorf("orderParseInt(%q) = %v, want %v", s, got, want)
		}
	}
	if got := orderParseInt(jsvalue.NumberToString(4.2)); got != 4 {
		t.Errorf("orderParseInt of 4.2 = %v, want 4", got)
	}
}

func TestOrderToLowerCase_maps_dotted_capital_i_to_two_code_points(t *testing.T) {
	if got := orderToLowerCase("İA"); got != "i̇a" {
		t.Errorf("got %q", got)
	}
	if !strings.HasPrefix(orderToLowerCase("ABC"), "abc") {
		t.Error("ASCII letters are not lowered")
	}
}
