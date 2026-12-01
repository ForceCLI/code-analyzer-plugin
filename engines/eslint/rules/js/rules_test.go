package js_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// parserDifferences lists the cases, by rule and case index, whose result
// differs from ESLint's because skyfire's tree, tokens or scope differ
// from espree's, with the difference. They are skipped. The group test
// files (<group>_rules_test.go) add their entries in init functions.
var parserDifferences = map[string]map[int]string{}

func addParserDifferences(rule string, cases map[int]string) {
	if parserDifferences[rule] == nil {
		parserDifferences[rule] = map[int]string{}
	}
	for i, reason := range cases {
		parserDifferences[rule][i] = reason
	}
}

// TestRules_match_eslint_rule_tests runs the cases of ESLint's tests of
// each ported rule (tests/lib/rules/<rule>.js) with the messages ESLint
// 9.39.5 reports for them, except the documented differences of
// testdata/differences.json: cases for which upstream's rule has a bug
// that the port does not reproduce.
func TestRules_match_eslint_rule_tests(t *testing.T) {
	differences = nil
	files, err := filepath.Glob("testdata/differences*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		differences = append(differences, ruletest.LoadDifferences(t, file)...)
	}
	var names []string
	for name := range js.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			runCases(t, "testdata/"+name+".json", parserDifferences[name])
		})
	}
}

// differences are the documented differences from upstream of
// testdata/differences.json.
var differences []ruletest.Difference

// runCases is ruletest.Run with the cases in skip skipped.
func runCases(t *testing.T, path string, skip map[int]string) {
	f := ruletest.Load(t, path)
	for i, c := range f.Cases {
		name := fmt.Sprintf("%d %s", i, c.Name)
		if c.Name == "" {
			code := []rune(c.Code)
			if len(code) > 60 {
				code = append(code[:60], []rune("...")...)
			}
			name = fmt.Sprintf("%d %q", i, string(code))
		}
		t.Run(name, func(t *testing.T) {
			if reason, ok := skip[i]; ok {
				t.Skipf("parser difference: %s", reason)
			}
			got, err := ruletest.Verify(t, f.Rule, c)
			if d := ruletest.FindDifference(differences, path, c); d != nil {
				ruletest.CheckDifference(t, c, d, got, err)
				return
			}
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			want := c.Messages
			if want == nil {
				want = []ruletest.Message{}
			}
			if got == nil {
				got = []ruletest.Message{}
			}
			if len(want) == 1 && want[0].Fatal {
				if len(got) != 1 || !got[0].Fatal {
					t.Errorf("code %q: ESLint reports %q, got %s", c.Code, want[0].Message, jsonOf(got))
				}
				return
			}
			if !reflect.DeepEqual(jsonOf(got), jsonOf(want)) {
				t.Errorf("code %q options %s:\n got %s\nwant %s", c.Code, jsonOf(c.Options), jsonOf(got), jsonOf(want))
			}
		})
	}
}

func jsonOf(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}
