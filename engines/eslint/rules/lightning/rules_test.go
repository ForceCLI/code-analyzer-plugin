package lightning_test

import (
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lightning"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_plugin_rule_tests runs the cases of the tests of
// @salesforce/eslint-plugin-lightning 2.0.0 (test/lib/rules/<rule>.js, in
// testdata) and the cases of testdata/cases/extra-cases.js (in
// testdata/extra) with the messages the installed plugin reports for them
// with code analyzer's Babel options.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	var names []string
	for name := range lightning.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		file := strings.TrimPrefix(name, "@salesforce/lightning/") + ".json"
		t.Run(name, func(t *testing.T) {
			ruletest.Run(t, "testdata/"+file)
			if _, err := os.Stat("testdata/extra/" + file); err == nil {
				t.Run("extra", func(t *testing.T) {
					ruletest.Run(t, "testdata/extra/"+file)
				})
			}
		})
	}
}
