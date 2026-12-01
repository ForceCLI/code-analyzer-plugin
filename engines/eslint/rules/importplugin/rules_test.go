package importplugin_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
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
// testdata/differences.json. The cases run in testdata, the working
// directory of the recording, against which relative paths of the
// settings resolve.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, rule := range []string{"default", "export", "named", "namespace", "no-unresolved"} {
		files = append(files, rule+".json", "extra/"+rule+".json")
	}
	cases := map[string]ruletest.File{}
	for _, file := range files {
		cases[file] = ruletest.Load(t, "testdata/"+file)
	}
	t.Chdir(testdata)
	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			f := cases[file]
			for i, c := range f.Cases {
				t.Run(fmt.Sprintf("%d %q", i, c.Code), func(t *testing.T) {
					c.Filename = filepath.Join(testdata, c.Filename)
					c.Settings = withTestdataPath(c.Settings, testdata).(map[string]any)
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

// withTestdataPath replaces "<testdata>" at the start of the strings of
// recorded settings with the path of the testdata folder.
func withTestdataPath(v any, testdata string) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return x
		}
		out := map[string]any{}
		for k, item := range x {
			out[k] = withTestdataPath(item, testdata)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = withTestdataPath(item, testdata)
		}
		return out
	case string:
		if rest, ok := strings.CutPrefix(x, "<testdata>"); ok {
			return testdata + rest
		}
	}
	return v
}
