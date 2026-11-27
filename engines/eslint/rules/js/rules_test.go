package js_test

import (
	"sort"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_eslint_rule_tests runs the cases of ESLint's tests of
// each ported rule (tests/lib/rules/<rule>.js) with the messages ESLint
// 9.39.5 reports for them.
func TestRules_match_eslint_rule_tests(t *testing.T) {
	var names []string
	for name := range js.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			ruletest.Run(t, "testdata/"+name+".json")
		})
	}
}
