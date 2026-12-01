package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

// inlineIIFEReasons matches the reasons that InlineImmediatelyInvokedFunctionExpressions
// can raise: the pass itself raises none, and the helpers it calls raise
// those of promoteTemporary, markInstructionIds and mergeConsecutiveBlocks.
var inlineIIFEReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`Expected a temporary \(unnamed\) identifier`,
	`.*? already visited!`,
	`Expected predecessor .*? to exist`,
	`Found a block with a single predecessor but where a phi has multiple \(.*?\) operands`,
}, "|") + `)$`)

// iifeDumpOf compiles code and returns the dump of the first function after
// InlineImmediatelyInvokedFunctionExpressions.
func iifeDumpOf(t *testing.T, code string) string {
	t.Helper()
	got := compileForTest(code, "/project/test.js", nil)
	if got.parseError != nil || got.thrown != nil || len(got.functions) == 0 {
		t.Fatalf("parse error %v, thrown %v, %d functions", got.parseError, got.thrown, len(got.functions))
	}
	text := findTestPass(got.functions[0].passes, "InlineImmediatelyInvokedFunctionExpressions")
	if text == nil {
		t.Fatal("no dump")
	}
	return *text
}

func TestInlineImmediatelyInvokedFunctionExpressions_inlines_a_function_with_one_return_in_place(t *testing.T) {
	text := iifeDumpOf(t, "function Component(props) {\n  const x = (() => {\n    return [props.a];\n  })();\n  return <div>{x}</div>;\n}\n")
	if strings.Contains(text, "= Function ") || strings.Contains(text, "Label") {
		t.Errorf("expected the function to be inlined without a label:\n%s", text)
	}
}

func TestInlineImmediatelyInvokedFunctionExpressions_inlines_a_function_with_two_returns_in_a_label(t *testing.T) {
	text := iifeDumpOf(t, "function Component(props) {\n  const x = (() => {\n    if (props.a) {\n      return 1;\n    }\n    return 2;\n  })();\n  return <div>{x}</div>;\n}\n")
	if strings.Contains(text, "= Function ") || !strings.Contains(text, "Label") || !strings.Contains(text, "DeclareLocal Let") {
		t.Errorf("expected the function to be inlined in a label with a declared result:\n%s", text)
	}
}

func TestInlineImmediatelyInvokedFunctionExpressions_keeps_a_function_called_with_arguments(t *testing.T) {
	text := iifeDumpOf(t, "function Component(props) {\n  const x = ((a) => {\n    return [a];\n  })(props.a);\n  return <div>{x}</div>;\n}\n")
	if !strings.Contains(text, "= Function ") {
		t.Errorf("expected the function to stay:\n%s", text)
	}
}
