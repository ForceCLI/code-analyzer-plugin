package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

// memoValidationReasons matches the reasons of the errors that
// ValidateContextVariableLValues, ValidateUseMemo and DropManualMemoization
// record or throw, except the VoidUseMemo errors that ValidateUseMemo logs
// without a function location (voidUseMemoLoggedReasons).
var memoValidationReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`ValidateContextVariableLValues: unhandled instruction variant`,
	`Support destructuring of context variables`,
	`Expected all references to a variable to be consistently local or context references`,
	`useMemo\(\) callbacks may not accept parameters`,
	`useMemo\(\) callbacks may not be async or generator functions`,
	`useMemo\(\) callbacks may not reassign variables declared outside of the callback`,
	`Expected a callback function to be passed to .*?`,
	`Expected the dependency list for .*? to be an array literal`,
	"Expected the dependency list to be an array of simple expressions \\(e\\.g\\. `x`, `x\\.y\\.z`, `x\\?\\.y\\?\\.z`\\)",
	`Expected the first argument to be an inline function expression`,
	`Unexpected terminal in optional`,
}, "|") + `)$`)

// voidUseMemoLoggedReasons matches the reasons of the errors that ValidateUseMemo
// logs with a null function location.
var voidUseMemoLoggedReasons = regexp.MustCompile(`^(?:useMemo\(\) callbacks must return a value|useMemo\(\) result is unused)$`)

// firstFunctionPassText returns the dump of the first function of a compilation
// after the pass with the name.
func firstFunctionPassText(t *testing.T, c *testCompilation, name string) string {
	t.Helper()
	if c.parseError != nil || c.thrown != nil || len(c.functions) == 0 {
		t.Fatalf("parse error %v, thrown %v, %d functions", c.parseError, c.thrown, len(c.functions))
	}
	text := findTestPass(c.functions[0].passes, name)
	if text == nil {
		t.Fatalf("no %s dump", name)
	}
	return *text
}

func TestDropManualMemoization_replaces_use_memo_with_a_call_of_its_callback_between_memo_markers(t *testing.T) {
	c := compileForTest(strings.Join([]string{
		"import {useMemo} from 'react';",
		"function Component(props) {",
		"  const x = useMemo(() => props.a, [props.a]);",
		"  return x;",
		"}",
	}, "\n"), "/project/test.js", nil)
	text := firstFunctionPassText(t, c, "DropManualMemoization")
	var kinds []string
	for _, line := range strings.Split(text, "\n") {
		for _, kind := range []string{"LoadGlobal", "StartMemoize", "FinishMemoize", "Call ", "Array "} {
			if strings.Contains(line, " = "+kind) {
				kinds = append(kinds, strings.TrimSpace(kind))
			}
		}
	}
	if got, want := strings.Join(kinds, " "), "LoadGlobal StartMemoize Array Call FinishMemoize"; got != want {
		t.Errorf("instructions %s, want %s in:\n%s", got, want, text)
	}
	if !regexp.MustCompile(`= Call <unknown> \$\d+\(\)`).MatchString(text) {
		t.Errorf("useMemo call not replaced by a call without arguments:\n%s", text)
	}
}

func TestValidateUseMemo_records_an_error_for_a_callback_with_parameters(t *testing.T) {
	c := compileForTest(strings.Join([]string{
		"import {useMemo} from 'react';",
		"function Component(props) {",
		"  const x = useMemo((a) => a, []);",
		"  return x;",
		"}",
	}, "\n"), "/project/test.js", nil)
	var reasons []string
	for _, fn := range c.functions {
		for _, e := range fn.events {
			if ce, ok := e.(*CompileErrorEvent); ok {
				reasons = append(reasons, ce.Detail.Reason())
			}
		}
	}
	if want := []string{"useMemo() callbacks may not accept parameters"}; strings.Join(reasons, "|") != strings.Join(want, "|") {
		t.Errorf("errors %q, want %q", reasons, want)
	}
}
