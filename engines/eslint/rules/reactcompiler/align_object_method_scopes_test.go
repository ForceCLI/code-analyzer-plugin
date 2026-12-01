package reactcompiler

import (
	"regexp"
	"testing"
)

func TestAlignObjectMethodScopes_gives_an_object_method_the_scope_of_its_object(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const o = {m() { return props.a; }};\n  return <div>{o}</div>;\n}\n")
	method := regexp.MustCompile(`\$\d+(_@\d+)[^ ]* = ObjectMethod`)
	object := regexp.MustCompile(`\$\d+(_@\d+)[^ ]* = Object \{`)
	before := d["AlignMethodCallScopes"]
	if m, o := method.FindStringSubmatch(before), object.FindStringSubmatch(before); m == nil || o == nil || m[1] == o[1] {
		t.Fatalf("the method and the object do not have different scopes before the pass:\n%s", before)
	}
	got := d["AlignObjectMethodScopes"]
	m, o := method.FindStringSubmatch(got), object.FindStringSubmatch(got)
	if m == nil || o == nil || m[1] != o[1] {
		t.Errorf("the method and the object do not share a scope:\n%s", got)
	}
}
