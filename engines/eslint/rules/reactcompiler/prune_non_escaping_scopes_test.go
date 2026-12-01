package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

var pruneNonEscapingScopesScopeLine = regexp.MustCompile(`(?m)^ *scope @\d+ `)

func TestPruneNonEscapingScopes_removes_the_scope_of_an_unused_memoized_value_and_marks_its_memoization_pruned(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component() {\n  useMemo(() => {\n    return [];\n  }, []);\n  return <div />;\n}\n")
	before, got := d["PruneUnusedLabels"], d["PruneNonEscapingScopes"]
	if n, m := len(pruneNonEscapingScopesScopeLine.FindAllString(before, -1)), len(pruneNonEscapingScopesScopeLine.FindAllString(got, -1)); m != n-1 {
		t.Errorf("%d scopes before the pass and %d after, want one fewer:\n%s", n, m, got)
	}
	if strings.Contains(before, " pruned") || !regexp.MustCompile(`FinishMemoize decl=.* pruned`).MatchString(got) {
		t.Errorf("the FinishMemoize of the unused value is not marked pruned:\n%s", got)
	}
}

func TestPruneNonEscapingScopes_keeps_the_scope_of_a_returned_value(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function useFoo(props) {\n  const [s] = useState(0);\n  const x = [props.a, s];\n  return x;\n}\n")
	got := d["PruneNonEscapingScopes"]
	if !regexp.MustCompile(`(?m)^ *scope @\d+ .*declarations=\[\$\d+_@\d+\]`).MatchString(got) {
		t.Errorf("the scope of the returned array was removed:\n%s", got)
	}
}
