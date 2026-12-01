package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

func TestDeadCodeElimination_removes_unused_values_and_turns_an_overwritten_initializer_into_a_declaration(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const unused = [props.a];\n  let x = props.b;\n  x = props.c;\n  return <div>{x}</div>;\n}\n")
	before, after := d["InferMutationAliasingEffects"], d["DeadCodeElimination"]
	if !strings.Contains(before, "unused$") || strings.Contains(after, "unused$") {
		t.Errorf("unused was not removed:\n%s", after)
	}
	if !strings.Contains(after, "DeclareLocal Let") {
		t.Errorf("the overwritten initializer of x is not a DeclareLocal:\n%s", after)
	}
}

func TestDeadCodeElimination_keeps_used_destructured_items_and_replaces_earlier_unused_ones_with_holes(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const [a, b, c] = props.list;\n  return <div>{b}</div>;\n}\n")
	if !regexp.MustCompile(`Destructure Const \[ <hole>, <unknown> b\$\d+ \] =`).MatchString(d["DeadCodeElimination"]) {
		t.Errorf("the pattern is not [ <hole>, b ]:\n%s", d["DeadCodeElimination"])
	}
}
