package reactcompiler

import (
	"strings"
	"testing"
)

func TestPruneNonReactiveDependencies_removes_a_ref_and_the_values_built_only_from_it(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const ref = useRef(null);\n  const x = [ref];\n  return <div x={x} />;\n}\n")
	before, got := d["PruneNonEscapingScopes"], d["PruneNonReactiveDependencies"]
	if !strings.Contains(before, "dependencies=[ref$") || !strings.Contains(before, "dependencies=[x$") {
		t.Fatalf("no dependencies on the ref and the array before the pass:\n%s", before)
	}
	if strings.Contains(got, "dependencies=[ref$") || strings.Contains(got, "dependencies=[x$") {
		t.Errorf("non-reactive dependencies remain:\n%s", got)
	}
}

func TestPruneNonReactiveDependencies_keeps_a_dependency_on_props(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const x = [props.a];\n  return <div x={x} />;\n}\n")
	got := d["PruneNonReactiveDependencies"]
	if !strings.Contains(got, "dependencies=[props$") || !strings.Contains(got, "dependencies=[x$") {
		t.Errorf("a reactive dependency was removed:\n%s", got)
	}
}
