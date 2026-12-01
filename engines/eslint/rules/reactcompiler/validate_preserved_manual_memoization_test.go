package reactcompiler

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePreservedManualMemoization_rule_reports_the_recorded_messages_of_the_fixtures_and_plugin_tests(t *testing.T) {
	const rule = "react-hooks/preserve-manual-memoization"
	compared, matched := 0, 0
	for _, base := range recordedCaseFiles {
		data := loadRecordedCases(t, filepath.Join("testdata", base+".json"))
		for _, c := range data.Cases {
			for _, run := range c.Runs {
				if eslintRejects(run.Messages) || run.Error != nil {
					continue
				}
				var options []any
				if !isDefaultOptions(run.Options) {
					options, _ = decodeOrdered(t, string(run.Options)).([]any)
				}
				var want []string
				for _, m := range run.Messages {
					if m.RuleID != nil && *m.RuleID == rule {
						want = append(want, m.Message)
					}
				}
				compared++
				var have []string
				for _, m := range lintForTest(t, c.Code, c.Filename, c.Parser, []string{rule}, options) {
					if m.RuleID == rule {
						have = append(have, m.Message)
					}
				}
				if len(have) != len(want) {
					t.Errorf("%s: %d messages, recorded %d", c.Name, len(have), len(want))
					continue
				}
				for i := range have {
					if have[i] != want[i] && withoutMarkerLines(have[i]) != withoutMarkerLines(want[i]) {
						t.Errorf("%s: message %d differs at %s", c.Name, i, firstDifferentLine(have[i], want[i]))
						continue
					}
					matched++
				}
			}
		}
	}
	t.Logf("%d runs compared, %d messages equal", compared, matched)
	if matched == 0 {
		t.Error("no message compared")
	}
}

func TestValidatePreservedManualMemoization_compares_paths_by_property_optionality_and_ref_access(t *testing.T) {
	x := &Identifier{Id: 1}
	y := &Identifier{Id: 2}
	local := func(id *Identifier, path ...string) *ManualMemoDependency {
		dep := &ManualMemoDependency{Root: ManualMemoDependencyRoot{Kind: "NamedLocal", Value: &Place{Identifier: id}}, Path: DependencyPath{}}
		for _, p := range path {
			optional := strings.HasPrefix(p, "?")
			dep.Path = append(dep.Path, DependencyPathEntry{Property: MakeStringPropertyLiteral(strings.TrimPrefix(p, "?")), Optional: optional})
		}
		return dep
	}
	global := &ManualMemoDependency{Root: ManualMemoDependencyRoot{Kind: "Global", IdentifierName: "G"}}
	for _, test := range []struct {
		name             string
		inferred, source *ManualMemoDependency
		want             validatePreservedManualMemoizationCompareResult
	}{
		{"equal paths", local(x, "a", "b"), local(x, "a", "b"), validatePreservedManualMemoizationOk},
		{"a longer inferred path", local(x, "a", "b"), local(x, "a"), validatePreservedManualMemoizationOk},
		{"different roots", local(x, "a"), local(y, "a"), validatePreservedManualMemoizationRootDifference},
		{"a global and a local", global, local(x), validatePreservedManualMemoizationRootDifference},
		{"an optional inferred access", local(x, "?a"), local(x, "a"), validatePreservedManualMemoizationPathDifference},
		{"different properties", local(x, "a"), local(x, "b"), validatePreservedManualMemoizationPathDifference},
		{"a shorter inferred path", local(x, "a"), local(x, "a", "b"), validatePreservedManualMemoizationSubpath},
		{"a longer inferred path through current", local(x, "current", "a"), local(x, "current"), validatePreservedManualMemoizationRefAccessDifference},
		{"a shorter inferred path where the source reads current", local(x), local(x, "current"), validatePreservedManualMemoizationRefAccessDifference},
	} {
		if got := validatePreservedManualMemoizationCompareDeps(test.inferred, test.source); got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
}

func TestValidatePreservedManualMemoization_reports_a_dependency_that_reads_further_into_ref_current(t *testing.T) {
	code := `function useHook(props) {
	const value = useMemo(() => [props.ref.current.a], [props.ref.current]);
	return value;
}`
	options := map[string]any{"environment": map[string]any{"validateExhaustiveMemoizationDependencies": false}}
	messages := lintForTest(t, code, "/project/hook.js", "babel", []string{"react-hooks/preserve-manual-memoization"}, []any{options})
	if len(messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(messages))
	}
	if want := "The inferred dependency was `props.ref.current.a`, but the source dependencies were [props.ref.current]. Differences in ref.current access."; !strings.Contains(messages[0].Message, want) {
		t.Errorf("message %q does not contain %q", messages[0].Message, want)
	}
}

func TestValidatePreservedManualMemoization_skips_a_block_whose_dependency_list_is_invalid(t *testing.T) {
	code := `function Component(props) {
	const value = useMemo(() => [props.a], [props.b]);
	return <div>{value}</div>;
}`
	messages := lintForTest(t, code, "/project/component.js", "babel", []string{"react-hooks/preserve-manual-memoization", "react-hooks/memo-dependencies"}, nil)
	if len(messages) != 1 || messages[0].RuleID != "react-hooks/memo-dependencies" {
		t.Errorf("got %v, want only the memo-dependencies message", messages)
	}
}
