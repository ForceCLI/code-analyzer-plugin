package eslint

import (
	"errors"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler"
)

// The engine error names the JavaScript error type a rule threw, as the
// exception ESLint rethrows does.
func TestRuleErrorMessage_names_the_javascript_error_type(t *testing.T) {
	var options jsvalue.Object
	options.Set("target", "20")
	_, compilerErr := reactcompiler.ParsePluginOptions(reactcompiler.MergeRuleOptions(options))
	if compilerErr == nil {
		t.Fatal("an invalid target gives no error")
	}
	cases := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "TypeError",
			err:  &linter.RuleError{Message: "Cannot read properties of undefined", Cause: linter.TypeError("Cannot read properties of undefined")},
			want: "  | TypeError: Cannot read properties of undefined",
		},
		{
			name: "RangeError",
			err:  &linter.RuleError{Message: "Maximum call stack size exceeded", Cause: linter.RangeError("Maximum call stack size exceeded")},
			want: "  | RangeError: Maximum call stack size exceeded",
		},
		{
			name: "SyntaxError",
			err:  &linter.RuleError{Message: "Invalid regular expression: /(/u: missing )", Cause: linter.SyntaxError("Invalid regular expression: /(/u: missing )")},
			want: "  | SyntaxError: Invalid regular expression: /(/u: missing )",
		},
		{
			// The rules throw the React Compiler's error for invalid
			// options from their create function; ESLint's additions to
			// its message do not change it.
			name: "ReactCompilerError",
			err:  &linter.RuleError{Message: compilerErr.Error(), Cause: compilerErr},
			want: `  | ReactCompilerError: Error: Not a valid target. Validation error: Invalid input: expected "17" or Invalid input: expected "18" or Invalid input: expected "19" or Invalid input: expected object, received string.`,
		},
		{
			name: "other rule error",
			err:  &linter.RuleError{Message: "boom", Cause: "boom"},
			want: "  | Error: boom",
		},
		{
			name: "not a rule error",
			err:  errors.New("boom"),
			want: "  | Error: boom",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ruleErrorMessage(c.err)
			if !strings.HasPrefix(got, "The eslint engine encountered an unexpected error thrown from 'ESLint.lintFiles':\n") || !strings.HasSuffix(got, "\n"+c.want) {
				t.Errorf("got %q, want it to end with %q", got, c.want)
			}
		})
	}
}
