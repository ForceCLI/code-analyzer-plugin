package importplugin_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// parseErrorsMessage matches the message of a module that does not
// parse, whose parser message differs between Babel and skyfire.
var parseErrorsMessage = regexp.MustCompile(`^(Parse errors in imported module '[^']*'): .*$`)

func normalize(messages []ruletest.Message) string {
	if messages == nil {
		messages = []ruletest.Message{}
	}
	for i := range messages {
		messages[i].Message = parseErrorsMessage.ReplaceAllString(messages[i].Message, "$1")
	}
	data, _ := json.Marshal(messages)
	return string(data)
}

// TestRules_match_plugin_rule_tests runs the cases of eslint-plugin-import
// 2.32.0's tests (tests/src/rules/<rule>.js, in testdata) on its fixtures
// (testdata/tests/files) and the cases of testdata/cases/extra-cases.js (in
// testdata/extra) with the messages the installed plugin reports for them
// with code analyzer's Babel options, except the documented differences of
// testdata/differences.json.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	var files []string
	for _, rule := range []string{"default", "export", "named", "namespace"} {
		files = append(files, rule+".json", "extra/"+rule+".json")
	}
	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			f := ruletest.Load(t, "testdata/"+file)
			for i, c := range f.Cases {
				t.Run(fmt.Sprintf("%d %q", i, c.Code), func(t *testing.T) {
					abs, err := filepath.Abs(filepath.Join("testdata", c.Filename))
					if err != nil {
						t.Fatal(err)
					}
					c.Filename = abs
					got, err := ruletest.Verify(t, f.Rule, c)
					if d := ruletest.FindDifference(differences, "testdata/"+file, c); d != nil {
						ruletest.CheckDifference(t, c, d, got, err)
						return
					}
					if c.Error != "" {
						if err == nil {
							t.Errorf("ESLint throws %q, got no error", c.Error)
						}
						return
					}
					if err != nil {
						t.Fatalf("Verify: %v", err)
					}
					if g, w := normalize(got), normalize(c.Messages); g != w {
						t.Errorf("code %q file %s settings %v:\n got %s\nwant %s", c.Code, c.Filename, c.Settings, g, w)
					}
				})
			}
		})
	}
}
