package core

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/config.test.ts.

func cfgTestDataDir() string {
	return filepath.Join(testDir, "test-data")
}

// cfgParse parses JSON text into the raw object that upstream passes to
// CodeAnalyzerConfig.fromObject.
func cfgParse(t *testing.T, jsonText string) *engineapi.ConfigObject {
	t.Helper()
	value, err := engineapi.ParseJSON([]byte(jsonText))
	mustNoErr(t, err)
	object, ok := value.(*engineapi.ConfigObject)
	if !ok {
		t.Fatalf("expected a JSON object, got %T", value)
	}
	return object
}

// cfgFromJSONObject is upstream CodeAnalyzerConfig.fromObject applied to an
// object literal written as JSON.
func cfgFromJSONObject(jsonText string) (*CodeAnalyzerConfig, error) {
	value, err := engineapi.ParseJSON([]byte(jsonText))
	if err != nil {
		return nil, err
	}
	return ConfigFromObject(value.(*engineapi.ConfigObject), "")
}

func cfgMustFromJSONObject(t *testing.T, jsonText string) *CodeAnalyzerConfig {
	t.Helper()
	conf, err := cfgFromJSONObject(jsonText)
	mustNoErr(t, err)
	return conf
}

func cfgMustFromFile(t *testing.T, file string) *CodeAnalyzerConfig {
	t.Helper()
	conf, err := ConfigFromFile(file)
	mustNoErr(t, err)
	return conf
}

func cfgMustFromYAML(t *testing.T, yamlText string) *CodeAnalyzerConfig {
	t.Helper()
	conf, err := ConfigFromYAMLString(yamlText, "")
	mustNoErr(t, err)
	return conf
}

// cfgQuote returns s as a JSON string literal.
func cfgQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func cfgJSON(t *testing.T, value any) string {
	t.Helper()
	b, err := engineapi.MarshalJSONNoEscape(value)
	mustNoErr(t, err)
	return string(b)
}

func cfgSev(s SeverityLevel) *SeverityLevel { return &s }
func cfgBool(b bool) *bool                  { return &b }
func cfgFloat(f float64) *float64           { return &f }

// cfgOverridesMap returns the overrides keyed by rule name, which is what
// upstream's toEqual compares.
func cfgOverridesMap(overrides RuleOverrides) map[string]RuleOverride {
	result := map[string]RuleOverride{}
	for _, name := range overrides.RuleNames() {
		override, _ := overrides.Get(name)
		result[name] = override
	}
	return result
}

func cfgExpectOverrides(t *testing.T, got RuleOverrides, want map[string]RuleOverride) {
	t.Helper()
	if gotMap := cfgOverridesMap(got); !reflect.DeepEqual(gotMap, want) {
		t.Errorf("rule overrides:\n got: %s\nwant: %s", cfgDescribeOverrides(gotMap), cfgDescribeOverrides(want))
	}
}

func cfgExpectOverride(t *testing.T, got RuleOverride, want RuleOverride) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rule override:\n got: %s\nwant: %s", cfgDescribeOverride(got), cfgDescribeOverride(want))
	}
}

func cfgDescribeOverride(o RuleOverride) string {
	parts := []string{}
	if o.Severity != nil {
		parts = append(parts, "severity:"+o.Severity.String())
	}
	if o.Tags != nil {
		parts = append(parts, "tags:["+strings.Join(o.Tags, ",")+"]")
	}
	if o.Disabled != nil {
		if *o.Disabled {
			parts = append(parts, "disabled:true")
		} else {
			parts = append(parts, "disabled:false")
		}
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func cfgDescribeOverrides(m map[string]RuleOverride) string {
	parts := []string{}
	for name, o := range m {
		parts = append(parts, name+":"+cfgDescribeOverride(o))
	}
	return strings.Join(parts, ", ")
}

func cfgExpectEngineOverrides(t *testing.T, got *engineapi.ConfigObject, wantJSON string) {
	t.Helper()
	if gotJSON := cfgJSON(t, got); gotJSON != wantJSON {
		t.Errorf("engine overrides:\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func cfgExpectEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got: %#v\nwant: %#v", label, got, want)
	}
}

// cfgDefaultConfigObject is upstream's DEFAULT_CONFIG as a raw object, for
// spreading into fromObject.
func cfgDefaultConfigObject() *engineapi.ConfigObject {
	return engineapi.ObjectOf(
		FieldConfigRoot, defaultConfig.configRoot,
		FieldLogFolder, defaultConfig.logFolder,
		FieldLogLevel, float64(defaultConfig.logLevel),
		FieldSuppressions, engineapi.ObjectOf(FieldDisableSuppressions, false),
		FieldRules, engineapi.NewConfigObject(),
		FieldEngines, engineapi.NewConfigObject(),
		FieldIgnores, engineapi.ObjectOf(FieldFiles, []any{}),
		FieldRootWorkingFolder, defaultConfig.rootWorkingFolder,
		FieldPreserveAllWorkingFolders, defaultConfig.preserveAllWorkingFolders,
	)
}

func TestConfigWithDefaults(t *testing.T) {
	t.Run("When constructing config withDefaults then default values are returned", func(t *testing.T) {
		conf := ConfigWithDefaults()
		cfgExpectEqual(t, "config root", conf.ConfigRoot(), packageRoot)
		cfgExpectEqual(t, "log folder", conf.LogFolder(), tempDir())
		cfgExpectEqual(t, "log level", conf.LogLevel(), LogLevelDebug)
		cfgExpectEqual(t, "preserve all working folders", conf.PreserveAllWorkingFolders(), false)
		cfgExpectEqual(t, "root working folder", conf.RootWorkingFolder(), tempDir())
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine1"), map[string]RuleOverride{})
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine1"), `{}`)
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine2"), map[string]RuleOverride{})
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine2"), `{}`)
		cfgExpectEqual(t, "ignores", conf.Ignores(), Ignores{Files: []string{}})
	})
}

func TestConfigFromFileErrors(t *testing.T) {
	t.Run("When configuration file does not exist, then throw an error", func(t *testing.T) {
		nonExistingFile := filepath.Join(testDir, "doesNotExist")
		_, err := ConfigFromFile(nonExistingFile)
		expectErrContains(t, err, getMessage("ConfigFileDoesNotExist", nonExistingFile))
	})

	t.Run("When configuration file has unsupported extension, then throw an error", func(t *testing.T) {
		fileWithBadExtension := filepath.Join(testDir, "config.test.ts")
		_, err := ConfigFromFile(fileWithBadExtension)
		expectErrContains(t, err, getMessage("ConfigFileExtensionUnsupported", fileWithBadExtension, "json,yaml,yml"))
		fileWithNoExtension := filepath.Join(testDir, "..", "LICENSE")
		_, err = ConfigFromFile(fileWithNoExtension)
		expectErrContains(t, err, getMessage("ConfigFileExtensionUnsupported", filepath.Clean(fileWithNoExtension), "json,yaml,yml"))
	})

	t.Run("When constructing config from file with yml extension containing custom_engine_plugin_modules then it is rejected as invalid key", func(t *testing.T) {
		_, err := ConfigFromFile(filepath.Join(cfgTestDataDir(), "sample-config-02.Yml"))
		expectErrContains(t, err, "invalid key 'custom_engine_plugin_modules'")
	})
}

func TestConfigFromFile(t *testing.T) {
	t.Run("When constructing config from yaml file then values from file are parsed correctly", func(t *testing.T) {
		conf := cfgMustFromFile(t, filepath.Join(cfgTestDataDir(), "sample-config-01.yaml"))
		cfgExpectEqual(t, "config root", conf.ConfigRoot(), cfgTestDataDir())
		cfgExpectEqual(t, "log folder", conf.LogFolder(), filepath.Join(cfgTestDataDir(), "sampleLogFolder"))
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine1"), map[string]RuleOverride{
			"stub1RuleB": {Severity: cfgSev(SeverityCritical)},
			"stub1RuleD": {Severity: cfgSev(SeverityInfo), Tags: []string{"Recommended", "CodeStyle"}},
		})
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine2"), map[string]RuleOverride{
			"stub2RuleA": {Tags: []string{"Security", "SomeNewTag"}},
		})
		cfgExpectOverride(t, conf.RuleOverrideFor("STUBENGINE1", "STUB1RULED"), conf.RuleOverrideFor("stubEngine1", "stub1RuleD"))
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine1"), `{}`)
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine2"), `{}`)
	})

	t.Run("When constructing config from file with yml extension (without custom_engine_plugin_modules) then it is parsed as a yaml file", func(t *testing.T) {
		conf := cfgMustFromFile(t, filepath.Join(cfgTestDataDir(), "sample-config-02b.Yml"))
		cfgExpectEqual(t, "log folder", conf.LogFolder(), tempDir())
		cfgExpectEqual(t, "preserve all working folders", conf.PreserveAllWorkingFolders(), true)
		cfgExpectEqual(t, "root working folder", conf.RootWorkingFolder(), tempDir())
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine1"), map[string]RuleOverride{})
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine2"), map[string]RuleOverride{
			"stub2RuleC": {Severity: cfgSev(SeverityModerate)},
		})
		cfgExpectEqual(t, "case insensitive rule overrides",
			cfgOverridesMap(conf.RuleOverridesFor("STUbengine2")), cfgOverridesMap(conf.RuleOverridesFor("stubEngine2")))
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine1"),
			`{"miscSetting1":true,"miscSetting2":{"miscSetting2A":3,"miscSetting2B":["hello","world"]}}`)
		cfgExpectEqual(t, "case insensitive engine overrides",
			cfgJSON(t, conf.EngineOverridesFor("stubENGINE1")), cfgJSON(t, conf.EngineOverridesFor("stubEngine1")))
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine2"), `{}`)
	})

	t.Run("When constructing config from json file then values from file are parsed correctly", func(t *testing.T) {
		conf := cfgMustFromFile(t, filepath.Join(cfgTestDataDir(), "sample-config-03.json"))
		cfgExpectEqual(t, "log folder", conf.LogFolder(), filepath.Join(cfgTestDataDir(), "sampleLogFolder"))
		cfgExpectEqual(t, "preserve all working folders", conf.PreserveAllWorkingFolders(), false)
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine1"), map[string]RuleOverride{})
		cfgExpectOverrides(t, conf.RuleOverridesFor("stubEngine2"), map[string]RuleOverride{})
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine1"), `{}`)
		cfgExpectEngineOverrides(t, conf.EngineOverridesFor("stubEngine2"), `{"miscSetting":"miscValue"}`)
	})

	for _, tc := range []struct {
		description string
		file        string
	}{
		{"When constructing config from empty yaml file, the default config is used", "sample-config-05.yaml"},
		{"When constructing config from empty json file, the default config is used", "sample-config-05.json"},
		{"When constructing config from comment-only yaml file, the default config is used", "sample-config-06.yaml"},
		{"When constructing config from comment-only json file, the default config is used", "sample-config-06.json"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			conf := cfgMustFromFile(t, filepath.Join(cfgTestDataDir(), tc.file))

			// The config root defaults to the config file's parent folder.
			raw := cfgDefaultConfigObject()
			raw.Set(FieldConfigRoot, cfgTestDataDir())
			expected, err := ConfigFromObject(raw, "")
			mustNoErr(t, err)
			cfgExpectEqual(t, "config", conf.config, expected.config)
		})
	}
}

func TestConfigFromObject(t *testing.T) {
	t.Run("When case insensitive severity levels are provided, they get correctly mapped to SeverityLevel", func(t *testing.T) {
		conf := cfgMustFromJSONObject(t, `{"rules": {"eslint": {
			"r1": {"severity": "critical"},
			"r2": {"severity": "mOdEraTE"},
			"r3": {"severity": "LOW"}
		}}}`)
		cfgExpectOverrides(t, conf.RuleOverridesFor("eslint"), map[string]RuleOverride{
			"r1": {Severity: cfgSev(SeverityCritical)},
			"r2": {Severity: cfgSev(SeverityModerate)},
			"r3": {Severity: cfgSev(SeverityLow)},
		})
	})

	t.Run("When tags is an empty array, then use the empty array as provided", func(t *testing.T) {
		conf := cfgMustFromJSONObject(t, `{"rules": {"someEngine": {
			"someRule1": {"tags": []},
			"someRule2": {"severity": 4, "tags": ["Performance"]}
		}}}`)
		cfgExpectOverrides(t, conf.RuleOverridesFor("someEngine"), map[string]RuleOverride{
			"someRule1": {Tags: []string{}},
			"someRule2": {Severity: cfgSev(SeverityLow), Tags: []string{"Performance"}},
		})
	})

	t.Run("When disabled is set to true for a rule, then we correctly store the disabled property", func(t *testing.T) {
		conf := cfgMustFromJSONObject(t, `{"rules": {"someEngine": {
			"someRule1": {"disabled": true},
			"someRule2": {"disabled": false},
			"someRule3": {"severity": 3}
		}}}`)
		cfgExpectOverride(t, conf.RuleOverrideFor("someEngine", "someRule1"), RuleOverride{Disabled: cfgBool(true)})
		cfgExpectOverride(t, conf.RuleOverrideFor("someEngine", "someRule2"), RuleOverride{Disabled: cfgBool(false)})
		cfgExpectOverride(t, conf.RuleOverrideFor("someEngine", "someRule3"), RuleOverride{Severity: cfgSev(SeverityModerate)})
	})

	t.Run("When disabled is combined with other rule properties, then all properties are correctly stored", func(t *testing.T) {
		conf := cfgMustFromJSONObject(t, `{"rules": {"someEngine": {
			"someRule": {"disabled": true, "severity": 2, "tags": ["Security", "Custom"]}
		}}}`)
		cfgExpectOverride(t, conf.RuleOverrideFor("someEngine", "someRule"), RuleOverride{
			Disabled: cfgBool(true),
			Severity: cfgSev(SeverityHigh),
			Tags:     []string{"Security", "Custom"},
		})
	})

	t.Run("When loading config from yaml file with disabled rules, then disabled property is parsed correctly", func(t *testing.T) {
		conf := cfgMustFromFile(t, filepath.Join(cfgTestDataDir(), "sample-config-with-disabled-rule.yaml"))
		cfgExpectOverride(t, conf.RuleOverrideFor("stubEngine1", "stub1RuleC"), RuleOverride{Disabled: cfgBool(true)})
		cfgExpectOverride(t, conf.RuleOverrideFor("stubEngine2", "stub2RuleA"), RuleOverride{
			Disabled: cfgBool(true),
			Tags:     []string{"Security", "SomeNewTag"},
		})
	})

	t.Run("When config has rule overrides, getEngineNamesWithRuleOverrides returns engine names that have at least one rule override", func(t *testing.T) {
		conf := cfgMustFromFile(t, filepath.Join(cfgTestDataDir(), "sample-config-with-disabled-rule.yaml"))
		cfgExpectEqual(t, "engine names", conf.EngineNamesWithRuleOverrides(), []string{"stubEngine1", "stubEngine2"})
	})

	t.Run("When config has no rule overrides, getEngineNamesWithRuleOverrides returns empty array", func(t *testing.T) {
		cfgExpectEqual(t, "engine names", ConfigWithDefaults().EngineNamesWithRuleOverrides(), []string{})
	})

	t.Run("When log_level is a valid number, then return set it on the config correctly", func(t *testing.T) {
		cfgExpectEqual(t, "log level", cfgMustFromYAML(t, "log_level: 3").LogLevel(), LogLevelInfo)
	})

	t.Run("When log_level is a valid string, even with odd casing, then it is set on the config corrrectly", func(t *testing.T) {
		cfgExpectEqual(t, "log level", cfgMustFromYAML(t, "log_lEVel: wARn").LogLevel(), LogLevelWarn)
	})

	t.Run("When log_level is null, then default (Debug) is used", func(t *testing.T) {
		cfgExpectEqual(t, "log level", cfgMustFromYAML(t, "log_level: null").LogLevel(), LogLevelDebug)
	})

	sampleWorkspace := filepath.Join(cfgTestDataDir(), "sampleWorkspace")
	for _, tc := range []struct {
		description string
		testPath    string
	}{
		{"When supplied root_working_folder is a valid absolute path, then we use it", sampleWorkspace},
		{"When supplied root_working_folder is a valid relative path, then we use it", filepath.Join("test", "test-data", "sampleWorkspace")},
	} {
		t.Run(tc.description, func(t *testing.T) {
			conf, err := ConfigFromObject(engineapi.ObjectOf(FieldRootWorkingFolder, tc.testPath), "")
			mustNoErr(t, err)
			cfgExpectEqual(t, "root working folder", conf.RootWorkingFolder(), sampleWorkspace)
		})
	}

	t.Run("When supplied config_root path is a valid absolute path, then we use it", func(t *testing.T) {
		conf, err := ConfigFromObject(engineapi.ObjectOf(FieldConfigRoot, sampleWorkspace), "")
		mustNoErr(t, err)
		cfgExpectEqual(t, "config root", conf.ConfigRoot(), sampleWorkspace)
	})
}

func TestConfigFromStringErrors(t *testing.T) {
	// The parser's own part of the message differs from upstream, which
	// uses js-yaml and JSON.parse, so only core's prefix is compared.
	t.Run("When constructing config from invalid yaml string then we throw an error", func(t *testing.T) {
		_, err := ConfigFromYAMLString("oops: this: should error", "")
		expectErrContains(t, err, getMessage("ConfigContentFailedToParse", ""))
	})

	t.Run("When constructing config from invalid json string then we throw an error", func(t *testing.T) {
		_, err := ConfigFromJSONString("this.Is{NotValidJson", "")
		expectErrContains(t, err, getMessage("ConfigContentFailedToParse", ""))
	})

	t.Run("When constructing config from yaml string that isn't an object then we throw an error", func(t *testing.T) {
		_, err := ConfigFromYAMLString("3", "")
		expectErrContains(t, err, getMessage("ConfigContentNotAnObject", "number"))
	})

	t.Run("When constructing config from json string that isn't an object then we throw an error", func(t *testing.T) {
		_, err := ConfigFromJSONString("[3,4]", "")
		expectErrContains(t, err, getMessage("ConfigContentNotAnObject", "array"))
	})

	t.Run("When log_level is not a number or a string, then error", func(t *testing.T) {
		_, err := ConfigFromYAMLString("log_level: [1,2]", "")
		expectErrContains(t, err, getMessage("ConfigValueNotAValidEnumValue", "log_level",
			`["Error","Warn","Info","Debug","Fine",1,2,3,4,5]`, "[1,2]"))
	})
}

func TestConfigFromObjectErrors(t *testing.T) {
	shared := func(msgID string, args ...any) string {
		return engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, msgID, args...)
	}
	doesNotExist := filepath.Join(testDir, "doesNotExist")
	notAFolder := filepath.Join(testDir, "config.test.ts")
	cwdDoesNotExist := filepath.Join(packageRoot, "doesNotExist")
	packageJSON := filepath.Join(packageRoot, "package.json")
	logLevelValues := `["Error","Warn","Info","Debug","Fine",1,2,3,4,5]`
	severityValues := `["Critical","High","Moderate","Low","Info",1,2,3,4,5]`

	// Upstream cases with several expectations have one entry per
	// expectation under the same description.
	for _, tc := range []struct {
		description string
		object      string
		want        string
	}{
		{"When top level config has an unknown key, then we error",
			`{"doesNotExist": 3}`,
			shared("ConfigObjectContainsInvalidKey", "<TopLevel>", "doesNotExist",
				`["config_root","engines","ignores","log_folder","log_level","rules","suppressions"]`)},
		{"When engines value is not an object then we throw an error",
			`{"engines": ["oops"]}`,
			shared("ConfigValueMustBeOfType", "engines", "object", "array")},
		{"When engines.someEngine is not an object then we throw an error",
			`{"engines": {"someEngine": 3.2}}`,
			shared("ConfigValueMustBeOfType", "engines.someEngine", "object", "number")},
		{"When rules is not an object then we throw an error",
			`{"rules": 3}`,
			shared("ConfigValueMustBeOfType", "rules", "object", "number")},
		{"When rules.someEngine is not an object then we throw an error",
			`{"rules": {"someEngine": null}}`,
			shared("ConfigValueMustBeOfType", "rules.someEngine", "object", "null")},
		{"When rules.someEngine.someRule is not an object then we throw an error",
			`{"rules": {"someEngine": {"someRule": [1,2]}}}`,
			shared("ConfigValueMustBeOfType", "rules.someEngine.someRule", "object", "array")},
		{"When rules.someEngine.someRule contains an unknown key then we throw an error",
			`{"rules": {"someEngine": {"someRule": {"oops": 3, "tags": []}}}}`,
			shared("ConfigObjectContainsInvalidKey", "rules.someEngine.someRule", "oops", `["disabled","severity","tags"]`)},
		{"When the severity of a rule not a valid value then we throw an error",
			`{"rules": {"someEngine": {
				"goodSevRule1": {"severity": 3},
				"goodSevRule2": {"severity": "High"},
				"badSevRule": {"severity": 0}
			}}}`,
			shared("ConfigValueNotAValidSeverityLevel", "rules.someEngine.badSevRule.severity", severityValues, "0")},
		{"When the severity of a rule not a valid value then we throw an error",
			`{"rules": {"someEngine": {"badSevRule": {"severity": "oops"}}}}`,
			shared("ConfigValueNotAValidSeverityLevel", "rules.someEngine.badSevRule.severity", severityValues, `"oops"`)},
		{"When the tags of a rule is not a string array then we throw an error",
			`{"rules": {"someEngine": {
				"goodTagsRule1": {"tags": ["Recommended"]},
				"badTagsRule": {"tags": "oops"},
				"goodTagsRule2": {"tags": ["helloWorld", "great"]}
			}}}`,
			shared("ConfigValueMustBeOfType", "rules.someEngine.badTagsRule.tags", "array", "string")},
		{"When disabled is not a boolean value, then we throw an error",
			`{"rules": {"someEngine": {"someRule": {"disabled": "yes"}}}}`,
			shared("ConfigValueMustBeOfType", "rules.someEngine.someRule.disabled", "boolean", "string")},
		{"When disabled is not a boolean value, then we throw an error",
			`{"rules": {"someEngine": {"someRule": {"disabled": 1}}}}`,
			shared("ConfigValueMustBeOfType", "rules.someEngine.someRule.disabled", "boolean", "number")},
		{"When log_folder does not exist, then throw an error",
			`{"log_folder": ` + cfgQuote(doesNotExist) + `}`,
			shared("ConfigPathValueDoesNotExist", "log_folder", doesNotExist)},
		{"When log_folder is a file and not a folder, then throw an error",
			`{"log_folder": ` + cfgQuote(notAFolder) + `}`,
			shared("ConfigFolderValueMustNotBeFile", "log_folder", notAFolder)},
		{"When log_level is not a valid string, then error",
			`{"log_level": "warning"}`,
			getMessage("ConfigValueNotAValidEnumValue", "log_level", logLevelValues, `"warning"`)},
		{"When log_level is not a valid number, then error",
			`{"log_level": 0}`,
			getMessage("ConfigValueNotAValidEnumValue", "log_level", logLevelValues, "0")},
		{"[Security] When custom_engine_plugin_modules is provided, it is rejected as an invalid config key",
			`{"custom_engine_plugin_modules": ["./evil.js"]}`,
			"invalid key 'custom_engine_plugin_modules'"},
		{"[Security] When custom_engine_plugin_modules is provided, it is rejected as an invalid config key",
			`{"custom_engine_plugin_modules": []}`,
			"invalid key 'custom_engine_plugin_modules'"},
		{"When preserve_all_working_folders is not a boolean, then throw an error",
			`{"preserve_all_working_folders": 3}`,
			shared("ConfigValueMustBeOfType", "preserve_all_working_folders", "boolean", "number")},
		{"When preserve_all_working_folders is not a boolean, then throw an error",
			`{"preserve_all_working_folders": "abcd"}`,
			shared("ConfigValueMustBeOfType", "preserve_all_working_folders", "boolean", "string")},
		{"When preserve_all_working_folders is not a boolean, then throw an error",
			`{"preserve_all_working_folders": "true"}`,
			shared("ConfigValueMustBeOfType", "preserve_all_working_folders", "boolean", "string")},
		{"When supplied root_working_folder does not exist, then we error",
			`{"root_working_folder": ` + cfgQuote(cwdDoesNotExist) + `}`,
			shared("ConfigPathValueDoesNotExist", "root_working_folder", cwdDoesNotExist)},
		{"When supplied root_working_folder is a file instead of a folder, then we error",
			`{"root_working_folder": ` + cfgQuote(packageJSON) + `}`,
			shared("ConfigFolderValueMustNotBeFile", "root_working_folder", packageJSON)},
		{"When supplied config_root path does not exist, then we error",
			`{"config_root": ` + cfgQuote(cwdDoesNotExist) + `}`,
			shared("ConfigPathValueDoesNotExist", "config_root", cwdDoesNotExist)},
		{"When supplied config_root path is a file instead of a folder, then we error",
			`{"config_root": ` + cfgQuote(packageJSON) + `}`,
			shared("ConfigFolderValueMustNotBeFile", "config_root", packageJSON)},
		{"When supplied config_root path is a relative folder, then we error",
			`{"config_root": "test/test-data"}`,
			getMessage("ConfigPathValueMustBeAbsolute", "config_root", "test/test-data", filepath.Join(packageRoot, "test", "test-data"))},
		{"When engines.stubEngine1.disable_engine is not a boolean, then we error",
			`{"engines": {"stubEngine1": {"disable_engine": 5}}}`,
			shared("ConfigValueMustBeOfType", "engines.stubEngine1.disable_engine", "boolean", "number")},
	} {
		t.Run(tc.description, func(t *testing.T) {
			_, err := cfgFromJSONObject(tc.object)
			expectErrContains(t, err, tc.want)
		})
	}
}

func TestConfigDescription(t *testing.T) {
	t.Run("When getConfigDescription is called from default config, then it returns our expected description object", func(t *testing.T) {
		description := ConfigWithDefaults().ConfigDescription()
		cfgExpectEqual(t, "overview", description.Overview, getMessage("ConfigOverview"))
		field := func(name, valueType string, defaultValue any) ConfigFieldDescription {
			return ConfigFieldDescription{
				ConfigFieldDescription: engineapi.ConfigFieldDescription{
					Field:           name,
					DescriptionText: getMessage("ConfigFieldDescription_" + name),
					ValueType:       valueType,
					DefaultValue:    defaultValue,
				},
				WasSuppliedByUser: false,
			}
		}
		cfgExpectEqual(t, "field descriptions", description.FieldDescriptions, []ConfigFieldDescription{
			field("config_root", "string", nil),
			field("log_folder", "string", nil),
			field("log_level", "number", float64(LogLevelDebug)),
			field("rules", "object", engineapi.NewConfigObject()),
			field("engines", "object", engineapi.NewConfigObject()),
			field("ignores", "object", engineapi.ObjectOf("files", []any{})),
			field("suppressions", "object", engineapi.ObjectOf("disable_suppressions", false)),
		})
	})

	t.Run("When getConfigDescription is called from modified config, then it correctly sets wasSuppliedByUser fields", func(t *testing.T) {
		conf := cfgMustFromJSONObject(t, `{"config_root": `+cfgQuote(testDir)+`, "rules": {"someEngine": {"abc": {"severity": 2}}}}`)
		description := conf.ConfigDescription()
		cfgExpectEqual(t, "overview", description.Overview, getMessage("ConfigOverview"))
		for name, want := range map[string]bool{"config_root": true, "log_folder": false, "rules": true, "engines": false} {
			field, _ := description.Field(name)
			cfgExpectEqual(t, name+" wasSuppliedByUser", field.WasSuppliedByUser, want)
		}
	})

	t.Run("When getConfigDescription is called from modified config that contains null, then null is treated as if the config field was not supplied", func(t *testing.T) {
		description := cfgMustFromJSONObject(t, `{"rules": null, "engines": null}`).ConfigDescription()
		for _, name := range []string{"rules", "engines"} {
			field, _ := description.Field(name)
			cfgExpectEqual(t, name+" wasSuppliedByUser", field.WasSuppliedByUser, false)
		}
	})
}

func TestConfigIgnores(t *testing.T) {
	t.Run("When constructing config withDefaults then ignores has empty files array", func(t *testing.T) {
		cfgExpectEqual(t, "ignores", ConfigWithDefaults().Ignores(), Ignores{Files: []string{}})
	})

	t.Run("When constructing config with ignores.files array, then values are parsed correctly", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
ignores:
  files:
    - "src/*.cls"
    - "**/*.test.js"
    - "**/node_modules/**"
`)
		cfgExpectEqual(t, "ignores.files", conf.Ignores().Files, []string{"src/*.cls", "**/*.test.js", "**/node_modules/**"})
	})

	t.Run("When constructing config with empty ignores object, then files defaults to empty array", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
ignores: {}
`)
		cfgExpectEqual(t, "ignores", conf.Ignores(), Ignores{Files: []string{}})
	})

	t.Run("When constructing config with ignores.files as null, then files defaults to empty array", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
ignores:
  files: null
`)
		cfgExpectEqual(t, "ignores", conf.Ignores(), Ignores{Files: []string{}})
	})

	t.Run("When getConfigDescription is called, then ignores field is included", func(t *testing.T) {
		field, ok := ConfigWithDefaults().ConfigDescription().Field("ignores")
		if !ok {
			t.Fatal("expected an ignores field description")
		}
		cfgExpectEqual(t, "value type", field.ValueType, "object")
		cfgExpectEqual(t, "default value", cfgJSON(t, field.DefaultValue), `{"files":[]}`)
		cfgExpectEqual(t, "wasSuppliedByUser", field.WasSuppliedByUser, false)
	})

	t.Run("When getConfigDescription is called with ignores supplied, then wasSuppliedByUser is true", func(t *testing.T) {
		conf := cfgMustFromJSONObject(t, `{"ignores": {"files": ["**/*.test.js"]}}`)
		field, _ := conf.ConfigDescription().Field("ignores")
		cfgExpectEqual(t, "wasSuppliedByUser", field.WasSuppliedByUser, true)
	})

}

func TestConfigIgnoresValidGlobPatterns(t *testing.T) {
	for _, tc := range []struct {
		description string
		files       []string
	}{
		{"When ignores.files contains escaped brackets, they are not counted as unbalanced", []string{`**/\[special\].js`}},
		{"When ignores.files contains valid nested braces, they are accepted", []string{"**/*.{js,{ts,tsx}}"}},
		{"When ignores.files contains valid glob patterns, no error is thrown", []string{
			"src/*.cls", "**/*.test.js", "**/node_modules/**", "packages/*/dist/**", "**/*.{js,ts}", "**/[abc]*.js", "!(test)/**",
		}},
	} {
		t.Run(tc.description, func(t *testing.T) {
			files := make([]any, len(tc.files))
			for i, f := range tc.files {
				files[i] = f
			}
			conf, err := ConfigFromObject(engineapi.ObjectOf(FieldIgnores, engineapi.ObjectOf(FieldFiles, files)), "")
			mustNoErr(t, err)
			cfgExpectEqual(t, "ignores.files", conf.Ignores().Files, tc.files)
		})
	}
}

func TestConfigIgnoresErrors(t *testing.T) {
	shared := func(msgID string, args ...any) string {
		return engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, msgID, args...)
	}
	for _, tc := range []struct {
		description string
		object      string
		want        string
	}{
		{"When ignores is not an object then we throw an error",
			`{"ignores": "invalid"}`,
			shared("ConfigValueMustBeOfType", "ignores", "object", "string")},
		{"When ignores.files is not an array then we throw an error",
			`{"ignores": {"files": "invalid"}}`,
			shared("ConfigValueMustBeOfType", "ignores.files", "array", "string")},
		{"When ignores.files contains non-string values then we throw an error",
			`{"ignores": {"files": ["valid", 123]}}`,
			shared("ConfigValueMustBeOfType", "ignores.files[1]", "string", "number")},
		{"When ignores.files contains null value, then we throw an error",
			`{"ignores": {"files": [null, "valid.js"]}}`,
			shared("ConfigValueMustBeOfType", "ignores.files[0]", "string", "null")},
		{"When ignores contains unknown keys then we throw an error",
			`{"ignores": {"files": [], "unknownKey": "value"}}`,
			shared("ConfigObjectContainsInvalidKey", "ignores", "unknownKey", `["files"]`)},
		{"When ignores.files contains an empty string, then we throw an error",
			`{"ignores": {"files": [""]}}`,
			getMessage("InvalidGlobPatternEmpty", "ignores.files[0]")},
		{"When ignores.files contains a pattern with unclosed bracket, then we throw an error",
			`{"ignores": {"files": ["**/[abc"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[0]", "**/[abc", "unclosed bracket [")},
		{"When ignores.files contains a pattern with unmatched closing bracket, then we throw an error",
			`{"ignores": {"files": ["**/*.js]"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[0]", "**/*.js]", "unmatched closing bracket ]")},
		{"When ignores.files contains a pattern with unclosed brace, then we throw an error",
			`{"ignores": {"files": ["**/*.{js,ts"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[0]", "**/*.{js,ts", "unclosed brace {")},
		{"When ignores.files contains a pattern with unmatched closing brace, then we throw an error",
			`{"ignores": {"files": ["**/*.js}"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[0]", "**/*.js}", "unmatched closing brace }")},
		{"When ignores.files contains a pattern with unclosed parenthesis, then we throw an error",
			`{"ignores": {"files": ["**/!(test"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[0]", "**/!(test", "unclosed parenthesis (")},
		{"When ignores.files contains a pattern with unmatched closing parenthesis, then we throw an error",
			`{"ignores": {"files": ["**/*.js)"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[0]", "**/*.js)", "unmatched closing parenthesis )")},
		{"When the invalid pattern is in the middle of the array, the error reports correct index",
			`{"ignores": {"files": ["valid/*.js", "also-valid/**", "**/invalid{pattern"]}}`,
			getMessage("InvalidGlobPattern", "ignores.files[2]", "**/invalid{pattern", "unclosed brace {")},
	} {
		t.Run(tc.description, func(t *testing.T) {
			_, err := cfgFromJSONObject(tc.object)
			expectErrContains(t, err, tc.want)
		})
	}
}

func TestConfigBulkSuppressions(t *testing.T) {
	t.Run("When suppressions.disable_suppressions is set correctly, config is valid", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
suppressions:
  disable_suppressions: true
`)
		cfgExpectEqual(t, "disable_suppressions", conf.Suppressions().DisableSuppressions, true)
	})

	t.Run("When bulk suppressions are configured with valid values, config is valid", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
suppressions:
  disable_suppressions: false
  "src/file.js":
    - rule_selector: "eslint:no-console"
      max_suppressed_violations: 5
      reason: "Legacy code"
`)
		cfgExpectEqual(t, "bulk suppressions", conf.BulkSuppressions(), []BulkSuppressionEntry{{
			Path: "src/file.js",
			Rules: []BulkSuppressionRule{{
				RuleSelector:            "eslint:no-console",
				MaxSuppressedViolations: cfgFloat(5),
				Reason:                  "Legacy code",
			}},
		}})
	})

	t.Run("When max_suppressed_violations is null, config is valid", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
suppressions:
  "src/file.js":
    - rule_selector: "eslint:no-console"
      max_suppressed_violations: null
`)
		bulk := conf.BulkSuppressions()
		if len(bulk) != 1 || bulk[0].Path != "src/file.js" || len(bulk[0].Rules) != 1 {
			t.Fatalf("unexpected bulk suppressions: %#v", bulk)
		}
		if bulk[0].Rules[0].MaxSuppressedViolations != nil {
			t.Errorf("expected max_suppressed_violations to be null, got %v", *bulk[0].Rules[0].MaxSuppressedViolations)
		}
	})

	t.Run("When max_suppressed_violations is 0, config is valid", func(t *testing.T) {
		conf := cfgMustFromYAML(t, `
suppressions:
  "src/file.js":
    - rule_selector: "eslint:no-console"
      max_suppressed_violations: 0
`)
		bulk := conf.BulkSuppressions()
		if len(bulk) != 1 || bulk[0].Path != "src/file.js" || len(bulk[0].Rules) != 1 {
			t.Fatalf("unexpected bulk suppressions: %#v", bulk)
		}
		cfgExpectEqual(t, "max_suppressed_violations", bulk[0].Rules[0].MaxSuppressedViolations, cfgFloat(0))
	})
}

func TestConfigBulkSuppressionsErrors(t *testing.T) {
	for _, tc := range []struct {
		description string
		yaml        string
		object      string
		want        string
	}{
		{description: "When max_suppressed_violations is negative, then we throw an error",
			yaml: `
suppressions:
  "src/file.js":
    - rule_selector: "eslint:no-console"
      max_suppressed_violations: -1
`,
			want: "max_suppressed_violations must be a non-negative number"},
		{description: "When max_suppressed_violations is negative decimal, then we throw an error",
			yaml: `
suppressions:
  "src/utils/":
    - rule_selector: "pmd:UnusedMethod"
      max_suppressed_violations: -5.5
`,
			want: "max_suppressed_violations must be a non-negative number"},
		{description: "When max_suppressed_violations is a large negative number, then we throw an error",
			object: `{"suppressions": {"file.js": [{"rule_selector": "all", "max_suppressed_violations": -9999}]}}`,
			want:   "max_suppressed_violations must be a non-negative number"},
		{description: "When rule_selector is missing, then we throw an error",
			yaml: `
suppressions:
  "src/file.js":
    - max_suppressed_violations: 5
`,
			want: "rule_selector is required and must be a string"},
		{description: "When rule_selector is not a string, then we throw an error",
			object: `{"suppressions": {"file.js": [{"rule_selector": 123, "max_suppressed_violations": 5}]}}`,
			want:   "rule_selector is required and must be a string"},
		{description: "When max_suppressed_violations is not a number or null, then we throw an error",
			object: `{"suppressions": {"file.js": [{"rule_selector": "all", "max_suppressed_violations": "invalid"}]}}`,
			want:   "max_suppressed_violations must be a number or null"},
		{description: "When reason is not a string, then we throw an error",
			object: `{"suppressions": {"file.js": [{"rule_selector": "all", "max_suppressed_violations": 5, "reason": 123}]}}`,
			want:   "reason must be a string"},
		{description: "When bulk suppression rule is not an object, then we throw an error",
			object: `{"suppressions": {"file.js": ["invalid"]}}`,
			want:   "Expected an object"},
		{description: "When bulk suppression value for file is not an array, then we throw an error",
			object: `{"suppressions": {"file.js": {"rule_selector": "all"}}}`,
			want:   "must be of type 'array'"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			var err error
			if tc.yaml != "" {
				_, err = ConfigFromYAMLString(tc.yaml, "")
			} else {
				_, err = cfgFromJSONObject(tc.object)
			}
			expectErrContains(t, err, tc.want)
		})
	}
}
