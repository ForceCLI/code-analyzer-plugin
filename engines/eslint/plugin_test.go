package eslint

// Tests transcribed from test/plugin.test.ts of the upstream engine.

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func callCreateEngineConfig(t *testing.T, overrides *engineapi.ConfigObject, configRoot string) (*engineapi.ConfigObject, error) {
	t.Helper()
	extractor := engineapi.NewConfigValueExtractor(overrides, "engines."+EngineName, configRoot)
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

func jsonOf(t *testing.T, value any) string {
	t.Helper()
	encoded, err := engineapi.MarshalJSONNoEscape(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestPlugin_getAvailableEngineNames_returns_only_eslint(t *testing.T) {
	if names := NewPlugin().AvailableEngineNames(); !slices.Equal(names, []string{"eslint"}) {
		t.Errorf("names = %v", names)
	}
}

func TestPlugin_describeEngineConfig_with_an_invalid_engine_name_panics(t *testing.T) {
	defer func() {
		r := recover()
		err, ok := r.(error)
		if !ok || err.Error() != getMessage("UnsupportedEngineName", "oops") {
			t.Errorf("recovered %v", r)
		}
	}()
	NewPlugin().DescribeEngineConfig("oops")
}

func TestPlugin_describeEngineConfig_returns_the_config_description(t *testing.T) {
	description := NewPlugin().DescribeEngineConfig(EngineName)
	if description.Overview != getMessage("ConfigOverview") {
		t.Errorf("overview %q", description.Overview)
	}
	var fields []string
	for _, field := range description.FieldDescriptions {
		fields = append(fields, field.Field)
	}
	if !slices.Equal(fields, configKeys) {
		t.Errorf("fields = %v", fields)
	}
	wantDefaults := map[string]string{
		"eslint_config_file":             "null",
		"eslint_ignore_file":             "null",
		"auto_discover_eslint_config":    "false",
		"disable_javascript_base_config": "false",
		"disable_lwc_base_config":        "false",
		"disable_slds_base_config":       "false",
		"disable_typescript_base_config": "false",
		"disable_react_base_config":      "false",
		"file_extensions":                `{"javascript":[".js",".cjs",".mjs",".jsx"],"typescript":[".ts",".tsx"],"html":[".html",".htm",".cmp"],"css":[".css",".scss"],"other":[]}`,
	}
	for _, field := range description.FieldDescriptions {
		if got := jsonOf(t, field.DefaultValue); got != wantDefaults[field.Field] {
			t.Errorf("%s default = %s, want %s", field.Field, got, wantDefaults[field.Field])
		}
		if field.DescriptionText != getMessage("ConfigFieldDescription_"+field.Field) {
			t.Errorf("%s description %q", field.Field, field.DescriptionText)
		}
		wantType := "boolean"
		switch field.Field {
		case "eslint_config_file", "eslint_ignore_file":
			wantType = "string"
		case "file_extensions":
			wantType = "object"
		}
		if field.ValueType != wantType {
			t.Errorf("%s type %q", field.Field, field.ValueType)
		}
	}
}

func TestPlugin_createEngineConfig_with_an_invalid_engine_name_errors(t *testing.T) {
	_, err := NewPlugin().CreateEngineConfig(context.Background(), "oops", engineapi.NewConfigValueExtractor(nil, "", ""))
	expectError(t, err, getMessage("UnsupportedEngineName", "oops"))
}

func TestPlugin_createEngineConfig_with_empty_overrides_returns_the_default_config(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.NewConfigObject(), "")
	if got, want := jsonOf(t, resolved), jsonOf(t, DefaultConfig().Object()); got != want {
		t.Errorf("resolved %s\nwant %s", got, want)
	}
}

func TestPlugin_createEngineConfig_with_an_invalid_key_errors(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("dummy", 3.0), "")
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.eslint", "dummy",
		`["auto_discover_eslint_config","disable_javascript_base_config","disable_lwc_base_config",`+
			`"disable_react_base_config","disable_slds_base_config","disable_typescript_base_config",`+
			`"eslint_config_file","eslint_ignore_file","file_extensions"]`))
}

func TestPlugin_createEngineConfig_sets_a_valid_legacy_eslint_config_file(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("eslint_config_file", "testdata/workspaceWithLegacyConfigJson/.eslintrc.json"), packageFolder)
	if got, _ := resolved.Get("eslint_config_file"); got != filepath.Join(packageFolder, "testdata", "workspaceWithLegacyConfigJson", ".eslintrc.json") {
		t.Errorf("eslint_config_file = %v", got)
	}
}

func TestPlugin_createEngineConfig_sets_a_valid_flat_eslint_config_file(t *testing.T) {
	for _, name := range []string{"eslint.config.js", "a-config-file-that-uses-ignores.js"} {
		resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("eslint_config_file", "testdata/workspaceWithFlatConfigJs/"+name), packageFolder)
		if got, _ := resolved.Get("eslint_config_file"); got != filepath.Join(packageFolder, "testdata", "workspaceWithFlatConfigJs", name) {
			t.Errorf("%s: eslint_config_file = %v", name, got)
		}
	}
}

func TestPlugin_createEngineConfig_errors_when_the_eslint_config_file_does_not_exist(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("eslint_config_file", "testdata/doesNotExist"), packageFolder)
	expectError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.eslint.eslint_config_file",
		filepath.Join(packageFolder, "testdata", "doesNotExist")))
}

func TestPlugin_createEngineConfig_errors_when_the_eslint_config_file_has_an_unsupported_name(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("eslint_config_file", "plugin_test.go"), packageFolder)
	expectError(t, err, getMessage("InvalidESLintConfigFileName", "engines.eslint.eslint_config_file",
		jsonOf(t, FlatConfigFileExts), jsonOf(t, LegacyConfigFiles)))
}

func TestPlugin_createEngineConfig_errors_when_the_eslint_ignore_file_does_not_exist(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("eslint_ignore_file", "testdata/doesNotExist/.eslintignore"), packageFolder)
	expectError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.eslint.eslint_ignore_file",
		filepath.Join(packageFolder, "testdata", "doesNotExist", ".eslintignore")))
}

func TestPlugin_createEngineConfig_errors_when_the_eslint_ignore_file_is_not_named_eslintignore(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("eslint_ignore_file", filepath.Join("testdata", "rules_OnlyJavaScriptBaseConfig.goldfile.json")), packageFolder)
	expectError(t, err, getMessage("InvalidLegacyIgnoreFileName", "engines.eslint.eslint_ignore_file",
		"rules_OnlyJavaScriptBaseConfig.goldfile.json", LegacyIgnoreFile))
}

func TestPlugin_createEngineConfig_sets_boolean_fields(t *testing.T) {
	for _, field := range []string{"auto_discover_eslint_config", "disable_javascript_base_config", "disable_lwc_base_config",
		"disable_slds_base_config", "disable_typescript_base_config", "disable_react_base_config"} {
		for _, value := range []bool{true, false} {
			resolved := mustCreateEngineConfig(t, engineapi.ObjectOf(field, value), "")
			if got, _ := resolved.Get(field); got != value {
				t.Errorf("%s = %v, want %v", field, got, value)
			}
		}
	}
}

func TestPlugin_createEngineConfig_errors_for_boolean_fields_of_another_type(t *testing.T) {
	for _, c := range []struct {
		field    string
		value    any
		typeName string
	}{
		{"auto_discover_eslint_config", 3.0, "number"},
		{"disable_javascript_base_config", "abc", "string"},
		{"disable_lwc_base_config", engineapi.NewConfigObject(), "object"},
		{"disable_typescript_base_config", "abc", "string"},
	} {
		_, err := callCreateEngineConfig(t, engineapi.ObjectOf(c.field, c.value), "")
		expectError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.eslint."+c.field, "boolean", c.typeName))
	}
}

func fileExtensionsOverride(language string, values ...any) *engineapi.ConfigObject {
	return engineapi.ObjectOf("file_extensions", engineapi.ObjectOf(language, values))
}

func TestPlugin_createEngineConfig_errors_for_an_invalid_file_extensions_language(t *testing.T) {
	_, err := callCreateEngineConfig(t, fileExtensionsOverride("oops", ".js", ".jsx"), "")
	expectError(t, err, sharedMessage("ConfigObjectContainsInvalidKey", "engines.eslint.file_extensions", "oops",
		`["css","html","javascript","other","typescript"]`))
}

func TestPlugin_createEngineConfig_sets_valid_file_extensions(t *testing.T) {
	for _, c := range []struct {
		language string
		values   []any
		want     []string
	}{
		{"javascript", []any{".js", ".jsx", ".js"}, []string{".js", ".jsx"}},
		{"html", []any{".html"}, []string{".html"}},
		{"css", []any{".css", ".scss"}, []string{".css", ".scss"}},
		{"typescript", []any{".tS", ".tsX"}, []string{".ts", ".tsx"}},
	} {
		resolved := mustCreateEngineConfig(t, fileExtensionsOverride(c.language, c.values...), "")
		want := DefaultFileExtensions()
		*want.forLanguage(c.language) = c.want
		got, _ := resolved.Get("file_extensions")
		if jsonOf(t, got) != jsonOf(t, fileExtensionsObject(want)) {
			t.Errorf("%s: file_extensions = %s", c.language, jsonOf(t, got))
		}
	}
}

func TestPlugin_createEngineConfig_errors_for_invalid_file_extensions(t *testing.T) {
	for _, c := range []struct {
		language string
		values   []any
		want     string
	}{
		{"javascript", []any{3.0, ".js"}, sharedMessage("ConfigValueMustBeOfType", "engines.eslint.file_extensions.javascript[0]", "string", "number")},
		{"html", []any{false}, sharedMessage("ConfigValueMustBeOfType", "engines.eslint.file_extensions.html[0]", "string", "boolean")},
		{"css", []any{false}, sharedMessage("ConfigValueMustBeOfType", "engines.eslint.file_extensions.css[0]", "string", "boolean")},
		{"typescript", []any{".ts", "missingDot"}, sharedMessage("ConfigValueMustMatchRegExp", "engines.eslint.file_extensions.typescript[1]", "/^[.][a-zA-Z0-9]+$/")},
		{"typescript", []any{".ts", ".js"}, getMessage("InvalidFileExtensionDueToItBeingListedTwice", "engines.eslint.file_extensions", ".js", `["javascript","typescript"]`)},
		{"other", []any{".html"}, getMessage("InvalidFileExtensionDueToItBeingListedTwice", "engines.eslint.file_extensions", ".html", `["html","other"]`)},
	} {
		_, err := callCreateEngineConfig(t, fileExtensionsOverride(c.language, c.values...), "")
		expectError(t, err, c.want)
	}
}

func TestPlugin_createEngine_with_an_invalid_engine_name_errors(t *testing.T) {
	_, err := NewPlugin().CreateEngine(context.Background(), "oops", DefaultConfig().Object())
	expectError(t, err, getMessage("UnsupportedEngineName", "oops"))
}

func TestPlugin_createEngine_returns_an_eslint_engine(t *testing.T) {
	engine, err := NewPlugin().CreateEngine(context.Background(), EngineName, DefaultConfig().Object())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := engine.(*Engine); !ok {
		t.Errorf("engine = %T", engine)
	}
}

func TestPlugin_createEngine_reads_the_config_that_createEngineConfig_returns(t *testing.T) {
	overrides := engineapi.ObjectOf(
		"eslint_ignore_file", "testdata/workspaceWithLegacyIgnoreFile/.eslintignore",
		"disable_lwc_base_config", true,
		"file_extensions", engineapi.ObjectOf("javascript", []any{".js"}, "other", []any{".vue"}),
	)
	resolved := mustCreateEngineConfig(t, overrides, packageFolder)
	engine, err := NewPlugin().CreateEngine(context.Background(), EngineName, resolved)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultConfig()
	want.ConfigRoot = packageFolder
	want.ESLintIgnoreFile = filepath.Join(packageFolder, "testdata", "workspaceWithLegacyIgnoreFile", ".eslintignore")
	want.DisableLWCBaseConfig = true
	want.FileExtensions.JavaScript = []string{".js"}
	want.FileExtensions.Other = []string{".vue"}
	got, _ := json.Marshal(engine.(*Engine).Config())
	wantJSON, _ := json.Marshal(want)
	if string(got) != string(wantJSON) {
		t.Errorf("config %s\nwant %s", got, wantJSON)
	}
}
