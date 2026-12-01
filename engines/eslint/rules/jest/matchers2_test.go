package jest_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// noLargeSnapshotsTestPattern is the regular expression that the plugin's
// tests of no-large-snapshots give allowedSnapshots. The recorded options
// hold it as {}, since JSON has no regular expressions.
var noLargeSnapshotsTestPattern = jsvalue.RegExp{Pattern: `a big component \d+`, Flags: "u"}

// withRecordedPatterns returns options whose allowedSnapshots entries
// recorded as {} are the regular expression of the plugin's tests.
func withRecordedPatterns(options []any) []any {
	out := make([]any, len(options))
	copy(out, options)
	for i, option := range out {
		object, ok := option.(map[string]any)
		if !ok {
			continue
		}
		allowed, ok := object["allowedSnapshots"].(map[string]any)
		if !ok {
			continue
		}
		replacedAllowed := map[string]any{}
		for file, entries := range allowed {
			list, ok := entries.([]any)
			if !ok {
				replacedAllowed[file] = entries
				continue
			}
			replaced := make([]any, len(list))
			for j, entry := range list {
				if m, ok := entry.(map[string]any); ok && len(m) == 0 {
					replaced[j] = noLargeSnapshotsTestPattern
				} else {
					replaced[j] = entry
				}
			}
			replacedAllowed[file] = replaced
		}
		replacedObject := map[string]any{}
		for k, v := range object {
			replacedObject[k] = v
		}
		replacedObject["allowedSnapshots"] = replacedAllowed
		out[i] = replacedObject
	}
	return out
}

// TestNoLargeSnapshots_matches_plugin_rule_tests_with_their_regular_expressions
// runs the recorded cases of no-large-snapshots with the regular
// expressions of the plugin's tests in place of the {} that the recording
// writes for them (with {} the rule throws, as upstream does), and the
// extra cases.
func TestNoLargeSnapshots_matches_plugin_rule_tests_with_their_regular_expressions(t *testing.T) {
	t.Run("extra", func(t *testing.T) {
		ruletest.Run(t, "testdata/extra/no-large-snapshots.json")
	})
	f := ruletest.Load(t, "testdata/no-large-snapshots.json")
	for i, c := range f.Cases {
		t.Run(fmt.Sprintf("%d %q", i, c.Code), func(t *testing.T) {
			c.Options = withRecordedPatterns(c.Options)
			got, err := ruletest.Verify(t, f.Rule, c)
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
			if !reflect.DeepEqual(got, want) {
				t.Errorf("options %v:\n got %v\nwant %v", c.Options, got, want)
			}
		})
	}
}

// TestNoLargeSnapshots_allows_a_snapshot_whose_name_matches_a_regular_expression
// checks the branch of allowedSnapshots that the plugin's tests do not
// reach: a regular expression that matches the snapshot's name.
func TestNoLargeSnapshots_allows_a_snapshot_whose_name_matches_a_regular_expression(t *testing.T) {
	code := "exports[`a big component 12`] = `\n" + repeatLine(60) + "`;\nexports[`other`] = `\n" + repeatLine(60) + "`;\n"
	c := ruletest.Case{
		Code:     code,
		Parser:   "babel",
		Filename: "/mock-component.jsx.snap",
		Options: []any{map[string]any{"allowedSnapshots": map[string]any{
			"/mock-component.jsx.snap": []any{jsvalue.RegExp{Pattern: `^a BIG component \d+$`, Flags: "i"}},
		}}},
	}
	got, err := ruletest.Verify(t, "jest/no-large-snapshots", c)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(got) != 1 || got[0].Line != 63 || got[0].Message != "Expected Jest snapshot to be smaller than 50 lines but was 61 lines long" {
		t.Errorf("got %v, want one report of the snapshot `other` at line 63", got)
	}
}

func repeatLine(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += "line\n"
	}
	return s
}
