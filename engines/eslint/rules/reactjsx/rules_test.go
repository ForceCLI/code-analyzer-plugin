package reactjsx_test

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactjsx"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// skips are recorded cases that the tests leave out, with the reason.
var skips = []ruletest.Skip{
	{File: "jsx-filename-extension.json", Code: "module.exports = function MyComponent() { return <>\n</>; }", Filename: "<text>", Reason: "filename <text>: in the recording ESLint's Linter finds no configuration for the file and gives only that message; the rule gives no listeners for <text>"},
	{File: "jsx-filename-extension.json", Code: "module.exports = function MyComponent() { return <div>\n<div />\n</div>; }", Filename: "<text>", Reason: "filename <text>: in the recording ESLint's Linter finds no configuration for the file and gives only that message; the rule gives no listeners for <text>"},
}

// TestRules_match_plugin_rule_tests runs the cases of the plugin's rule
// tests (testdata/<rule>.json, recorded by
// generate/extract-react-rule-cases.js) with the messages the installed
// plugin reports for them with code analyzer's parsers and options, except
// the documented differences of testdata/differences.json.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	ruletest.RunPluginRuleFiles(t, "react", reactjsx.Rules, skips)
}
