package linter

import (
	"slices"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

// eslintEnvWarnings verifies text and returns the process warnings it
// emits, as "type: message".
func eslintEnvWarnings(t *testing.T, text string, config *Config, options VerifyOptions) []string {
	t.Helper()
	var got []string
	options.Filename = "/w/a.js"
	options.EmitWarning = func(message, warningType string) { got = append(got, warningType+": "+message) }
	if _, err := (&Linter{}).Verify(text, config, options); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestVerify_emits_an_ESLintEnvWarning_for_each_eslint_env_comment(t *testing.T) {
	config := &Config{LanguageOptions: LanguageOptions{EcmaVersion: 2026, SourceType: "module", Parser: estree.Options{SourceType: "module"}}}
	// A line comment is not a directive of this kind, as in ESLint.
	text := "/* eslint-env node */\nconst a = 1;\n// eslint-env browser\n/* eslint-env es6, browser */\nexport { a };\n"
	got := eslintEnvWarnings(t, text, config, VerifyOptions{})
	want := []string{
		"ESLintEnvWarning: /* eslint-env */ comments are no longer recognized when linting with flat config and will be reported as errors as of v10.0.0. Replace them with /* global */ comments or define globals in your config file. See https://eslint.org/docs/latest/use/configure/migration-guide#eslint-env-configuration-comments for details. Found in /w/a.js at line 1.",
		"ESLintEnvWarning: /* eslint-env */ comments are no longer recognized when linting with flat config and will be reported as errors as of v10.0.0. Replace them with /* global */ comments or define globals in your config file. See https://eslint.org/docs/latest/use/configure/migration-guide#eslint-env-configuration-comments for details. Found in /w/a.js at line 4.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("warnings\n%q\nwant\n%q", got, want)
	}
}

func TestVerify_emits_no_ESLintEnvWarning_when_inline_configuration_is_off_or_warned(t *testing.T) {
	text := "/* eslint-env node */\nexport const a = 1;\n"
	config := &Config{LanguageOptions: LanguageOptions{EcmaVersion: 2026, SourceType: "module", Parser: estree.Options{SourceType: "module"}}}
	if got := eslintEnvWarnings(t, text, config, VerifyOptions{DisallowInlineConfig: true}); len(got) != 0 {
		t.Errorf("allowInlineConfig false: %q", got)
	}
	config.NoInlineConfig = true
	if got := eslintEnvWarnings(t, text, config, VerifyOptions{}); len(got) != 0 {
		t.Errorf("noInlineConfig: %q", got)
	}
}

func TestVerify_emits_no_ESLintEnvWarning_for_css(t *testing.T) {
	config := &Config{LanguageOptions: LanguageOptions{Language: LanguageCSS}}
	if got := eslintEnvWarnings(t, "/* eslint-env node */\na { color: red; }\n", config, VerifyOptions{}); len(got) != 0 {
		t.Errorf("css: %q", got)
	}
}
