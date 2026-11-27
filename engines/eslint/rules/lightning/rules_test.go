package lightning_test

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_plugin_rule_tests runs the cases of the tests of
// @salesforce/eslint-plugin-lightning 2.0.0
// (test/lib/rules/valid-apex-method-invocation.js) with the messages the
// installed plugin reports for them with code analyzer's Babel options.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	ruletest.Run(t, "testdata/valid-apex-method-invocation.json")
}
