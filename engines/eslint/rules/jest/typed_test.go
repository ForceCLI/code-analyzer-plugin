package jest_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestTypedRules_match_plugin_on_extra_typescript_cases runs the
// TypeScript cases of the files of testdata/cases (recorded in
// testdata/extra/typescript), those that name a project with the program
// of testdata/typed/fixtures.
func TestTypedRules_match_plugin_on_extra_typescript_cases(t *testing.T) {
	files, err := filepath.Glob("testdata/extra/typescript/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		rule := strings.TrimSuffix(filepath.Base(file), ".json")
		f := ruletest.LoadTS(t, file)
		for i, c := range f.Cases {
			t.Run(fmt.Sprintf("%s %d", rule, i), func(t *testing.T) {
				fixtures := ""
				if project, _ := c.ParserOptions["project"].(string); project != "" {
					fixtures = "testdata/typed/fixtures"
				}
				got, err := ruletest.VerifyTypedTS(t, f.Rule, nil, c, fixtures)
				if err != nil {
					t.Fatalf("Verify: %v", err)
				}
				if got == nil {
					got = []ruletest.Message{}
				}
				want := c.Messages
				if want == nil {
					want = []ruletest.Message{}
				}
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(want)
				if !reflect.DeepEqual(string(g), string(w)) {
					t.Errorf("code %q:\n got %s\nwant %s", c.Code, g, w)
				}
			})
		}
	}
}
