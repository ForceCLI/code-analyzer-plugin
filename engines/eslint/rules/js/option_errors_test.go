package js_test

import (
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_with_invalid_option_patterns_stop_the_run checks that an
// invalid regular expression in a rule's options stops the run as
// new RegExp() does in ESLint 9.39.5: when the rule is created, or, for
// rules that compile the pattern while checking code, when it checks a
// name or import that the pattern applies to. The expected messages were
// recorded from ESLint; the text after the pattern is V8's reason, which
// the port gives in its own words, so only the part up to the flags is
// compared.
func TestRules_with_invalid_option_patterns_stop_the_run(t *testing.T) {
	cases := []struct {
		rule    string
		options []any
		code    string
		// want is the start of the error ESLint throws, or "" when ESLint
		// does not throw.
		want string
	}{
		{"capitalized-comments", []any{"always", map[string]any{"ignorePattern": "("}}, "// a", `Error while loading rule 'capitalized-comments': Invalid regular expression: /^\s*(?:()/u:`},
		{"dot-notation", []any{map[string]any{"allowPattern": "("}}, "a.b", "Error while loading rule 'dot-notation': Invalid regular expression: /(/u:"},
		{"no-inline-comments", []any{map[string]any{"ignorePattern": "("}}, "a", "Error while loading rule 'no-inline-comments': Invalid regular expression: /(/u:"},
		{"new-cap", []any{map[string]any{"capIsNewExceptionPattern": "("}}, "a", "Error while loading rule 'new-cap': Invalid regular expression: /(/u:"},
		{"new-cap", []any{map[string]any{"newIsCapExceptionPattern": "("}}, "a", "Error while loading rule 'new-cap': Invalid regular expression: /(/u:"},
		{"no-restricted-imports", []any{map[string]any{"patterns": []any{map[string]any{"regex": "("}}}}, "a", "Error while loading rule 'no-restricted-imports': Invalid regular expression: /(/iu:"},
		{"no-restricted-imports", []any{map[string]any{"patterns": []any{map[string]any{"group": []any{"x"}, "importNamePattern": "("}}}}, `import {a} from "y"`, ""},
		{"no-restricted-imports", []any{map[string]any{"patterns": []any{map[string]any{"group": []any{"x"}, "importNamePattern": "("}}}}, `import {a} from "x"`, "Invalid regular expression: /(/u:"},
		{"object-shorthand", []any{"always", map[string]any{"ignoreConstructors": false, "methodsIgnorePattern": "("}}, "a", "Error while loading rule 'object-shorthand': Invalid regular expression: /(/u:"},
		{"default-case", []any{map[string]any{"commentPattern": "("}}, "a", "Error while loading rule 'default-case': Invalid regular expression: /(/u:"},
		{"no-fallthrough", []any{map[string]any{"commentPattern": "("}}, "a", "Error while loading rule 'no-fallthrough': Invalid regular expression: /(/u:"},
		{"no-unused-vars", []any{map[string]any{"varsIgnorePattern": "("}}, "a", "Error while loading rule 'no-unused-vars': Invalid regular expression: /(/u:"},
		{"id-match", []any{"("}, "var a", "Error while loading rule 'id-match': Invalid regular expression: /(/u:"},
		{"camelcase", []any{map[string]any{"allow": []any{"("}}}, "var a_b", "Invalid regular expression: /(/u:"},
		{"camelcase", []any{map[string]any{"allow": []any{"("}}}, "", ""},
		{"no-restricted-exports", []any{map[string]any{"restrictedNamedExportsPattern": "("}}, "export default 1", ""},
		{"no-restricted-exports", []any{map[string]any{"restrictedNamedExportsPattern": "("}}, "export const a = 1", "Invalid regular expression: /(/u:"},
	}
	for _, c := range cases {
		_, err := ruletest.Verify(t, c.rule, ruletest.Case{Code: c.code, Options: c.options, SourceType: "module", EcmaVersion: "latest"})
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %v on %q: got error %v, ESLint does not throw", c.rule, c.options, c.code, err)
		case c.want != "" && (err == nil || !strings.HasPrefix(err.Error(), c.want)):
			t.Errorf("%s %v on %q: got error %v, want %q...", c.rule, c.options, c.code, err, c.want)
		}
	}
}
