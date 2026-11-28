package reactlayout_test

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactlayout"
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
	ruletest.RunPluginRuleFiles(t, "react", reactlayout.Rules, skips)
}
