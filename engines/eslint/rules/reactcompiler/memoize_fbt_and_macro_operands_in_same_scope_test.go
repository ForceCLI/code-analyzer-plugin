package reactcompiler

import (
	"regexp"
	"testing"
)

func TestMemoizeFbtAndMacroOperandsInSameScope_puts_the_operands_of_an_fbt_call_in_the_scope_of_the_call(t *testing.T) {
	d, _ := compileFunctionDumps(t, "import fbt from 'fbt';\nfunction Component(props) {\n  const text = fbt('Hello ' + fbt.param('name', props.name), 'greeting');\n  return <div>{text}</div>;\n}\n")
	before, after := d["InferReactiveScopeVariables"], d["MemoizeFbtAndMacroOperandsInSameScope"]
	if !regexp.MustCompile(`\$\d+:TPrimitive = "greeting"`).MatchString(before) {
		t.Errorf("the description string already has a scope before the pass:\n%s", before)
	}
	// The call is in scope @1; its operands and the operands of the string
	// concatenation join that scope, whose range now starts at the load of
	// fbt.
	for _, want := range []string{
		`\$\d+_@1\[1:12\]:TFunction = LoadGlobal import fbt from 'fbt'`,
		`\$\d+_@1\[1:12\]:TPrimitive = "Hello "`,
		`\$\d+_@1\[1:12\]:TPrimitive = "greeting"`,
		`\$\d+_@1\[1:12\]:TPrimitive\{reactive\} = MethodCall`,
	} {
		if !regexp.MustCompile(want).MatchString(after) {
			t.Errorf("no match for %s:\n%s", want, after)
		}
	}
	// fbt.param is a shallow macro: the operands of its call keep their
	// own scopes.
	if !regexp.MustCompile(`\$\d+:TPrimitive = "name"`).MatchString(after) {
		t.Errorf("an operand of fbt.param joined the scope:\n%s", after)
	}
}

func TestMemoizeFbtAndMacroOperandsInSameScope_treats_a_custom_macro_as_transitive(t *testing.T) {
	c := compileForTest("function Component(props) {\n  const x = idx(props, 'a' + props.b);\n  return <div>{x}</div>;\n}\n", "/project/test.js", map[string]any{
		"environment": map[string]any{"customMacros": []any{"idx"}},
	})
	if c.parseError != nil || c.thrown != nil || len(c.functions) == 0 {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	got := findTestPass(c.functions[0].passes, "MemoizeFbtAndMacroOperandsInSameScope")
	if got == nil {
		t.Fatal("no MemoizeFbtAndMacroOperandsInSameScope dump")
	}
	if !regexp.MustCompile(`\$\d+_@\d+\[1:\d+\]:TPrimitive = "a"`).MatchString(*got) {
		t.Errorf("the string operand did not join the scope of the idx call:\n%s", *got)
	}
}
