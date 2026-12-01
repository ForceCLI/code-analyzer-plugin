package importplugin_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/importplugin"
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
// (testdata/tests/files) and the cases of testdata/cases/extra-cases*.js (in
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
	var names []string
	for name := range importplugin.Rules {
		names = append(names, strings.TrimPrefix(name, "import/"))
	}
	sort.Strings(names)
	// A rule without tests of its own (imports-first, the deprecated name
	// of first) has only extra cases.
	var files []string
	for _, rule := range names {
		for _, file := range []string{rule + ".json", "extra/" + rule + ".json"} {
			if _, err := os.Stat("testdata/" + file); err == nil {
				files = append(files, file)
			}
		}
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
					c.Code = strings.ReplaceAll(c.Code, "<testdata>", testdata)
					c.Error = strings.ReplaceAll(c.Error, "<testdata>", testdata)
					if !filepath.IsAbs(c.Filename) {
						c.Filename = filepath.Join(testdata, c.Filename)
					}
					c.Settings = withTestdataPath(c.Settings, testdata).(map[string]any)
					if c.Options != nil {
						c.Options = withTestdataPath(c.Options, testdata).([]any)
					}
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
					if g, w := normalize(got), strings.ReplaceAll(normalize(c.Messages), `\u003ctestdata\u003e`, testdata); g != w {
						t.Errorf("code %q file %s settings %v:\n got %s\nwant %s", c.Code, c.Filename, c.Settings, g, w)
					}
				})
			}
		})
	}
}

// withTestdataPath replaces "<testdata>" at the start of the strings of
// recorded settings and options with the path of the testdata folder.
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
