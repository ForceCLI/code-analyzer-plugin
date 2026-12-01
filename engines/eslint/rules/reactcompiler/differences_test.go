package reactcompiler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// documentedDifference is an ESLint case of testdata/differences.json
// (generate/record-differences.js): code for which the installed plugin
// reports Upstream because of an upstream bug that the port does not
// reproduce, and the plugin with the bug removed reports Messages, which
// the port must report.
type documentedDifference struct {
	Bug        string                `json:"bug"`
	Name       string                `json:"name"`
	Difference string                `json:"difference"`
	Filename   string                `json:"filename"`
	Code       string                `json:"code"`
	Options    json.RawMessage       `json:"options"`
	Upstream   []recordedLintMessage `json:"upstream"`
	Messages   []recordedLintMessage `json:"messages"`
}

func describeLintMessages(messages []recordedLintMessage) string {
	var out []string
	for _, m := range messages {
		if m.RuleID == nil || !isCompilerRuleMessage(*m.RuleID) {
			continue
		}
		out = append(out, fmt.Sprintf("%s %d:%d %q", *m.RuleID, m.Line, m.Column, firstLine(m.Message)))
	}
	return strings.Join(out, "\n")
}

func TestDifferences_rules_report_what_upstream_intends_where_an_upstream_bug_is_not_reproduced(t *testing.T) {
	var differences []documentedDifference
	loadJSON(t, "differences.json", &differences)
	checked := 0
	for _, d := range differences {
		if d.Code == "" {
			continue
		}
		checked++
		t.Run(d.Name, func(t *testing.T) {
			t.Logf("documented difference from upstream: %s", d.Difference)
			if toJSON(d.Upstream) == toJSON(d.Messages) {
				t.Errorf("the recorded upstream messages equal the port's; the difference does not apply")
			}
			parser := "babel"
			if strings.HasSuffix(d.Filename, ".ts") || strings.HasSuffix(d.Filename, ".tsx") {
				parser = "typescript"
			}
			var options []any
			if !isDefaultOptions(d.Options) {
				options, _ = decodeOrdered(t, string(d.Options)).([]any)
			}
			var got []recordedLintMessage
			for _, m := range lintForTest(t, d.Code, d.Filename, parser, compilerRuleIDs(), options) {
				id := m.RuleID
				got = append(got, recordedLintMessage{RuleID: &id, Message: m.Message, Line: m.Line, Column: m.Column})
			}
			if have, want := describeLintMessages(got), describeLintMessages(d.Messages); have != want {
				t.Errorf("messages of the ported rules:\n%s\nwant:\n%s", have, want)
			}
		})
	}
	if checked == 0 {
		t.Fatal("testdata/differences.json has no ESLint cases")
	}
}

// compilerRuleIDs returns the ids of the 26 compiler rules.
func compilerRuleIDs() []string {
	var ids []string
	for id := range Rules {
		ids = append(ids, id)
	}
	return ids
}

// upstreamBugSwitches are the unexported switches that put an upstream bug
// back into the port, by the bug's name in testdata/differences.json.
var upstreamBugSwitches = map[string]*bool{
	"outlineJsxRewriteIndex":           &reproduceOutlineJsxRewriteIndex,
	"objectMethodComputed":             &reproduceObjectMethodComputed,
	"validateSourceLocationsGenerated": &reproduceValidateSourceLocationsGenerated,
}

func TestDifferences_the_port_with_the_upstream_bug_put_back_reports_the_upstream_messages(t *testing.T) {
	var differences []documentedDifference
	loadJSON(t, "differences.json", &differences)
	checked := map[string]bool{}
	for _, d := range differences {
		bugSwitch, ok := upstreamBugSwitches[d.Bug]
		if !ok || d.Code == "" {
			continue
		}
		checked[d.Bug] = true
		t.Run(d.Name, func(t *testing.T) {
			parser := "babel"
			if strings.HasSuffix(d.Filename, ".ts") || strings.HasSuffix(d.Filename, ".tsx") {
				parser = "typescript"
			}
			var options []any
			if !isDefaultOptions(d.Options) {
				options, _ = decodeOrdered(t, string(d.Options)).([]any)
			}
			for _, reproduce := range []bool{true, false} {
				// The rules cache the compiler's events by file name and
				// text, so each run starts with an empty cache.
				runCache.Lock()
				runCache.lru = newLRUCache(10)
				runCache.Unlock()
				*bugSwitch = reproduce
				messages := lintForTest(t, d.Code, d.Filename, parser, compilerRuleIDs(), options)
				*bugSwitch = false
				want := d.Messages
				if reproduce {
					want = d.Upstream
				}
				var have, wanted []string
				for _, m := range messages {
					have = append(have, fmt.Sprintf("%s %d:%d %s", m.RuleID, m.Line, m.Column, m.Message))
				}
				for _, m := range want {
					if m.RuleID != nil {
						wanted = append(wanted, fmt.Sprintf("%s %d:%d %s", *m.RuleID, m.Line, m.Column, m.Message))
					}
				}
				if strings.Join(have, "\n") != strings.Join(wanted, "\n") {
					t.Errorf("with the bug put back %v, the port reports:\n%s\nwant:\n%s", reproduce, strings.Join(have, "\n"), strings.Join(wanted, "\n"))
				}
			}
		})
	}
	for bug := range upstreamBugSwitches {
		if !checked[bug] {
			t.Errorf("testdata/differences.json has no case of %s", bug)
		}
	}
}
