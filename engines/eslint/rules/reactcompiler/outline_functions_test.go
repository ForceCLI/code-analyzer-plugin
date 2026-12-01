package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

func TestOutlineFunctions_outlines_an_anonymous_function_without_context_and_keeps_one_that_captures(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const onClick = () => console.log('x');\n  const f = () => props.a;\n  return <div onClick={onClick} f={f} />;\n}\n")
	got := d["OutlineFunctions"]
	if !regexp.MustCompile(`\[1\] mutate\? \$\d+_@\d+:.* = LoadGlobal\(global\) _temp\n`).MatchString(got) {
		t.Errorf("the function without context is not loaded as the global _temp:\n%s", got)
	}
	if !strings.Contains(got, "\nfunction _temp:\n") {
		t.Errorf("the outlined function is not printed:\n%s", got)
	}
	if !regexp.MustCompile(`= Function  @context\[read props\$`).MatchString(got) {
		t.Errorf("the function that captures props was outlined:\n%s", got)
	}
}

func TestOutlineFunctions_gives_each_outlined_function_a_new_unique_name(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const a = () => 1;\n  const b = () => 2;\n  return <div a={a} b={b} />;\n}\n")
	got := d["OutlineFunctions"]
	for _, name := range []string{"_temp", "_temp2"} {
		if !strings.Contains(got, "LoadGlobal(global) "+name+"\n") || !strings.Contains(got, "\nfunction "+name+":\n") {
			t.Errorf("%s is not outlined:\n%s", name, got)
		}
	}
}
