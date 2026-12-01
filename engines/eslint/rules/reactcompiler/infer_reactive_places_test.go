package reactcompiler

import (
	"regexp"
	"testing"
)

func TestInferReactivePlaces_marks_a_variable_assigned_under_a_reactive_condition_as_reactive(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  let x;\n  if (props.cond) {\n    x = 1;\n  } else {\n    x = 2;\n  }\n  return <div>{x}</div>;\n}\n")
	got := d["InferReactivePlaces"]
	if !regexp.MustCompile(`x\$\d+:TPrimitive\{reactive\}:TPrimitive: phi\(`).MatchString(got) {
		t.Errorf("the phi of x is not reactive:\n%s", got)
	}
}

func TestInferReactivePlaces_keeps_the_setter_of_use_state_non_reactive(t *testing.T) {
	d, _ := compileFunctionDumps(t, "import {useState} from 'react';\nfunction Component(props) {\n  const [value, setValue] = useState(props.a);\n  const onClick = () => setValue(1);\n  return <button onClick={onClick}>{value}</button>;\n}\n")
	got := d["InferReactivePlaces"]
	if regexp.MustCompile(`setValue\$\d+[^ ]*\{reactive\}`).MatchString(got) {
		t.Errorf("setValue is marked reactive:\n%s", got)
	}
	if !regexp.MustCompile(`value\$\d+[^ ]*\{reactive\}`).MatchString(got) {
		t.Errorf("value is not marked reactive:\n%s", got)
	}
}
