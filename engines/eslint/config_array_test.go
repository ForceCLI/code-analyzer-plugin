package eslint

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// userConfigFrom writes a configuration file to a temporary folder and
// converts it.
func userConfigFrom(t *testing.T, name, source string) (*userFlatConfig, string) {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	user, err := loadUserFlatConfig(file)
	if err != nil {
		t.Fatalf("loadUserFlatConfig: %v", err)
	}
	return user, dir
}

func TestShouldIgnorePath_unignores_with_negated_patterns(t *testing.T) {
	ignores := [][]string{{"dist/", "build/**", "!build/keep.js", "logs/**/*", "!logs/keep.js", "**/*.min.js"}}
	for _, c := range []struct {
		path string
		want bool
	}{
		{"dist/", true},
		{"dist/a.js", false},
		{"build/", true},
		{"build/keep.js", false},
		{"logs/", false},
		{"logs/other.js", true},
		{"logs/keep.js", false},
		{"src/a.min.js", true},
		{"src/a.js", false},
	} {
		if got := shouldIgnorePath(ignores, c.path); got != c.want {
			t.Errorf("shouldIgnorePath(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestConfigArray_status_applies_global_ignores_to_folders_and_files(t *testing.T) {
	user, dir := userConfigFrom(t, "eslint.config.mjs",
		"export default [{ ignores: ['dist/', 'build/**', '!build/keep.js', 'logs/**/*', '!logs/keep.js', '**/*.min.js'] }];")
	a := newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
	for _, c := range []struct {
		file string
		want configStatus
	}{
		{"src/a.js", statusMatched},
		{"dist/a.js", statusIgnored},
		{"build/keep.js", statusIgnored},
		{"logs/keep.js", statusMatched},
		{"logs/other.js", statusIgnored},
		{"src/a.min.js", statusIgnored},
		{"node_modules/x/a.js", statusIgnored},
		{".git/a.js", statusIgnored},
		{"src/a.other", statusUnconfigured},
		{"../a.js", statusExternal},
	} {
		if got := a.status(filepath.Join(dir, filepath.FromSlash(c.file))); got != c.want {
			t.Errorf("status(%s) = %v, want %v", c.file, got, c.want)
		}
	}
}

func TestConfigArray_a_universal_files_pattern_does_not_configure_a_file(t *testing.T) {
	user, dir := userConfigFrom(t, "eslint.config.mjs",
		"export default [{ files: ['src/**'], rules: { 'no-debugger': 'off' } }, { files: ['**/*.other'], rules: { eqeqeq: 'error' } }];")
	config := DefaultConfig()
	config.FileExtensions.Other = []string{".other", ".txt"}
	a := newConfigArray(dir, createBaseConfigArray(config), user)
	if got := a.status(filepath.Join(dir, "src", "a.txt")); got != statusUnconfigured {
		t.Errorf("a.txt: %v", got)
	}
	fc, status, err := a.configFor(filepath.Join(dir, "src", "a.other"))
	if err != nil || status != statusMatched {
		t.Fatalf("a.other: %v %v", status, err)
	}
	if got := fc.rules["no-debugger"].Severity; got != 0 {
		t.Errorf("no-debugger severity %d", got)
	}
	if got := fc.rules["eqeqeq"].Severity; got != 2 {
		t.Errorf("eqeqeq severity %d", got)
	}
	fc, _, _ = a.configFor(filepath.Join(dir, "src", "a.js"))
	if got := fc.rules["no-debugger"].Severity; got != 0 {
		t.Errorf("a.js no-debugger severity %d", got)
	}
}

func TestConfigArray_merges_rule_severities_and_options_as_eslint_does(t *testing.T) {
	user, dir := userConfigFrom(t, "eslint.config.cjs", `module.exports = [
	{ rules: { eqeqeq: 'warn', 'no-console': ['error', { allow: ['warn'] }], 'max-depth': [1, { max: 3 }], 'no-debugger': 0 } },
	{ files: ['**/*.js'], rules: { 'no-console': 'off', 'max-depth': ['error'], curly: ['error', 'multi'] } },
];`)
	a := newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
	fc, _, err := a.configFor(filepath.Join(dir, "a.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rule     string
		severity int
		options  string
		fromUser bool
	}{
		// The LWC configuration gives eqeqeq the option "smart".
		{"eqeqeq", 1, `"smart"`, false},
		{"no-console", 0, `{"allow":["warn"]}`, true},
		{"max-depth", 2, `{"max":3}`, true},
		{"no-debugger", 0, "", false},
		{"curly", 2, `"multi"`, true},
	} {
		entry := fc.rules[c.rule]
		options := ""
		for _, raw := range entry.Options {
			options += string(raw)
		}
		if entry.Severity != c.severity || options != c.options || entry.fromUser != c.fromUser {
			t.Errorf("%s = %d %s %v, want %d %s %v", c.rule, entry.Severity, options, entry.fromUser, c.severity, c.options, c.fromUser)
		}
	}
	if !slices.Equal(fc.ruleOrder, []string{"eqeqeq", "no-console", "max-depth", "no-debugger", "curly"}) {
		t.Errorf("rule order %v", fc.ruleOrder)
	}
}

func TestConfigArray_reports_the_errors_eslint_throws(t *testing.T) {
	for _, c := range []struct {
		name, source, file, want string
	}{
		{"a non-object", "module.exports = 'oops';", "a.js", "TypeError: Config (unnamed): Unexpected non-object config at user-defined index 0."},
		{"null", "module.exports = [{}, null];", "a.js", "TypeError: Config (unnamed): Unexpected null config at user-defined index 1."},
		{"a nested array", "module.exports = [[{}]];", "a.js", "TypeError: Unexpected array."},
		{"empty files", "module.exports = [{ name: 'x', files: [] }];", "a.js", `TypeError: Config "x": Key "files": Expected value to be a non-empty array at user-defined index 0.`},
		{"ignores that are not an array", "module.exports = [{ ignores: 'dist' }];", "a.js", `TypeError: Config (unnamed): Key "ignores": Expected value to be an array at user-defined index 0.`},
		{"an unknown key", "module.exports = [{ foo: 1 }];", "a.js", `ConfigError: Config (unnamed): Unexpected key "foo" found.`},
		{"an eslintrc key", "module.exports = [{ env: {} }];", "a.js", `ConfigError: Config (unnamed): Key "env": This appears to be in eslintrc format rather than flat config format.`},
		{"an invalid severity", "module.exports = [{ name: 'my rules', rules: { eqeqeq: 'Error' } }];", "a.js", `ConfigError: Config "my rules": Key "rules": Key "eqeqeq": Expected severity of "off", 0, "warn", 1, "error", or 2.`},
		{"an unknown core rule", "module.exports = [{ rules: { 'no-conditional-expect': 'error' } }];", "a.js",
			`TypeError: Key "rules": Key "no-conditional-expect": Could not find "no-conditional-expect" in plugin "@". Did you mean "jest/no-conditional-expect"?`},
		{"a removed core rule", "module.exports = [{ rules: { 'no-comma-dangle': 'error' } }];", "a.js",
			`TypeError: Key "rules": Key "no-comma-dangle": Rule "no-comma-dangle" was removed and replaced by "comma-dangle".`},
		{"a plugin that does not apply to the file", "module.exports = [{ rules: { '@lwc/lwc/no-api-reassignments': 'error' } }];", "a.css",
			`TypeError: Key "rules": Key "@lwc/lwc/no-api-reassignments": Could not find plugin "@lwc/lwc" in configuration.`},
		{"invalid globals for a JavaScript file", "module.exports = [{ languageOptions: { globals: { ' x': 'readonly' } } }];", "a.js",
			`TypeError: Key "languageOptions": Key "globals": Global " x" has leading or trailing whitespace.`},
		{"an invalid global value", "module.exports = [{ languageOptions: { globals: { x: 'read' } } }];", "a.js",
			`TypeError: Key "languageOptions": Key "globals": Key "x": Expected "readonly", "writable", or "off".`},
		{"an unknown language option", "module.exports = [{ languageOptions: { foo: 1 } }];", "a.js", `TypeError: Key "languageOptions": Unexpected key "foo" found.`},
		{"invalid linterOptions", "module.exports = [{ linterOptions: { noInlineConfig: 'yes' } }];", "a.js",
			`ConfigError: Config (unnamed): Key "linterOptions": Key "noInlineConfig": Expected a Boolean.`},
		{"plugins as an array", "module.exports = [{ plugins: ['react'] }];", "a.js",
			`ConfigError: Config (unnamed): Key "plugins": This appears to be in eslintrc format (array of strings) rather than flat config format (object).`},
	} {
		t.Run(c.name, func(t *testing.T) {
			user, dir := userConfigFrom(t, "eslint.config.cjs", c.source)
			engine := NewEngine(DefaultConfig())
			a := engine.newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
			_, _, err := a.configFor(filepath.Join(dir, c.file))
			if err == nil || err.Error() != c.want {
				t.Errorf("err = %v\nwant %s", err, c.want)
			}
		})
	}
}

func TestConfigArray_does_not_validate_what_does_not_apply(t *testing.T) {
	for _, c := range []struct {
		name, source, file string
	}{
		{"a rule that is off", "module.exports = [{ rules: { 'no-conditional-expect': 'off', 'jest/x': ['off', 1] } }];", "a.js"},
		{"a deprecated core rule without options", "module.exports = [{ rules: { semi: 'error' } }];", "a.js"},
		{"an object for other files", "module.exports = [{ files: ['**/*.ts'], foo: 1 }];", "a.js"},
		{"globals of a CSS file", "module.exports = [{ languageOptions: { globals: 'x', foo: 1 } }];", "a.css"},
		{"globals set to undefined", "module.exports = [{ languageOptions: { globals: undefined } }];", "a.js"},
	} {
		t.Run(c.name, func(t *testing.T) {
			user, dir := userConfigFrom(t, "eslint.config.cjs", c.source)
			engine := NewEngine(DefaultConfig())
			a := engine.newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
			if _, _, err := a.configFor(filepath.Join(dir, c.file)); err != nil {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestConfigArray_checks_rules_outside_the_base_configurations_like_ESLint(t *testing.T) {
	for _, c := range []struct {
		name, source, want string
	}{
		{"a plugin rule the base configurations do not name", "module.exports = [{ rules: { 'jest/prefer-to-be': 'error' } }];", ""},
		{"valid options of a deprecated core rule", "module.exports = [{ rules: { semi: ['error', 'never'] } }];", ""},
		{"invalid options of a deprecated core rule", "module.exports = [{ rules: { semi: ['error', 'sometimes'] } }];",
			"Error: Key \"rules\": Key \"semi\":\n\tValue \"sometimes\" should be equal to one of the allowed values."},
		{"a rule a bundled plugin does not have", "module.exports = [{ rules: { 'jest/no-such-rule': 'error' } }];",
			`TypeError: Key "rules": Key "jest/no-such-rule": Could not find "no-such-rule" in plugin "jest".`},
	} {
		t.Run(c.name, func(t *testing.T) {
			user, dir := userConfigFrom(t, "eslint.config.cjs", c.source)
			engine := NewEngine(DefaultConfig())
			a := engine.newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
			_, _, err := a.configFor(filepath.Join(dir, "a.js"))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if !strings.HasPrefix(got, c.want) || (c.want == "") != (got == "") {
				t.Errorf("err = %q (%T), want %q", got, err, c.want)
			}
		})
	}
}

func TestConvertUserConfig_rejects_keys_whose_effect_the_port_does_not_reproduce(t *testing.T) {
	for _, c := range []struct {
		name, source, want string
	}{
		{"a parser", "module.exports = [{}, { languageOptions: { parser: {} } }];", "languageOptions.parser of the configuration object at index 1"},
		{"sourceType", "module.exports = [{ languageOptions: { sourceType: 'script' } }];", "languageOptions.sourceType of the configuration object at index 0"},
		{"a processor", "module.exports = [{ processor: 'a/b' }];", "the processor key of the configuration object at index 0"},
		{"basePath", "module.exports = [{ basePath: 'src' }];", "the basePath key of the configuration object at index 0"},
		{"a function in options", "module.exports = [{ rules: { eqeqeq: ['error', require] } }];", "a function in the options of the rule 'eqeqeq' of the configuration object at index 0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "eslint.config.cjs")
			if err := os.WriteFile(file, []byte(c.source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := loadUserFlatConfig(file)
			if _, ok := err.(*unsupportedConfigError); !ok || err.Error() != c.want {
				t.Errorf("err = %v (%T), want %s", err, err, c.want)
			}
		})
	}
}

// Upstream's wrapESLintError reports the error of the user's
// configuration alone for a dummy.js file when there is one.
func TestExplainConfigError_prefers_the_error_of_the_user_config_alone(t *testing.T) {
	user, dir := userConfigFrom(t, "eslint.config.mjs", "export default [{ rules: { '@lwc/lwc/no-api-reassignments': 'error' } }];")
	t.Chdir(dir)
	a := newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
	file := filepath.Join(dir, "a.css")
	_, _, err := a.configFor(file)
	got := a.explainConfigError(err.(*configError), file)
	want := "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile':\n" +
		`  | TypeError: Key "rules": Key "@lwc/lwc/no-api-reassignments": Could not find plugin "@lwc/lwc" in configuration.`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	user, dir = userConfigFrom(t, "eslint.config.mjs", "export default [{ files: ['**/*.css'], rules: { '@lwc/lwc/no-api-reassignments': 'error' } }];")
	t.Chdir(dir)
	a = newConfigArray(dir, createBaseConfigArray(DefaultConfig()), user)
	file = filepath.Join(dir, "a.css")
	_, _, err = a.configFor(file)
	got = a.explainConfigError(err.(*configError), file)
	want = "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile(\"" + file + "\")':\n" +
		`  | TypeError: Key "rules": Key "@lwc/lwc/no-api-reassignments": Could not find plugin "@lwc/lwc" in configuration.`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
