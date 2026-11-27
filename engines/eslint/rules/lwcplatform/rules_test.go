package lwcplatform_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lwcplatform"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_plugin_rules runs the cases of testdata/cases/cases.js
// with the messages that @lwc/eslint-plugin-lwc-platform 6.3.0 reports for
// them with code analyzer's Babel options. The plugin's own tests are not
// published. The documented differences of testdata/differences.json are
// checked against the port's results.
func TestRules_match_plugin_rules(t *testing.T) {
	var names []string
	for name := range lwcplatform.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			ruletest.Run(t, "testdata/"+strings.TrimPrefix(name, "@lwc/lwc-platform/")+".json", differences...)
		})
	}
}
