package reacthooks_test

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reacthooks"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// skips are recorded cases that the tests leave out, with the reason.
var skips = []ruletest.Skip{}

// TestRules_match_plugin_rule_tests runs the cases of the plugin's rule
// tests (testdata/<rule>.json, recorded by
// generate/extract-react-rule-cases.js) with the messages the installed
// plugin reports for them with code analyzer's parsers and options, except
// the documented differences of testdata/differences.json.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	ruletest.RunPluginRuleFiles(t, "react-hooks", reacthooks.Rules, skips)
}

// TestRules_match_extra_cases runs the cases written for this port
// (testdata/cases/<rule>.js, recorded in testdata/extra/<rule>.json the
// same way): code on which the upstream rules throw, which
// testdata/differences.json documents, and the deprecated
// component-hook-factories, which reports nothing.
func TestRules_match_extra_cases(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	for _, rule := range []string{"rules-of-hooks", "exhaustive-deps", "component-hook-factories"} {
		t.Run(rule, func(t *testing.T) {
			ruletest.RunPluginCases(t, "testdata/extra/"+rule+".json", skips, differences...)
		})
	}
}
