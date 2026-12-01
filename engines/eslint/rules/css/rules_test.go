package css_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// skippedCase is a recorded case the port cannot match, with the reason.
type skippedCase struct {
	File    string `json:"file"`
	Code    string `json:"code"`
	Options []any  `json:"options,omitempty"`
	Reason  string `json:"reason"`
}

func loadSkipped(t *testing.T) []skippedCase {
	t.Helper()
	data, err := os.ReadFile("testdata/skipped.json")
	if err != nil {
		t.Fatal(err)
	}
	var skipped []skippedCase
	if err := json.Unmarshal(data, &skipped); err != nil {
		t.Fatal(err)
	}
	return skipped
}

func findSkipped(skipped []skippedCase, file string, c ruletest.Case) *skippedCase {
	for i, s := range skipped {
		if s.Code != c.Code || !strings.HasSuffix(file, s.File) {
			continue
		}
		if s.Options != nil && jsonOf(s.Options) != jsonOf(c.Options) {
			continue
		}
		return &skipped[i]
	}
	return nil
}

func jsonOf(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// TestRules_match_plugin_rule_tests runs the cases of the tests of
// @eslint/css 0.9.0 (tests/rules of eslint/css at tag css-v0.9.0) with
// the messages the installed plugin reports for them with code analyzer's
// CSS language options (generate/extract-css-rule-cases.js), and the
// cases written for this port (testdata/cases). The cases in
// testdata/differences.json are upstream bugs and errors the port does
// not reproduce; the cases in testdata/skipped.json depend on prelude
// nodes skyfire's csstree does not build.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	skipped := loadSkipped(t)
	files, err := filepath.Glob("testdata/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no recorded cases", err)
	}
	for _, file := range files {
		if base := filepath.Base(file); base == "differences.json" || base == "skipped.json" {
			continue
		}
		t.Run(filepath.Base(file), func(t *testing.T) {
			f := ruletest.Load(t, file)
			for i, c := range f.Cases {
				name := fmt.Sprintf("%d %q", i, c.Code)
				if c.Name != "" {
					name = fmt.Sprintf("%d %s", i, c.Name)
				}
				t.Run(name, func(t *testing.T) {
					if s := findSkipped(skipped, file, c); s != nil {
						t.Skip(s.Reason)
					}
					got, err := ruletest.Verify(t, f.Rule, c)
					if d := ruletest.FindDifference(differences, file, c); d != nil {
						ruletest.CheckDifference(t, c, d, got, err)
						return
					}
					if c.Error != "" {
						t.Fatalf("code %q: ESLint throws %q; the case needs a documented difference", c.Code, c.Error)
					}
					if err != nil {
						t.Fatalf("Verify: %v", err)
					}
					want := c.Messages
					if want == nil {
						want = []ruletest.Message{}
					}
					if got == nil {
						got = []ruletest.Message{}
					}
					if jsonOf(got) != jsonOf(want) {
						t.Errorf("code %q options %s:\n got %s\nwant %s", c.Code, jsonOf(c.Options), jsonOf(got), jsonOf(want))
					}
				})
			}
		})
	}
}
