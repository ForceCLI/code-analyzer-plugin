package importplugin

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// TestMinimatchMakeRe_tests_paths_as_minimatch_3_makeRe_does checks the
// port of minimatch.makeRe against testdata/minimatch3_makere_cases.json:
// [pattern, path, result] triples that minimatch 3.1.5 gives, with null
// where makeRe returns false. They were recorded with Node.js from
// code analyzer's node_modules: for each pattern p and path s,
// mm.makeRe(p) === false ? null : mm.makeRe(p).test(s).
func TestMinimatchMakeRe_tests_paths_as_minimatch_3_makeRe_does(t *testing.T) {
	data, err := os.ReadFile("testdata/minimatch3_makere_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][3]any
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		pattern, path := c[0].(string), c[1].(string)
		re := minimatchMakeRe(pattern)
		if c[2] == nil {
			if re != nil {
				t.Errorf("makeRe(%q) = /%s/, want false", pattern, re.Source())
			}
			continue
		}
		if re == nil {
			t.Errorf("makeRe(%q) = false, want a regular expression", pattern)
			continue
		}
		got, err := re.Test(jsregex.TextFromString(path))
		if err != nil {
			t.Fatal(err)
		}
		if got != c[2].(bool) {
			t.Errorf("makeRe(%q) /%s/ test %q = %v, want %v", pattern, re.Source(), path, got, c[2])
		}
	}
}
