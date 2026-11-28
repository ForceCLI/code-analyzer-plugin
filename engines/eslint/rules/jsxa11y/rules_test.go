package jsxa11y_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxa11y"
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
	ruletest.RunPluginRuleFiles(t, "jsx-a11y", jsxa11y.Rules, skips)
}

// TestRules_match_extra_cases runs the cases of testdata/cases/*-test.js,
// written for this port and recorded in testdata/extra with the installed
// plugin: code that makes upstream rules throw (the documented differences
// of testdata/differences.json) and code next to it.
func TestRules_match_extra_cases(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	files, err := filepath.Glob("testdata/extra/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
			ruletest.RunPluginCases(t, file, skips, differences...)
		})
	}
}
