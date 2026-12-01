package reactcompiler

import (
	"regexp"
	"testing"
)

func TestPruneUnusedScopes_prunes_a_scope_without_declarations_and_keeps_one_with_its_own(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  label: {\n    if (props.a) {\n      break label;\n    }\n    props.f();\n  }\n  return <div />;\n}\n")
	before, got := d["PruneNonReactiveDependencies"], d["PruneUnusedScopes"]
	empty := regexp.MustCompile(`(?m)^ *scope @0 .*declarations=\[\] reassignments=\[\] \{$`)
	if !empty.MatchString(before) {
		t.Fatalf("no scope without declarations before the pass:\n%s", before)
	}
	if !regexp.MustCompile(`(?m)^ *<pruned> scope @0 `).MatchString(got) {
		t.Errorf("the scope without declarations is not pruned:\n%s", got)
	}
	if !regexp.MustCompile(`(?m)^  scope @1 .*declarations=\[\$\d+_@1\]`).MatchString(got) {
		t.Errorf("the scope of the JSX element is not kept:\n%s", got)
	}
}
