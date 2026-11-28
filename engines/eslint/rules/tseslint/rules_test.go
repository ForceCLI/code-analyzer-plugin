package tseslint_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint"
)

// TestRules_match_typescript_eslint_rule_tests runs the cases of
// typescript-eslint 8.68.0's rule tests (packages/eslint-plugin/tests/rules,
// recorded in testdata by generate/extract-tseslint-rule-cases.js) with the
// messages the installed plugin reports for them with code analyzer's
// TypeScript parser options, and the cases of testdata/cases/extra-cases.js
// (recorded in testdata/extra). testdata/skips/<rule>.json lists the cases
// that are not checked, with the reason, and testdata/differences/*.json
// the documented differences from upstream.
func TestRules_match_typescript_eslint_rule_tests(t *testing.T) {
	var names []string
	for name := range tseslint.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	var differences []ruletest.Difference
	files, _ := filepath.Glob("testdata/differences/*.json")
	for _, f := range files {
		differences = append(differences, ruletest.LoadDifferences(t, f)...)
	}
	for _, name := range names {
		rule := strings.TrimPrefix(name, "@typescript-eslint/")
		t.Run(rule, func(t *testing.T) {
			ruletest.RunTS(t, "testdata/"+rule+".json", tseslint.Rules[name], loadSkips(t, rule), differences...)
			if _, err := os.Stat("testdata/extra/" + rule + ".json"); err == nil {
				t.Run("extra", func(t *testing.T) {
					ruletest.RunTS(t, "testdata/extra/"+rule+".json", tseslint.Rules[name], nil, differences...)
				})
			}
		})
	}
}

func loadSkips(t *testing.T, rule string) []ruletest.TSSkip {
	data, err := os.ReadFile("testdata/skips/" + rule + ".json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var skips []ruletest.TSSkip
	if err := json.Unmarshal(data, &skips); err != nil {
		t.Fatal(err)
	}
	for i := range skips {
		skips[i].File = rule + ".json"
	}
	return skips
}
