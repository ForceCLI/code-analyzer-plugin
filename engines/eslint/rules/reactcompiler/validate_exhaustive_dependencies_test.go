package reactcompiler

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// reactivePlacesAndExhaustiveDependenciesReasons match the reasons of the
// errors that InferReactivePlaces (with ControlDominators) and
// ValidateExhaustiveDependencies raise.
var reactivePlacesAndExhaustiveDependenciesReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("Unexpected unknown effect"),
	regexp.QuoteMeta("Unknown node"),
	regexp.QuoteMeta("Unexpected nested memo calls"),
	regexp.QuoteMeta("Found FinishMemoize without corresponding StartMemoize"),
	regexp.QuoteMeta("Expected dependencies to be named variables"),
	regexp.QuoteMeta("Unexpected function dependency"),
	regexp.QuoteMeta("Expected constant-folded dependency to be non-reactive"),
	`Found (?:missing|extra|missing/extra) memoization dependencies`,
	`Found (?:missing|extra|missing/extra) effect dependencies`,
	regexp.QuoteMeta("Expected manual dependencies to be named variables"),
	regexp.QuoteMeta("Expected an optional value for each optional test condition"),
	regexp.QuoteMeta("Unexpected terminal in optional"),
	regexp.QuoteMeta("Expected a matching number of conditional blocks and branch points"),
	`Unexpected error category: .*?`,
}, "|") + `)$`)

func compileReasonsWithOptions(t *testing.T, code, filename string, options any) []string {
	t.Helper()
	c := compileForTest(code, filename, options)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	var reasons []string
	for _, fn := range c.functions {
		for _, e := range fn.events {
			if ce, ok := e.(*CompileErrorEvent); ok {
				reasons = append(reasons, ce.Detail.Reason())
			}
		}
	}
	return reasons
}

func TestValidateExhaustiveDependencies_reports_a_missing_memoization_dependency(t *testing.T) {
	_, reasons := compileFunctionDumps(t, "import {useMemo} from 'react';\nfunction Component(props) {\n  const x = useMemo(() => props.a + props.b, [props.a]);\n  return <div>{x}</div>;\n}\n")
	if !slices.Contains(reasons, "Found missing memoization dependencies") {
		t.Errorf("reasons %q lack the missing dependency", reasons)
	}
}

func TestValidateExhaustiveDependencies_checks_effect_dependencies_only_when_the_option_is_not_off(t *testing.T) {
	code := "import {useEffect} from 'react';\nfunction Component(props) {\n  useEffect(() => {\n    log(props.a);\n  }, [props.b]);\n  return <div />;\n}\n"
	if reasons := compileReasonsWithOptions(t, code, "/project/test.js", nil); len(reasons) != 0 {
		t.Errorf("default options: reasons %q, want none", reasons)
	}
	for mode, want := range map[string]string{
		"all":          "Found missing/extra effect dependencies",
		"missing-only": "Found missing effect dependencies",
		"extra-only":   "Found extra effect dependencies",
	} {
		options := map[string]any{"environment": map[string]any{"validateExhaustiveEffectDependencies": mode}}
		if reasons := compileReasonsWithOptions(t, code, "/project/test.js", options); !slices.Equal(reasons, []string{want}) {
			t.Errorf("%s: reasons %q, want %q", mode, reasons, want)
		}
	}
}

func TestValidateExhaustiveDependencies_suggests_the_inferred_dependencies_where_the_location_has_offsets(t *testing.T) {
	code := "import {useCallback} from 'react';\nfunction Component(props: {a: number}) {\n  const f = useCallback(() => log(props.a), []);\n  return <div onClick={f} />;\n}\n"
	c := compileForTest(code, "/project/test.tsx", nil)
	var suggestions []CompilerSuggestion
	for _, fn := range c.functions {
		for _, e := range fn.events {
			if ce, ok := e.(*CompileErrorEvent); ok && ce.Detail.Category() == ErrorCategoryMemoDependencies {
				suggestions = append(suggestions, ce.Detail.Suggestions()...)
			}
		}
	}
	start := strings.Index(code, "[]")
	want := []CompilerSuggestion{{Op: CompilerSuggestionReplace, Range: [2]int{start, start + 2}, Description: "Update dependencies", Text: "[props.a]"}}
	if !slices.Equal(suggestions, want) {
		t.Errorf("suggestions %+v, want %+v", suggestions, want)
	}
}

func TestExhaustiveDepsV8Sort_makes_the_comparisons_of_v8(t *testing.T) {
	// The comparisons that Node.js 25's Array.prototype.sort makes for
	// these arrays.
	cases := []struct {
		items []int
		want  string
	}{
		{[]int{3, 0, 2, 4, 1}, "0:3 2:3 2:0 4:2 4:3 1:3 1:2 1:0"},
		{[]int{3, 2, 1, 0, 7, 6, 5, 4}, "2:3 1:2 0:1 7:0 7:2 7:3 6:2 6:7 6:3 5:3 5:7 5:6 4:3 4:6 4:5"},
	}
	for _, c := range cases {
		var calls []string
		items := slices.Clone(c.items)
		exhaustiveDepsV8Sort(items, func(a, b int) int {
			calls = append(calls, fmt.Sprintf("%d:%d", a, b))
			return a - b
		})
		if got := strings.Join(calls, " "); got != c.want {
			t.Errorf("%v: comparisons %s, want %s", c.items, got, c.want)
		}
		if !slices.IsSorted(items) {
			t.Errorf("%v: not sorted: %v", c.items, items)
		}
	}
}
