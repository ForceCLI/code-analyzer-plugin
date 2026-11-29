package pmd

// Tests transcribed from test/plugin.test.ts of code-analyzer-pmd-engine
// 0.46.0, for the pmd engine.  The tests of upstream's Java discovery and
// version checks do not apply: the port runs no Java.

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// testFolder stands for upstream's __dirname, the test folder that holds
// test-data.
var testFolder = packageFolder

func callCreateEngineConfig(t *testing.T, overrides *engineapi.ConfigObject, configRoot string) (*engineapi.ConfigObject, error) {
	t.Helper()
	extractor := engineapi.NewConfigValueExtractor(overrides, "engines.pmd", configRoot)
	return NewPlugin().CreateEngineConfig(context.Background(), EngineName, extractor)
}

func mustCreateEngineConfig(t *testing.T, overrides *engineapi.ConfigObject, configRoot string) *engineapi.ConfigObject {
	t.Helper()
	resolved, err := callCreateEngineConfig(t, overrides, configRoot)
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

func stringField(t *testing.T, object *engineapi.ConfigObject, key string) []string {
	t.Helper()
	value, ok := object.Get(key)
	if !ok {
		t.Fatalf("no %s in %v", key, object)
	}
	return anyToStrings(value)
}

func TestPlugin_getAvailableEngineNames_returns_pmd(t *testing.T) {
	// Upstream also returns "cpd", which the cpd package's plugin creates
	// in this port.
	if names := NewPlugin().AvailableEngineNames(); !slices.Equal(names, []string{"pmd"}) {
		t.Errorf("names = %v", names)
	}
}

func TestPlugin_describeEngineConfig_for_pmd_returns_the_config_description(t *testing.T) {
	description := NewPlugin().DescribeEngineConfig("pmd")
	if description.Overview != getMessage("PmdConfigOverview") {
		t.Errorf("overview = %q", description.Overview)
	}
	var fields []string
	for _, f := range description.FieldDescriptions {
		fields = append(fields, f.Field)
	}
	// rule_languages stays hidden, as upstream keeps it.
	if !slices.Equal(fields, []string{"java_command", "file_extensions", "java_classpath_entries", "custom_rulesets"}) {
		t.Errorf("fields = %v", fields)
	}
	javaCommand, _ := description.Field("java_command")
	if javaCommand.ValueType != "string" || javaCommand.DefaultValue != nil {
		t.Errorf("java_command = %+v", javaCommand)
	}
	fileExtensions, _ := description.Field("file_extensions")
	if fileExtensions.ValueType != "object" || fileExtensions.DescriptionText != getMessage("SharedConfigFieldDescription_file_extensions") {
		t.Errorf("file_extensions = %+v", fileExtensions)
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
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("unknownField", 3.0), "")
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.pmd", "unknownField",
		`["custom_rulesets","file_extensions","java_classpath_entries","java_command"]`))
}

func TestPlugin_createEngineConfig_with_an_empty_config_returns_the_defaults(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.NewConfigObject(), "")
	if got, want := jsonString(t, resolved), `{"java_command":null,"rule_languages":["apex","html","javascript","visualforce","xml"],`+
		`"file_extensions":{"apex":[".cls",".trigger"],"html":[".html",".htm",".xhtml",".xht",".shtml",".cmp"],"javascript":[".js",".cjs",".mjs"],"typescript":[".ts"],"visualforce":[".page",".component"],"xml":[".xml"]},`+
		`"java_classpath_entries":[],"custom_rulesets":[]}`; got != want {
		t.Errorf("resolved = %s\nwant       %s", got, want)
	}
}

func jsonString(t *testing.T, value any) string {
	t.Helper()
	encoded, err := engineapi.MarshalJSONNoEscape(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestPlugin_createEngineConfig_rejects_a_relative_java_command_without_running_it(t *testing.T) {
	for _, javaCommand := range []string{"./scripts/afv-pmd-java", "scripts/foo", "../foo"} {
		_, err := callCreateEngineConfig(t, engineapi.ObjectOf("java_command", javaCommand), "")
		expectError(t, err, getMessage("InvalidUserSpecifiedJavaCommand", "engines.pmd.java_command",
			sharedMessage("ConfigValueMustBeCommandNameOrAbsolutePath", "engines.pmd.java_command")))
	}
}

func TestPlugin_createEngineConfig_keeps_an_absolute_or_bare_java_command(t *testing.T) {
	// The port does not run the command, so a command that does not exist
	// is accepted where upstream reports that its version check failed.
	for _, javaCommand := range []string{"/some/java", "java", "/does/not/exist/java"} {
		resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("java_command", javaCommand), "")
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
		{[]any{}, []string{}},
	}
	for _, c := range cases {
		resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", c.languages), "")
		if got := stringField(t, resolved, "rule_languages"); !slices.Equal(got, c.want) {
			t.Errorf("rule_languages %v = %v, want %v", c.languages, got, c.want)
		}
	}
}

func TestPlugin_createEngineConfig_errors_when_rule_languages_is_not_a_string_array(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", "apex"), "")
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.rule_languages", "array", "string"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", []any{"apex", 5.0}), "")
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.rule_languages[1]", "string", "number"))
}

func TestPlugin_createEngineConfig_errors_for_an_unsupported_rule_language(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("rule_languages", []any{"apex", "typescript", "xml"}), "")
	expectError(t, err, getMessage("InvalidRuleLanguage", "engines.pmd.rule_languages", "typescript",
		`'apex', 'html', 'javascript' (or 'ecmascript'), 'visualforce', 'xml'`))
}

func TestPlugin_createEngineConfig_errors_for_a_file_extensions_language_that_is_invalid(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("oops", []any{".js", ".jsx"})), "")
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.pmd.file_extensions", "oops",
		`["apex","html","javascript","typescript","visualforce","xml"]`))
}

func TestPlugin_createEngineConfig_sets_valid_file_extensions_without_case_insensitive_duplicates(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("javaScriPT", []any{".js", ".jsX", ".JS"})), "")
	value, _ := resolved.Get("file_extensions")
	extensions := value.(*engineapi.ConfigObject)
	want := DefaultFileExtensions()
	want[LanguageJavaScript] = []string{".js", ".jsX"}
	for _, language := range allLanguages {
		got, _ := extensions.Get(language)
		if !slices.Equal(anyToStrings(got), want[language]) {
			t.Errorf("file_extensions.%s = %v, want %v", language, got, want[language])
		}
	}
}

func TestPlugin_createEngineConfig_errors_for_invalid_file_extensions(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("apex", []any{".cls", ".trigger", 3.0})), "")
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.file_extensions.apex[2]", "string", "number"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("xml", []any{".xml", "missingDot"})), "")
	expectError(t, err, sharedMessage("ConfigValueMustMatchRegExp", "engines.pmd.file_extensions.xml[1]", "/^[.][a-zA-Z0-9]+$/"))
	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("apex", []any{".xml"})), "")
	expectError(t, err, getMessage("InvalidFileExtensionDueToItBeingListedTwice", "engines.pmd.file_extensions", ".xml", `["apex","xml"]`))
}

func TestPlugin_createEngineConfig_errors_for_invalid_java_classpath_entries(t *testing.T) {
	jar := filepath.Join("testdata", "custom rules", "category_joshapex_somecat2.jar")
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("java_classpath_entries", jar), testFolder)
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.java_classpath_entries", "array", "string"))

	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("java_classpath_entries", []any{jar, 3.0}), testFolder)
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.java_classpath_entries[1]", "string", "number"))

	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("java_classpath_entries",
		[]any{jar, filepath.Join("testdata", "custom rules", "somecat3.xml")}), testFolder)
	expectError(t, err, getMessage("InvalidJavaClasspathEntry", "engines.pmd.java_classpath_entries[1]"))

	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("java_classpath_entries",
		[]any{filepath.Join("testdata", "custom rules", "does_not_exist.jar"), jar}), testFolder)
	expectError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.pmd.java_classpath_entries[0]",
		filepath.Join(testFolder, "testdata", "custom rules", "does_not_exist.jar")))
}

func TestPlugin_createEngineConfig_resolves_relative_java_classpath_entries_to_absolute_paths(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("java_classpath_entries", []any{
		filepath.Join("testdata", "custom rules", "category_joshapex_somecat2.jar"),
		filepath.Join(testFolder, "testdata", "custom rules", "category_joshapex_somecat2.jar"),
		filepath.Join("testdata", "custom rules", "subfolder"),
	}), testFolder)
	want := []string{
		filepath.Join(testFolder, "testdata", "custom rules", "category_joshapex_somecat2.jar"),
		filepath.Join(testFolder, "testdata", "custom rules", "subfolder"),
	}
	if got := stringField(t, resolved, "java_classpath_entries"); !slices.Equal(got, want) {
		t.Errorf("java_classpath_entries = %v, want %v", got, want)
	}
}

func TestPlugin_createEngineConfig_errors_for_invalid_custom_rulesets(t *testing.T) {
	ruleset := filepath.Join("testdata", "custom rules", "somecat3.xml")
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("custom_rulesets", ruleset), testFolder)
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.custom_rulesets", "array", "string"))

	_, err = callCreateEngineConfig(t, engineapi.ObjectOf("custom_rulesets", []any{ruleset,
		filepath.Join("testdata", "custom rules", "subfolder", "somecat4.xml"), engineapi.ObjectOf("oops", 3.0)}), testFolder)
	expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.custom_rulesets[2]", "string", "object"))
}

func TestPlugin_createEngineConfig_resolves_custom_rulesets_found_on_disk(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf(
		"java_classpath_entries", []any{
			filepath.Join("testdata", "custom rules", "category_joshapex_somecat2.jar"),
			filepath.Join("testdata", "custom rules", "subfolder"),
		},
		"custom_rulesets", []any{
			filepath.Join("testdata", "custom rules", "somecat3.xml"),
			filepath.Join("testdata", "custom rules", "somecat3.xml"),
			"somecat4.xml",
			"category/joshapex/somecat2.xml",
		}), testFolder)
	want := []string{
		filepath.Join(testFolder, "testdata", "custom rules", "somecat3.xml"),
		filepath.Join(testFolder, "testdata", "custom rules", "subfolder", "somecat4.xml"),
		"category/joshapex/somecat2.xml",
	}
	if got := stringField(t, resolved, "custom_rulesets"); !slices.Equal(got, want) {
		t.Errorf("custom_rulesets = %v, want %v", got, want)
	}
}

func TestPlugin_createEngineConfig_with_an_unsupported_engine_name_errors(t *testing.T) {
	_, err := NewPlugin().CreateEngineConfig(context.Background(), "oops", engineapi.NewConfigValueExtractor(nil, "engines.oops", ""))
	expectError(t, err, getMessage("UnsupportedEngineName", "oops"))
}

func TestPlugin_createEngine_returns_the_pmd_engine(t *testing.T) {
	engine, err := NewPlugin().CreateEngine(context.Background(), "pmd", DefaultConfig().Object())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := engine.(*Engine); !ok || engine.Name() != "pmd" {
		t.Errorf("engine = %T %s", engine, engine.Name())
	}
}

func TestPlugin_createEngine_with_an_unsupported_engine_name_errors(t *testing.T) {
	_, err := NewPlugin().CreateEngine(context.Background(), "oops", nil)
	expectError(t, err, getMessage("UnsupportedEngineName", "oops"))
}

func TestPlugin_createEngine_reads_the_config_that_createEngineConfig_returns(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf(
		"java_command", "/some/java",
		"rule_languages", []any{"apex"},
		"file_extensions", engineapi.ObjectOf("apex", []any{".cls", ".apex"}),
	), testFolder)
	engine, err := NewPlugin().CreateEngine(context.Background(), "pmd", resolved)
	if err != nil {
		t.Fatal(err)
	}
	config := engine.(*Engine).Config()
	if config.JavaCommand != "/some/java" || !slices.Equal(config.RuleLanguages, []string{"apex"}) ||
		!slices.Equal(config.FileExtensions[LanguageApex], []string{".cls", ".apex"}) ||
		!slices.Equal(config.FileExtensions[LanguageXML], []string{".xml"}) {
		t.Errorf("config = %+v", config)
	}
}
