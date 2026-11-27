package jest_test

import (
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jest"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_plugin_rule_tests runs the cases of eslint-plugin-jest
// 29.16.0's tests (src/rules/__tests__/<rule>.test.ts, in testdata) and the
// cases of testdata/cases/extra-cases.js (in testdata/extra) with the
// messages the installed plugin reports for them with code analyzer's
// Babel options, except the documented differences of
// testdata/differences.json.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	var names []string
	for name := range jest.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	for _, name := range names {
		file := strings.TrimPrefix(name, "jest/") + ".json"
		t.Run(name, func(t *testing.T) {
			ruletest.Run(t, "testdata/"+file, differences...)
			if _, err := os.Stat("testdata/extra/" + file); err == nil {
				t.Run("extra", func(t *testing.T) {
					ruletest.Run(t, "testdata/extra/"+file, differences...)
				})
			}
		})
	}
}
