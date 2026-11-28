package slds_test

import (
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_plugin_rule_tests runs the cases of the tests of
// @salesforce-ux/eslint-plugin-slds 1.2.1 (packages/eslint-plugin-slds/
// test/rules of salesforce-ux/slds-linter at tag 1.2.1) with the messages,
// locations and fixes the installed plugin reports for them with code
// analyzer's SLDS language options (generate/extract-slds-rule-cases.js),
// and the cases written for this port (testdata/cases). The cases in
// testdata/differences.json are upstream bugs the port does not reproduce.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	files, err := filepath.Glob("testdata/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no recorded cases", err)
	}
	for _, file := range files {
		if base := filepath.Base(file); base == "differences.json" || base == "chroma.json" {
			continue
		}
		t.Run(filepath.Base(file), func(t *testing.T) {
			ruletest.Run(t, file, differences...)
		})
	}
}
