package reactcompiler

import (
	"regexp"
	"testing"
)

var methodCallScopes = regexp.MustCompile(`\$\d+((?:_@\d+)?)[^ =]* = MethodCall read \$\d+[^ ]*\.read \$\d+((?:_@\d+)?)`)

func TestAlignMethodCallScopes_gives_the_property_of_a_method_call_the_scope_of_the_call(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const x = props.items.map(i => i * 2);\n  return <div>{x}</div>;\n}\n")
	got := d["AlignMethodCallScopes"]
	calls := methodCallScopes.FindAllStringSubmatch(got, -1)
	if len(calls) != 1 || calls[0][1] == "" || calls[0][1] != calls[0][2] {
		t.Errorf("the call and its property do not share a scope: %q\n%s", calls, got)
	}
}

func TestAlignMethodCallScopes_removes_the_scope_of_the_property_of_a_call_without_one(t *testing.T) {
	d, _ := compileFunctionDumps(t, "import {useMemo} from 'react';\nfunction Component(props) {\n  const outerHandlers = useMemo(() => {\n    let handlers = {value: props.value};\n    switch (props.test) {\n      case true: {\n        console.log(handlers.value);\n        break;\n      }\n      default: {\n      }\n    }\n    return handlers;\n  });\n  return outerHandlers;\n}\n")
	before := methodCallScopes.FindAllStringSubmatch(d["OutlineFunctions"], -1)
	if len(before) != 1 || before[0][1] != "" || before[0][2] == "" {
		t.Fatalf("before the pass, the call has no scope and its property has one: %q\n%s", before, d["OutlineFunctions"])
	}
	got := d["AlignMethodCallScopes"]
	if calls := methodCallScopes.FindAllStringSubmatch(got, -1); len(calls) != 1 || calls[0][2] != "" {
		t.Errorf("the property of the call keeps a scope: %q\n%s", calls, got)
	}
}
