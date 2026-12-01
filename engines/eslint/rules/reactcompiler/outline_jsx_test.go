package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

// outliningReasons match the reasons of the CompileErrors that OutlineJSX
// and NameAnonymousFunctions raise themselves: none. OutlineJsx.ts throws
// with the invariant npm package, whose plain Errors become PipelineErrors,
// and the CompilerError invariants of PromoteTemporary and
// MakeIdentifierName that it can reach are lowering reasons already.
var outliningReasons = regexp.MustCompile(`^\b$`)

// outliningPassText compiles code with the given environment options and
// returns the text of the named dump of the first compiled function.
func outliningPassText(t *testing.T, code, pass string, environment map[string]any) string {
	t.Helper()
	c := compileForTest(code, "/project/test.js", map[string]any{"environment": environment})
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	if len(c.functions) == 0 {
		t.Fatal("no function was compiled")
	}
	for _, e := range c.functions[0].events {
		if pe, ok := e.(*PipelineErrorEvent); ok {
			t.Fatalf("pipeline error: %s", pe.Data)
		}
	}
	text := findTestPass(c.functions[0].passes, pass)
	if text == nil {
		t.Fatalf("no %s dump", pass)
	}
	return *text
}

func TestOutlineJSX_moves_the_nested_elements_of_a_callback_into_an_outlined_component(t *testing.T) {
	text := outliningPassText(t, `function Component({arr}) {
  const x = useX();
  return arr.map(i => <Bar key={i.id}><Baz x={i.y} /></Bar>);
}
`, "OutlineFunctions", map[string]any{"enableJsxOutlining": true})
	for _, want := range []string{
		"= LoadGlobal(module) _temp\n",
		"= JSX <<unknown> #T",
		"function _temp:\n",
		`= Destructure Let { "x": <unknown> x$`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the dump does not contain %q:\n%s", want, text)
		}
	}
	// The outlined component does not read the key prop, so its
	// destructuring has only x.
	if strings.Contains(text, `"key":`) {
		t.Errorf("the outlined component reads the key prop:\n%s", text)
	}
}

func TestOutlineJSX_rewrites_elements_in_a_block_after_the_first_by_instruction_id(t *testing.T) {
	text := outliningPassText(t, `function Component({arr}) {
  const x = useX();
  return arr.map(i => {
    if (i.x) {
      foo();
    }
    return <Bar><Baz x={i.y} /></Bar>;
  });
}
`, "OutlineFunctions", map[string]any{"enableJsxOutlining": true})
	callback := text[strings.Index(text, "function _temp2:"):]
	if !strings.Contains(callback, "LoadGlobal(module) _temp\n") || strings.Contains(callback, "LoadGlobal(global) Bar") {
		t.Errorf("the elements of the callback's last block were not replaced:\n%s", callback)
	}
}

func TestOutlineJSX_leaves_the_elements_of_a_component_and_those_with_a_spread_attribute(t *testing.T) {
	for _, code := range []string{
		"function Component(props) {\n  const x = useX();\n  return <Bar><Baz x={x} /></Bar>;\n}\n",
		"function Component({arr}) {\n  const x = useX();\n  return arr.map(i => <Bar {...i}><Baz x={i.y} /></Bar>);\n}\n",
	} {
		text := outliningPassText(t, code, "OutlineFunctions", map[string]any{"enableJsxOutlining": true})
		if strings.Contains(text, "LoadGlobal(module)") {
			t.Errorf("%s: JSX was outlined:\n%s", code, text)
		}
	}
}
