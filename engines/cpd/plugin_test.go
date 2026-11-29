package cpd

// Tests transcribed from test/plugin.test.ts of code-analyzer-pmd-engine
// 0.46.0, for the cpd engine.  The tests of upstream's Java discovery and
// version checks do not apply: the port runs no Java.

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
)

func callCreateEngineConfig(t *testing.T, overrides *engineapi.ConfigObject) (*engineapi.ConfigObject, error) {
	t.Helper()
	extractor := engineapi.NewConfigValueExtractor(overrides, "engines.cpd", "")
	return NewPlugin().CreateEngineConfig(context.Background(), EngineName, extractor)
}

func mustCreateEngineConfig(t *testing.T, overrides *engineapi.ConfigObject) *engineapi.ConfigObject {
	t.Helper()
	resolved, err := callCreateEngineConfig(t, overrides)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func expectError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Errorf("err = %v\nwant %s", err, want)
	}
}

func sharedMessage(msgID string, args ...any) string {
	return engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, msgID, args...)
}

func jsonString(t *testing.T, value any) string {
	t.Helper()
	encoded, err := engineapi.MarshalJSONNoEscape(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestPlugin_getAvailableEngineNames_returns_cpd(t *testing.T) {
	// Upstream's plugin also returns "pmd", which the pmd package's plugin
	// creates in this port.
	if names := NewPlugin().AvailableEngineNames(); !slices.Equal(names, []string{"cpd"}) {
		t.Errorf("names = %v", names)
	}
}

func TestPlugin_describeEngineConfig_for_cpd_returns_the_config_description(t *testing.T) {
	description := NewPlugin().DescribeEngineConfig("cpd")
	if description.Overview != getMessage("CpdConfigOverview") {
		t.Errorf("overview = %q", description.Overview)
	}
	var fields []string
	for _, f := range description.FieldDescriptions {
		fields = append(fields, f.Field)
	}
	// rule_languages stays hidden, as upstream keeps it.
	if !slices.Equal(fields, []string{"java_command", "file_extensions", "minimum_tokens", "skip_duplicate_files"}) {
		t.Errorf("fields = %v", fields)
	}
	minimumTokens, _ := description.Field("minimum_tokens")
	if minimumTokens.ValueType != "object" || minimumTokens.DescriptionText != getMessage("CpdConfigFieldDescription_minimum_tokens") ||
		jsonString(t, minimumTokens.DefaultValue) != `{"apex":100,"html":100,"javascript":100,"typescript":100,"visualforce":100,"xml":100}` {
		t.Errorf("minimum_tokens = %+v", minimumTokens)
	}
	skip, _ := description.Field("skip_duplicate_files")
	if skip.ValueType != "boolean" || skip.DefaultValue != false || skip.DescriptionText != getMessage("CpdConfigFieldDescription_skip_duplicate_files") {
		t.Errorf("skip_duplicate_files = %+v", skip)
	}
}

func TestPlugin_describeEngineConfig_with_an_unsupported_engine_name_panics(t *testing.T) {
	defer func() {
		r := recover()
		err, ok := r.(error)
		if !ok || err.Error() != getMessage("UnsupportedEngineName", "oops") {
			t.Errorf("recovered %v", r)
		}
	}()
	NewPlugin().DescribeEngineConfig("oops")
}

func TestPlugin_createEngineConfig_with_an_unknown_field_errors(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("unknownField", 3.0))
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.cpd", "unknownField",
		`["file_extensions","java_command","minimum_tokens","skip_duplicate_files"]`))
}

func TestPlugin_createEngineConfig_with_an_empty_config_returns_the_defaults(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.NewConfigObject())
	want := `{"java_command":null,"rule_languages":["apex","html","javascript","typescript","visualforce","xml"],` +
		`"file_extensions":{"apex":[".cls",".trigger"],"html":[".html",".htm",".xhtml",".xht",".shtml",".cmp"],"javascript":[".js",".cjs",".mjs"],"typescript":[".ts"],"visualforce":[".page",".component"],"xml":[".xml"]},` +
		`"minimum_tokens":{"apex":100,"html":100,"javascript":100,"typescript":100,"visualforce":100,"xml":100},"skip_duplicate_files":false}`
	if got := jsonString(t, resolved); got != want {
		t.Errorf("resolved = %s\nwant       %s", got, want)
	}
}

func TestPlugin_createEngineConfig_rejects_a_relative_java_command_without_running_it(t *testing.T) {
	for _, javaCommand := range []string{"./scripts/afv-pmd-java", "scripts/foo", "../foo"} {
		_, err := callCreateEngineConfig(t, engineapi.ObjectOf("java_command", javaCommand))
		expectError(t, err, "The 'engines.cpd.java_command' configuration value is invalid. "+
			sharedMessage("ConfigValueMustBeCommandNameOrAbsolutePath", "engines.cpd.java_command"))
	}
}

func TestPlugin_createEngineConfig_keeps_an_absolute_or_bare_java_command(t *testing.T) {
	// The port does not run the command, so a command that does not exist
	// is accepted where upstream reports that its version check failed.
	for _, javaCommand := range []string{"/some/java", "java", "/does/not/exist/java"} {
		resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("java_command", javaCommand))
		if v, _ := resolved.Get("java_command"); v != javaCommand {
			t.Errorf("java_command = %v, want %s", v, javaCommand)
		}
	}
}

func TestPlugin_createEngineConfig_normalizes_a_valid_list_of_rule_languages(t *testing.T) {
	cases := []struct {
		languages []any
		want      []string
	}{
		{[]any{"APEX", "xml", "VisualForce"}, []string{"apex", "visualforce", "xml"}},
		{[]any{"apex", "ecmascript"}, []string{"apex", "javascript"}},
		{[]any{"xml", "javaScript", "EcmaScript"}, []string{"javascript", "xml"}},
		{[]any{"TypeScript"}, []string{"typescript"}},
		{[]any{}, []string{}},
	}
	for _, c := range cases {
		resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", c.languages))
		value, _ := resolved.Get("rule_languages")
		if got := anyToStrings(value); !slices.Equal(got, c.want) {
			t.Errorf("rule_languages %v = %v, want %v", c.languages, got, c.want)
		}
	}
}

func TestPlugin_createEngineConfig_errors_when_rule_languages_is_not_a_string_array(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", "apex"))
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.cpd.rule_languages", "array", "string"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", []any{"apex", 5.0}))
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.cpd.rule_languages[1]", "string", "number"))
}

func TestPlugin_createEngineConfig_errors_for_an_unsupported_rule_language(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", []any{"apex", "cpp", "xml"}))
	expectError(t, err, getMessage("InvalidRuleLanguage", "engines.cpd.rule_languages", "cpp",
		`'apex', 'html', 'javascript' (or 'ecmascript'), 'typescript', 'visualforce', 'xml'`))
}

func TestPlugin_createEngineConfig_validates_file_extensions(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("oops", []any{".js", ".jsx"})))
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.cpd.file_extensions", "oops",
		`["apex","html","javascript","typescript","visualforce","xml"]`))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("apex", []any{".cls", ".trigger", 3.0})))
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.cpd.file_extensions.apex[2]", "string", "number"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("xml", []any{".xml", "missingDot"})))
	expectError(t, err, sharedMessage("ConfigValueMustMatchRegExp", "engines.cpd.file_extensions.xml[1]", "/^[.][a-zA-Z0-9]+$/"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("apex", []any{".xml"})))
	expectError(t, err, "The 'engines.cpd.file_extensions' configuration object is invalid. The file extension '.xml' is currently listed under more than one language: [\"apex\",\"xml\"]")
}

func TestPlugin_createEngineConfig_sets_valid_file_extensions_without_case_insensitive_duplicates(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("javaScriPT", []any{".js", ".jsX", ".JS"})))
	value, _ := resolved.Get("file_extensions")
	extensions := value.(*engineapi.ConfigObject)
	want := pmd.DefaultFileExtensions()
	want[LanguageJavaScript] = []string{".js", ".jsX"}
	for _, language := range availableLanguages {
		got, _ := extensions.Get(language)
		if !slices.Equal(anyToStrings(got), want[language]) {
			t.Errorf("file_extensions.%s = %v, want %v", language, got, want[language])
		}
	}
}

func TestPlugin_createEngineConfig_validates_minimum_tokens(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("minimum_tokens", "oops"))
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.cpd.minimum_tokens", "object", "string"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("minimum_tokens", engineapi.ObjectOf("apex", "oops")))
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.cpd.minimum_tokens.apex", "number", "string"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("minimum_tokens", engineapi.ObjectOf("apex", 100.0, "oops", 100.0)))
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.cpd.minimum_tokens", "oops",
		`["apex","html","javascript","typescript","visualforce","xml"]`))
	for _, invalid := range []float64{-5, 0, 2.5} {
		_, err = callCreateEngineConfig(t, engineapi.ObjectOf("minimum_tokens", engineapi.ObjectOf("apex", 10.0, "xml", invalid)))
		expectError(t, err, getMessage("InvalidPositiveInteger", "engines.cpd.minimum_tokens.xml"))
	}
}

func TestPlugin_createEngineConfig_uses_a_valid_minimum_tokens_value_with_keys_in_any_case(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("minimum_toKens", engineapi.ObjectOf("aPEx", 18.0, "xml", 30.0, "javaSCRipt", 25.0)))
	value, _ := resolved.Get("minimum_tokens")
	if got := jsonString(t, value); got != `{"apex":18,"html":100,"javascript":25,"typescript":100,"visualforce":100,"xml":30}` {
		t.Errorf("minimum_tokens = %s", got)
	}
}

func TestPlugin_createEngineConfig_validates_skip_duplicate_files(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("skip_duplicate_files", 3.0))
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.cpd.skip_duplicate_files", "boolean", "number"))
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("skip_duplicate_files", true))
	if v, _ := resolved.Get("skip_duplicate_files"); v != true {
		t.Errorf("skip_duplicate_files = %v", v)
	}
}

func TestPlugin_createEngineConfig_with_an_unsupported_engine_name_errors(t *testing.T) {
	_, err := NewPlugin().CreateEngineConfig(context.Background(), "oops", engineapi.NewConfigValueExtractor(nil, "engines.oops", ""))
	expectError(t, err, getMessage("UnsupportedEngineName", "oops"))
}

func TestPlugin_createEngine_returns_the_cpd_engine_with_the_resolved_config(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf(
		"java_command", "/some/java",
		"rule_languages", []any{"apex", "xml"},
		"file_extensions", engineapi.ObjectOf("apex", []any{".cls", ".apex"}),
		"minimum_tokens", engineapi.ObjectOf("xml", 30.0),
		"skip_duplicate_files", true,
	))
	engine, err := NewPlugin().CreateEngine(context.Background(), "cpd", resolved)
	if err != nil {
		t.Fatal(err)
	}
	cpdEngine, ok := engine.(*Engine)
	if !ok || engine.Name() != "cpd" {
		t.Fatalf("engine = %T", engine)
	}
	config := cpdEngine.Config()
	want := DefaultConfig()
	want.JavaCommand = "/some/java"
	want.RuleLanguages = []string{"apex", "xml"}
	want.FileExtensions[LanguageApex] = []string{".cls", ".apex"}
	want.MinimumTokens[LanguageXML] = 30
	want.SkipDuplicateFiles = true
	if !reflect.DeepEqual(config, want) {
		t.Errorf("config = %+v\nwant     %+v", config, want)
	}
}

func TestPlugin_createEngine_with_an_unsupported_engine_name_errors(t *testing.T) {
	_, err := NewPlugin().CreateEngine(context.Background(), "oops", nil)
	expectError(t, err, getMessage("UnsupportedEngineName", "oops"))
}
