package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Port of upstream test/lib/actions/ConfigAction.test.ts, with its stubs.

// ==== Config factories ====

func libCurrentDir(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// stubConfigActionConfigFactory returns its configuration, or reads the
// given config file with its config_root and log_folder placeholders
// replaced by null.
type stubConfigActionConfigFactory struct {
	t      testing.TB
	config *core.CodeAnalyzerConfig
}

func (f stubConfigActionConfigFactory) Create(configPath string, _ *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	if configPath == "" {
		if f.config == nil {
			return core.ConfigWithDefaults(), nil
		}
		return f.config, nil
	}
	contents := libReadFile(f.t, configPath)
	contents = strings.ReplaceAll(contents, "__DUMMY_CONFIG_ROOT__", "null")
	contents = strings.ReplaceAll(contents, "__DUMMY_LOG_FOLDER__", "null")
	return core.ConfigFromYAMLString(contents, libCurrentDir(f.t))
}

// stubAlternativeConfigFactory reads optional-input-config.yml with its
// placeholders replaced by its fields.
type stubAlternativeConfigFactory struct {
	t                       testing.TB
	dummyConfigRoot         string
	dummyLogFolder          string
	stub3DisableEngineValue bool
}

func stubNewAlternativeConfigFactory(t testing.TB) *stubAlternativeConfigFactory {
	return &stubAlternativeConfigFactory{t: t, dummyConfigRoot: "null", dummyLogFolder: "null", stub3DisableEngineValue: true}
}

func (f *stubAlternativeConfigFactory) Create(string, *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	contents := libReadFile(f.t, filepath.Join(libConfigActionExampleWorkspace(f.t), "optional-input-config.yml"))
	subField := "dummy"
	if f.dummyConfigRoot != "" && f.dummyConfigRoot != "null" {
		subField = filepath.Join(f.dummyConfigRoot, "optional-input-config.yml")
	}
	contents = strings.ReplaceAll(contents, "__DUMMY_CONFIG_ROOT__", f.dummyConfigRoot)
	contents = strings.ReplaceAll(contents, "__DUMMY_LOG_FOLDER__", f.dummyLogFolder)
	contents = strings.ReplaceAll(contents, "__STUB3_DISABLE_ENGINE_VALUE__", fmt.Sprint(f.stub3DisableEngineValue))
	contents = strings.ReplaceAll(contents, "__DUMMY_STUBENGINE2_SUBFIELD__", subField)
	return core.ConfigFromYAMLString(contents, libCurrentDir(f.t))
}

// stubDisabledRulesConfigFactory reads
// config-with-disabled-rules-and-ignores.yml with its placeholders replaced
// by null.
type stubDisabledRulesConfigFactory struct {
	t testing.TB
}

func (f stubDisabledRulesConfigFactory) Create(string, *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	contents := libReadFile(f.t, filepath.Join(libConfigActionExampleWorkspace(f.t), "config-with-disabled-rules-and-ignores.yml"))
	contents = strings.ReplaceAll(contents, "__DUMMY_CONFIG_ROOT__", "null")
	contents = strings.ReplaceAll(contents, "__DUMMY_LOG_FOLDER__", "null")
	return core.ConfigFromYAMLString(contents, libCurrentDir(f.t))
}

// ==== Engine plugins ====

// stubConfigActionPlugin is the StubEnginePlugin of upstream's
// ConfigAction test, with engines StubEngine1, StubEngine2 and StubEngine3.
type stubConfigActionPlugin struct{}

func (stubConfigActionPlugin) AvailableEngineNames() []string {
	return []string{"StubEngine1", "StubEngine2", "StubEngine3"}
}

func (stubConfigActionPlugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	switch engineName {
	case "StubEngine1":
		// Property2 is not described.
		return engineapi.ConfigDescription{
			Overview: "This is a generic overview for StubEngine1\nIt has multiple lines of text\nWhee!",
			FieldDescriptions: []engineapi.ConfigFieldDescription{
				{Field: "Property1", DescriptionText: "This is the description for Property1", ValueType: "string", DefaultValue: "default1"},
				{Field: "Property3", DescriptionText: "This is the description for Property3", ValueType: "string", DefaultValue: "default3"},
				{Field: "Property4", DescriptionText: "This is the description for Property4", ValueType: "object", DefaultValue: engineapi.ObjectOf("SubProperty1", 10, "SubProperty2", true)},
				{Field: "Property5", DescriptionText: "This is the description for Property5", ValueType: "array", DefaultValue: []any{"arr1", "arr2"}},
				{Field: "Property6", DescriptionText: "This is the description for Property6", ValueType: "string", DefaultValue: nil},
			},
		}
	case "StubEngine2":
		return engineapi.ConfigDescription{
			Overview: "Some overview for StubEngine2",
			FieldDescriptions: []engineapi.ConfigFieldDescription{
				{Field: "top_field", DescriptionText: "Some description for top_field", ValueType: "object", DefaultValue: engineapi.NewConfigObject()},
			},
		}
	}
	// StubEngine3 has no overview and no described fields.
	return engineapi.ConfigDescription{}
}

func libValidateStringElement(element any, fieldPath string) (any, error) {
	return engineapi.ValidateString(element, fieldPath, nil)
}

func (stubConfigActionPlugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	switch engineName {
	case "StubEngine1":
		config := engineapi.NewConfigObject()
		for _, field := range []struct{ key, defaultValue string }{{"Property1", "default1"}, {"Property2", "default2"}, {"Property3", "default3"}} {
			value, err := extractor.ExtractString(field.key, field.defaultValue, nil)
			if err != nil {
				return nil, err
			}
			config.Set(field.key, value)
		}
		property4, err := extractor.ExtractObject("Property4", engineapi.ObjectOf("SubProperty1", 10, "SubProperty2", true))
		if err != nil {
			return nil, err
		}
		config.Set("Property4", property4)
		property5, err := extractor.ExtractArray("Property5", libValidateStringElement, []any{"arr1", "arr2"})
		if err != nil {
			return nil, err
		}
		config.Set("Property5", property5)
		return config, nil
	case "StubEngine2", "StubEngine3":
		return extractor.Object(), nil
	}
	return nil, errors.New("Cannot configure unknown engine " + engineName)
}

func (stubConfigActionPlugin) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	switch engineName {
	case "StubEngine1":
		return &stubConfigActionEngine{name: engineName, version: "1.0.0", rules: []engineapi.RuleDescription{
			{Name: "Stub1Rule1", SeverityLevel: engineapi.SeverityInfo, Tags: []string{"Recommended", "CodeStyle"}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule2", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"CodeStyle"}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule3", SeverityLevel: engineapi.SeverityLow, Tags: []string{"BestPractices"}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule4", SeverityLevel: engineapi.SeverityHigh, Tags: []string{"CodeStyle"}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule5", SeverityLevel: engineapi.SeverityHigh, Tags: []string{"Recommended", "CodeStyle"}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule6", SeverityLevel: engineapi.SeverityLow, Tags: []string{"Recommended"}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule7", SeverityLevel: engineapi.SeverityModerate, Tags: []string{}, Description: "Generic description", ResourceURLs: []string{}},
			{Name: "Stub1Rule8", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended"}, Description: "Generic description", ResourceURLs: []string{}},
		}}, nil
	case "StubEngine2":
		return &stubConfigActionEngine{name: engineName, version: "1.0.2", rules: []engineapi.RuleDescription{
			{Name: "Stub2Rule1", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Security"}, Description: "Generic description", ResourceURLs: []string{}},
		}}, nil
	case "StubEngine3":
		return &stubConfigActionEngine{name: engineName, version: "1.0.3", rules: []engineapi.RuleDescription{
			{Name: "Stub3Rule1", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"CodeStyle"}, Description: "Generic description", ResourceURLs: []string{}},
		}}, nil
	}
	return nil, fmt.Errorf("No engine named %s", engineName)
}

// stubConfigActionEngine describes a fixed list of rules and finds no
// violations.
type stubConfigActionEngine struct {
	engineapi.EventEmitter
	name    string
	version string
	rules   []engineapi.RuleDescription
}

func (e *stubConfigActionEngine) Name() string { return e.name }

func (e *stubConfigActionEngine) EngineVersion(context.Context) (string, error) {
	return e.version, nil
}

func (e *stubConfigActionEngine) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return e.rules, nil
}

func (e *stubConfigActionEngine) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	return engineapi.EngineRunResults{}, nil
}

// stubWorkspaceAwarePlugin creates workspaceAwareEngine, which describes a
// rule for the base name of each targeted file.
type stubWorkspaceAwarePlugin struct{ stubBasePlugin }

func (stubWorkspaceAwarePlugin) AvailableEngineNames() []string {
	return []string{"workspaceAwareEngine"}
}

func (stubWorkspaceAwarePlugin) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	if engineName != "workspaceAwareEngine" {
		return nil, fmt.Errorf("no engine named %s", engineName)
	}
	return &stubWorkspaceAwareEngine{}, nil
}

type stubWorkspaceAwareEngine struct {
	engineapi.EventEmitter
}

func (e *stubWorkspaceAwareEngine) Name() string { return "workspaceAwareEngine" }

func (e *stubWorkspaceAwareEngine) EngineVersion(context.Context) (string, error) {
	return "1.0.0", nil
}

func (e *stubWorkspaceAwareEngine) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	if options.Workspace == nil {
		return nil, nil
	}
	files, err := options.Workspace.TargetedFiles()
	if err != nil {
		return nil, err
	}
	descriptions := make([]engineapi.RuleDescription, len(files))
	for i, file := range files {
		descriptions[i] = engineapi.RuleDescription{
			Name:          "ruleFor" + filepath.Base(file),
			SeverityLevel: engineapi.SeverityLow,
			Tags:          []string{"Recommended"},
			Description:   `Rule synthesized for target "` + file,
			ResourceURLs:  []string{"https://example.com/" + file},
		}
	}
	return descriptions, nil
}

func (e *stubWorkspaceAwareEngine) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	return engineapi.EngineRunResults{}, nil
}

// stubThrowingConfigPlugin fails to create the configuration of its
// engine.
type stubThrowingConfigPlugin struct{}

func (stubThrowingConfigPlugin) AvailableEngineNames() []string {
	return []string{"uncreatableEngine"}
}

func (stubThrowingConfigPlugin) DescribeEngineConfig(string) engineapi.ConfigDescription {
	return engineapi.ConfigDescription{
		Overview: "Some Overview",
		FieldDescriptions: []engineapi.ConfigFieldDescription{
			{Field: "someField", DescriptionText: "some description", ValueType: "string", DefaultValue: "someDefault"},
		},
	}
}

func (stubThrowingConfigPlugin) CreateEngineConfig(context.Context, string, *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return nil, errors.New("Error thrown by createEngineConfig")
}

func (stubThrowingConfigPlugin) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return nil, errors.New("Should not be called.")
}

// ==== Helpers ====

func libConfigActionExampleWorkspace(t testing.TB) string {
	return libTestdata(t, "fixtures", "example-workspaces", "ConfigAction.test.ts")
}

func libConfigActionGoldFile(t *testing.T, parts ...string) string {
	return libComparisonFile(t, append([]string{"actions", "ConfigAction.test.ts"}, parts...)...)
}

// libNewConfigDeps returns upstream's usual dependencies: the log events
// are shown on the display, and the configuration is shown as styled YAML.
func libNewConfigDeps(display *spyDisplay, configFactory ConfigFactory, pluginsFactory EnginePluginsFactory, withLogDisplayer bool) ConfigDependencies {
	var logListeners []LogEventListener
	if withLogDisplayer {
		logListeners = []LogEventListener{newLogEventDisplayer(display)}
	}
	return ConfigDependencies{
		actionBase: actionBase{
			ConfigFactory:    configFactory,
			PluginsFactory:   pluginsFactory,
			LogListeners:     logListeners,
			TelemetryEmitter: &spyTelemetryEmitter{},
			FileSystem:       stubNewFileSystem(),
		},
		ActionSummaryViewer: configActionSummaryViewer{actionSummaryViewer{display: display}},
		Viewer:              configStyledYAMLViewer{display: display},
	}
}

func libStubConfigPlugins() stubPluginsFactory {
	return func() []engineapi.EnginePlugin { return []engineapi.EnginePlugin{stubConfigActionPlugin{}} }
}

// libConfigRun holds the optional inputs of a config action run.
type libConfigRun struct {
	configFile             string
	workspace              []string
	target                 []string
	includeUnmodifiedRules bool
	noSuppressions         bool
}

// libRunConfigAction runs the action and returns the shown configuration
// without styling.
func libRunConfigAction(t *testing.T, deps ConfigDependencies, display *spyDisplay, selectors []string, run libConfigRun) string {
	t.Helper()
	input := ConfigInput{
		RuleSelector:           selectors,
		ConfigFile:             run.configFile,
		Workspace:              run.workspace,
		Target:                 run.target,
		IncludeUnmodifiedRules: run.includeUnmodifiedRules,
		NoSuppressions:         run.noSuppressions,
	}
	if err := executeConfig(context.Background(), deps, input); err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, event := range display.getDisplayEvents() {
		if strings.Contains(event.Data, "CODE ANALYZER CONFIGURATION") {
			shown = append(shown, event.Data)
		}
	}
	if len(shown) != 1 {
		return "Could Not Get Specific Output"
	}
	return stripANSIStyles(shown[0])
}

func libAssertNotContains(t *testing.T, actual, unexpected string) {
	t.Helper()
	if strings.Contains(actual, unexpected) {
		t.Errorf("output\n%s\ncontains\n%s", actual, unexpected)
	}
}

func libDerivablesAsDefaults(t *testing.T, prop string) string {
	defaults := core.ConfigWithDefaults()
	contents := libConfigActionGoldFile(t, "derivables-as-defaults", prop+".yml.goldfile")
	contents = strings.ReplaceAll(contents, "__DUMMY_CONFIG_ROOT__", jsonStringify(defaults.ConfigRoot()))
	return strings.ReplaceAll(contents, "__DUMMY_LOG_FOLDER__", jsonStringify(defaults.LogFolder()))
}

// libHeaderCommentCases are the cases that every kind of configuration
// shares: the top-level comments and the section comments.
func libHeaderCommentCases(t *testing.T, run func(t *testing.T) string) {
	for _, position := range []string{"start", "end"} {
		t.Run("Top-level "+position+" comment is correct", func(t *testing.T) {
			output := run(t)
			libAssertContains(t, output, libConfigActionGoldFile(t, "header-comments", "top-level-"+position+".yml.goldfile"))
		})
	}
	for _, section := range []string{"config_root", "log_folder", "log_level", "rules", "engines"} {
		t.Run("`"+section+"` section header-comment is correct", func(t *testing.T) {
			output := run(t)
			libAssertContains(t, output, libConfigActionGoldFile(t, "header-comments", section+"-section.yml.goldfile"))
		})
	}
}

// ==== Config Resolution ====

func TestConfigActionWithoutExistingConfig(t *testing.T) {
	newDeps := func() (ConfigDependencies, *spyDisplay) {
		display := spyNewDisplay(true)
		return libNewConfigDeps(display, stubConfigActionConfigFactory{t: t}, libStubConfigPlugins(), true), display
	}
	run := func(t *testing.T, selectors []string, options libConfigRun) string {
		deps, display := newDeps()
		return libRunConfigAction(t, deps, display, selectors, options)
	}

	libHeaderCommentCases(t, func(t *testing.T) string { return run(t, []string{"all"}, libConfigRun{}) })

	for _, prop := range []string{"config_root", "log_folder"} {
		t.Run("Derivable property "+prop+" is null, and derived value is in a comment", func(t *testing.T) {
			output := run(t, []string{"all"}, libConfigRun{})
			libAssertContains(t, output, libDerivablesAsDefaults(t, prop))
		})
	}

	t.Run("When not including unmodified rules, then selected rules are not present", func(t *testing.T) {
		output := run(t, []string{"CodeStyle"}, libConfigRun{})
		libAssertNotContains(t, output, libConfigActionGoldFile(t, "default-configurations", "Stub1Rule1.yml.goldfile"))
		libAssertContains(t, output, libConfigActionGoldFile(t, "default-configurations", "rulesSectionWithNoModifications.yml.goldfile"))
	})

	// One rule is checked; the others are formatted the same way.
	t.Run("When including unmodified rules, then selected rules are present and uncommented", func(t *testing.T) {
		output := run(t, []string{"CodeStyle"}, libConfigRun{includeUnmodifiedRules: true})
		libAssertContains(t, output, libConfigActionGoldFile(t, "default-configurations", "Stub1Rule1.yml.goldfile"))
	})

	t.Run("Unselected rules are absent", func(t *testing.T) {
		output := run(t, []string{"CodeStyle"}, libConfigRun{})
		libAssertNotContains(t, output, "Stub1Rule3")
	})

	t.Run("Engines for selected rules use their default configuration", func(t *testing.T) {
		output := run(t, []string{"CodeStyle"}, libConfigRun{})
		libAssertContains(t, output, libConfigActionGoldFile(t, "default-configurations", "StubEngine1.yml.goldfile"))
	})

	t.Run("Engines for unselected rules have no configuration", func(t *testing.T) {
		output := run(t, []string{"CodeStyle"}, libConfigRun{})
		libAssertNotContains(t, output, "StubEngine2")
	})

	t.Run("Edge case: When no rules are selected, `rules` and `engines` sections are commented empty objects", func(t *testing.T) {
		output := run(t, []string{"NoRuleHasThisTag"}, libConfigRun{})
		libAssertContains(t, output, "rules: {} # Empty object used because rule selection returned no rules")
		libAssertContains(t, output, "engines: {} # Empty object used because rule selection returned no rules")
	})

	t.Run("Edge case: When including unmodified rules and a selected rule has no tags by default, `tags` is an empty array with no comment", func(t *testing.T) {
		output := run(t, []string{"Stub1Rule7"}, libConfigRun{includeUnmodifiedRules: true})
		libAssertContains(t, output, libConfigActionGoldFile(t, "default-configurations", "Stub1Rule7.yml.goldfile"))
	})
}

func TestConfigActionWithExistingConfig(t *testing.T) {
	type fixture struct {
		display       *spyDisplay
		configFactory *stubAlternativeConfigFactory
		deps          ConfigDependencies
	}
	newFixture := func(t *testing.T) *fixture {
		display := spyNewDisplay(true)
		configFactory := stubNewAlternativeConfigFactory(t)
		return &fixture{display: display, configFactory: configFactory, deps: libNewConfigDeps(display, configFactory, libStubConfigPlugins(), true)}
	}
	run := func(t *testing.T, f *fixture, selectors []string, options libConfigRun) string {
		return libRunConfigAction(t, f.deps, f.display, selectors, options)
	}

	libHeaderCommentCases(t, func(t *testing.T) string { return run(t, newFixture(t), []string{"all"}, libConfigRun{}) })

	for _, prop := range []string{"config_root", "log_folder"} {
		t.Run("If derivable property "+prop+" is explicitly null, then output is null and derived value is in a comment", func(t *testing.T) {
			output := run(t, newFixture(t), []string{"all"}, libConfigRun{})
			libAssertContains(t, output, libDerivablesAsDefaults(t, prop))
		})
	}

	for _, prop := range []string{"config_root", "log_folder"} {
		t.Run("If derivable property "+prop+" is explicitly its default value, then output is null and derived value is in a comment", func(t *testing.T) {
			f := newFixture(t)
			defaults := core.ConfigWithDefaults()
			f.configFactory.dummyConfigRoot = defaults.ConfigRoot()
			f.configFactory.dummyLogFolder = defaults.LogFolder()

			output := run(t, f, []string{"all"}, libConfigRun{})

			libAssertContains(t, output, libDerivablesAsDefaults(t, prop))
		})
	}

	for _, prop := range []string{"config_root", "log_folder"} {
		t.Run("When derivable property "+prop+" input is non-null and non-default, it is rendered as-is", func(t *testing.T) {
			f := newFixture(t)
			// The folder is made as upstream makes it.  The names of
			// t.TempDir folders are longer than the 80 columns after which
			// js-yaml writes a string in the folded style.
			nonDefaultFolder, err := os.MkdirTemp("", "my-temp-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(nonDefaultFolder) })
			f.configFactory.dummyConfigRoot = nonDefaultFolder
			f.configFactory.dummyLogFolder = nonDefaultFolder

			output := run(t, f, []string{"all"}, libConfigRun{})

			expected := libConfigActionGoldFile(t, "derivables-as-non-defaults", prop+".yml.goldfile")
			expected = strings.Replace(expected, "__DUMMY_CONFIG_ROOT__", nonDefaultFolder, 1)
			expected = strings.Replace(expected, "__DUMMY_LOG_FOLDER__", nonDefaultFolder, 1)
			expected = strings.Replace(expected, "__DUMMY_DEFAULT_CONFIG_ROOT__", "null", 1)
			expected = strings.Replace(expected, "__DUMMY_DEFAULT_LOG_FOLDER__", "null", 1)
			libAssertContains(t, output, expected)
		})
	}

	t.Run("When using non-default logLevel, it shows the change", func(t *testing.T) {
		f := newFixture(t)
		config, err := core.ConfigFromObject(engineapi.ObjectOf("log_level", "warn"), "")
		if err != nil {
			t.Fatal(err)
		}
		f.deps.ConfigFactory = stubConfigActionConfigFactory{t: t, config: config}

		output := run(t, f, []string{"all"}, libConfigRun{})

		libAssertContains(t, output, "log_level: 2 # Modified from: 4")
	})

	for _, c := range []struct{ overrideStatus, commentStatus, ruleName string }{
		{"overridden tags", "comment indicating original values", "Stub1Rule1"},
		{"overridden severity", "comment indicating original values", "Stub1Rule2"},
		{"overridden tags and severity", "comment indicating original values", "Stub1Rule3"},
		{"no overrides", "no comment", "Stub1Rule4"},
	} {
		t.Run("When including unmodified rule settings, selected and enabled rules with "+c.overrideStatus+" are present with "+c.commentStatus, func(t *testing.T) {
			output := run(t, newFixture(t), []string{"CodeStyle"}, libConfigRun{includeUnmodifiedRules: true})
			libAssertContains(t, output, libConfigActionGoldFile(t, "override-configurations", c.ruleName+".yml.goldfile"))
		})
	}

	for _, c := range []struct{ overrideStatus, commentStatus, ruleName string }{
		{"overridden tags", "comment indicating original values", "Stub1Rule1"},
		{"overridden severity", "comment indicating original values", "Stub1Rule2"},
		{"overridden tags and severity", "comment indicating original values", "Stub1Rule3"},
	} {
		t.Run("When not including unmodified rule settings, selected and enabled rules with "+c.overrideStatus+" are present with "+c.commentStatus, func(t *testing.T) {
			output := run(t, newFixture(t), []string{"CodeStyle"}, libConfigRun{})
			libAssertContains(t, output, libConfigActionGoldFile(t, "override-configurations-only-modifications", c.ruleName+".yml.goldfile"))
		})
	}

	for _, c := range []struct{ ruleType, ruleName string }{
		{"Overridden and unselected rules", "Stub1Rule5"},
		{"Non-overridden and unselected rules", "Stub1Rule6"},
		{"Selected rules on disabled engines", "Stub3Rule1"},
	} {
		t.Run(c.ruleType+" are absent", func(t *testing.T) {
			output := run(t, newFixture(t), []string{"CodeStyle"}, libConfigRun{})
			libAssertNotContains(t, output, c.ruleName)
		})
	}

	t.Run("Engines for selected rules use their existing configuration", func(t *testing.T) {
		output := run(t, newFixture(t), []string{"CodeStyle"}, libConfigRun{})
		libAssertContains(t, output, libConfigActionGoldFile(t, "override-configurations", "StubEngine1.yml.goldfile"))
	})

	t.Run("Engines for unselected rules have no configuration", func(t *testing.T) {
		output := run(t, newFixture(t), []string{"CodeStyle"}, libConfigRun{})
		libAssertNotContains(t, output, "StubEngine2")
	})

	t.Run("Disabled engines with selected rules use their configuration", func(t *testing.T) {
		output := run(t, newFixture(t), []string{"CodeStyle"}, libConfigRun{})
		libAssertContains(t, output, libConfigActionGoldFile(t, "override-configurations", "StubEngine3.yml.goldfile"))
	})

	t.Run("Edge Case: When all engines are enabled and no rules are selected, `rules` and `engines` sections are commented empty objects", func(t *testing.T) {
		f := newFixture(t)
		f.configFactory.stub3DisableEngineValue = false

		output := run(t, f, []string{"NoRuleHasThisTag"}, libConfigRun{})

		libAssertContains(t, output, "rules: {} # Empty object used because rule selection returned no rules")
		libAssertContains(t, output, "engines: {} # Empty object used because rule selection returned no rules")
	})

	t.Run("Edge Case: When an engine is disabled and no rules are selected, `rules` is empty but `engines` still contains the disable_engine flag", func(t *testing.T) {
		f := newFixture(t)
		f.configFactory.stub3DisableEngineValue = true

		output := run(t, f, []string{"NoRuleHasThisTag"}, libConfigRun{})

		libAssertContains(t, output, "rules: {} # Empty object used because rule selection returned no rules")
		libAssertContains(t, output, "disable_engine: true # Modified from: false")
	})

	throwingCases := []struct {
		name          string
		disableEngine bool
		selector      string
	}{
		{"Edge Case: When plugin throws error when attempting to create engine config but engine is disabled, then do not error", true, "NoRuleHasThisTag"},
		{"Edge Case: When plugin throws error when attempting to create engine config, but engine is enabled, then issue error log but continue with whatever is in the users config for that engine", false, "uncreatableEngine"},
	}
	for _, c := range throwingCases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.deps.PluginsFactory = stubPluginsFactory(func() []engineapi.EnginePlugin {
				return []engineapi.EnginePlugin{stubThrowingConfigPlugin{}}
			})
			config, err := core.ConfigFromObject(engineapi.ObjectOf("engines", engineapi.ObjectOf(
				"uncreatableEngine", engineapi.ObjectOf("disable_engine", c.disableEngine, "someField", "some non default value"))), "")
			if err != nil {
				t.Fatal(err)
			}
			f.deps.ConfigFactory = stubConfigActionConfigFactory{t: t, config: config}

			output := run(t, f, []string{c.selector}, libConfigRun{})

			var errorEvents []spyDisplayEvent
			for _, event := range f.display.getDisplayEvents() {
				if event.Type == spyEventError {
					errorEvents = append(errorEvents, event)
				}
			}
			if c.disableEngine {
				if len(errorEvents) != 0 {
					t.Errorf("got error events %v", errorEvents)
				}
				libAssertContains(t, output, "disable_engine: true # Modified from: false")
			} else {
				if len(errorEvents) != 1 {
					t.Fatalf("got error events %v, want 1", errorEvents)
				}
				libAssertContains(t, errorEvents[0].Data, "Error thrown by createEngineConfig")
				libAssertContains(t, output, "disable_engine: false")
			}
			libAssertContains(t, output, `someField: some non default value # Modified from: "someDefault"`)
		})
	}

	for _, c := range []struct{ overrideStatus, commentStatus, ruleName string }{
		{"via override", "there is a comment", "Stub1Rule7"},
		{"by default", "there is no comment", "Stub1Rule8"},
	} {
		t.Run("Edge Case: When including unmodified rule settings and selected rule has no tags "+c.overrideStatus+", `tags` is an empty array and "+c.commentStatus, func(t *testing.T) {
			output := run(t, newFixture(t), []string{c.ruleName}, libConfigRun{includeUnmodifiedRules: true})
			libAssertContains(t, output, libConfigActionGoldFile(t, "override-configurations", c.ruleName+".yml.goldfile"))
		})
	}

	t.Run("If config is provided with relative path to config_root, then it remains relative in config output even though core makes it absolute for engines", func(t *testing.T) {
		f := newFixture(t)
		f.configFactory.dummyConfigRoot = libConfigActionExampleWorkspace(t)

		output := run(t, f, []string{"Stub2Rule1"}, libConfigRun{})

		libAssertContains(t, output, libConfigActionGoldFile(t, "override-configurations", "StubEngine2_forConfigWithRelativePathScenario.yml.goldfile"))
	})
}

func TestConfigActionWithDisabledRulesAndIgnores(t *testing.T) {
	run := func(t *testing.T, includeUnmodifiedRules bool) string {
		display := spyNewDisplay(true)
		deps := libNewConfigDeps(display, stubDisabledRulesConfigFactory{t: t}, libStubConfigPlugins(), true)
		return libRunConfigAction(t, deps, display, []string{"all"}, libConfigRun{includeUnmodifiedRules: includeUnmodifiedRules})
	}
	assertIgnores := func(t *testing.T, output string) {
		t.Helper()
		for _, expected := range []string{"ignores:", "files:", "**/node_modules/**", "**/*.test.js"} {
			libAssertContains(t, output, expected)
		}
	}

	t.Run("Ignores section is preserved in output", func(t *testing.T) {
		assertIgnores(t, run(t, false))
	})

	t.Run("Disabled: true rules are preserved with helpful comment", func(t *testing.T) {
		output := run(t, false)
		libAssertContains(t, output, `"Stub1Rule2"`)
		libAssertContains(t, output, "disabled: true # Modified from: false")
		libAssertContains(t, output, `"Stub1Rule3"`)
	})

	t.Run("Disabled: false is preserved when explicitly set", func(t *testing.T) {
		output := run(t, false)
		libAssertContains(t, output, `"Stub1Rule1"`)
		libAssertContains(t, output, "disabled: false")
	})

	t.Run("Disabled rules with other overrides preserve all properties", func(t *testing.T) {
		output := run(t, false)
		// Stub1Rule3 overrides severity, tags and disabled; "high" is 2.
		for _, expected := range []string{`"Stub1Rule3"`, "severity: 2", "tags:", "- CodeStyle", "disabled: true"} {
			libAssertContains(t, output, expected)
		}
	})

	t.Run("When including unmodified rules, disabled rules are still preserved", func(t *testing.T) {
		output := run(t, true)
		for _, expected := range []string{`"Stub1Rule2"`, "disabled: true # Modified from: false", `"Stub1Rule3"`, "disabled: true"} {
			libAssertContains(t, output, expected)
		}
	})

	t.Run("When including unmodified rules, ignores section is still preserved", func(t *testing.T) {
		assertIgnores(t, run(t, true))
	})
}

// ==== Suppressions handling ====

func TestConfigActionSuppressionsHandling(t *testing.T) {
	configFileWithSuppressions := libTestdata(t, "fixtures", "valid-configs", "config-with-suppressions.yml")
	configFileWithDefaultSuppressions := filepath.Join(libConfigActionExampleWorkspace(t), "config-with-default-suppressions.yml")
	configFileWithDisabledSuppressions := filepath.Join(libConfigActionExampleWorkspace(t), "config-with-disabled-suppressions.yml")
	run := func(t *testing.T, configFile string, noSuppressions bool) string {
		display := spyNewDisplay(true)
		deps := libNewConfigDeps(display, stubConfigActionConfigFactory{t: t}, libStubConfigPlugins(), true)
		return libRunConfigAction(t, deps, display, []string{"all"}, libConfigRun{configFile: configFile, noSuppressions: noSuppressions})
	}
	suppressionsLine := func(t *testing.T, output string) string {
		t.Helper()
		for _, line := range strings.Split(output, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "suppressions:") {
				return line
			}
		}
		t.Fatalf("no suppressions line in\n%s", output)
		return ""
	}

	t.Run("By default, suppressions are included in the output", func(t *testing.T) {
		libAssertContains(t, run(t, configFileWithSuppressions, false), "suppressions:")
	})

	t.Run("When --no-suppressions is specified, suppressions are excluded from output", func(t *testing.T) {
		libAssertNotContains(t, run(t, configFileWithSuppressions, true), "suppressions:")
	})

	t.Run("When no suppressions exist in config, suppressions section is still shown by default", func(t *testing.T) {
		// The default is shown: disable_suppressions: false.
		libAssertContains(t, run(t, "", false), "suppressions:")
	})

	t.Run("When --no-suppressions is specified and no suppressions exist, suppressions section is not shown", func(t *testing.T) {
		libAssertNotContains(t, run(t, "", true), "suppressions:")
	})

	t.Run("Config with default suppressions includes suppressions section by default", func(t *testing.T) {
		output := run(t, configFileWithDefaultSuppressions, false)
		libAssertContains(t, output, "suppressions:")
		libAssertContains(t, output, "disable_suppressions: false")
	})

	t.Run("Config with default suppressions excludes suppressions section when --no-suppressions is specified", func(t *testing.T) {
		output := run(t, configFileWithDefaultSuppressions, true)
		libAssertNotContains(t, output, "suppressions:")
		libAssertNotContains(t, output, "disable_suppressions")
	})

	t.Run("Config with disabled suppressions includes suppressions section by default", func(t *testing.T) {
		output := run(t, configFileWithDisabledSuppressions, false)
		libAssertContains(t, output, "suppressions:")
		libAssertContains(t, output, "disable_suppressions: true")
	})

	t.Run("Config with disabled suppressions excludes suppressions section when --no-suppressions is specified", func(t *testing.T) {
		output := run(t, configFileWithDisabledSuppressions, true)
		libAssertNotContains(t, output, "suppressions:")
		libAssertNotContains(t, output, "disable_suppressions")
	})

	t.Run("Bulk suppressions are output as direct children without bulk_suppressions wrapper", func(t *testing.T) {
		output := run(t, configFileWithSuppressions, false)
		libAssertContains(t, output, "suppressions:")
		libAssertNotContains(t, output, "bulk_suppressions:")
		// The file paths are children of suppressions, indented by 2 spaces.
		if !regexp.MustCompile(`(?m)suppressions:\s*\n\s{2}[\w\-./]+:`).MatchString(output) {
			t.Errorf("file paths are not direct children of suppressions in\n%s", output)
		}
	})

	// disable_suppressions has its default value, false, in this file.
	t.Run("Bulk suppressions without disable_suppressions do not show Modified from comment", func(t *testing.T) {
		libAssertNotContains(t, suppressionsLine(t, run(t, configFileWithSuppressions, false)), "Modified from")
	})

	t.Run("Suppressions with disable_suppressions true shows Modified from comment", func(t *testing.T) {
		libAssertContains(t, suppressionsLine(t, run(t, configFileWithDisabledSuppressions, false)), "Modified from")
	})

	t.Run("Suppressions output includes updated description for inline and bulk suppressions", func(t *testing.T) {
		output := run(t, configFileWithSuppressions, false)
		libAssertContains(t, output, "Configuration for inline and bulk suppressions")
		libAssertContains(t, output, "{file_path}: Array of bulk suppression rules")
	})
}

// ==== Target/Workspace resolution ====

func TestConfigActionTargetAndWorkspaceResolution(t *testing.T) {
	baseDir := libTestdata(t, "fixtures", "example-workspaces", "workspace-with-misc-files")
	cases := []struct {
		name      string
		workspace []string
		target    []string
	}{
		{"a workspace is applied to the config", []string{filepath.Join(baseDir, "package.json"), filepath.Join(baseDir, "README.md")}, nil},
		{"a target further narrows the explicitly defined workspace", []string{"."}, []string{"package.json", "README.md"}},
		{"a target further narrows an implicitly defined workspace", nil, []string{"package.json", "README.md"}},
	}
	for _, c := range cases {
		t.Run("When "+c.name+", only the relevant rules are returned", func(t *testing.T) {
			t.Chdir(baseDir)
			display := spyNewDisplay(true)
			plugins := stubPluginsFactory(func() []engineapi.EnginePlugin { return []engineapi.EnginePlugin{stubWorkspaceAwarePlugin{}} })
			deps := libNewConfigDeps(display, stubConfigActionConfigFactory{t: t}, plugins, true)

			output := libRunConfigAction(t, deps, display, []string{"all"}, libConfigRun{workspace: c.workspace, target: c.target, includeUnmodifiedRules: true})

			libAssertContains(t, output, libConfigActionGoldFile(t, "workspace-resolution", "workspaceAwareRules.yml.goldfile"))
		})
	}
}

// ==== File Creation ====

func TestConfigActionFileCreation(t *testing.T) {
	cases := []struct {
		name            string
		writeSucceeds   bool
		viewerCallCount int
	}{
		{"If a file is created, then the ConfigViewer is unused", true, 0},
		{"If a file is specified by not created, then the ConfigViewer is used", false, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			display := spyNewDisplay(true)
			deps := libNewConfigDeps(display, stubConfigActionConfigFactory{t: t}, libStubConfigPlugins(), false)
			writer := spyNewConfigWriter(c.writeSucceeds)
			deps.Writer = writer
			viewer := &spyConfigViewer{}
			deps.Viewer = viewer

			libRunConfigAction(t, deps, display, []string{"all"}, libConfigRun{})

			if len(writer.callHistory) != 1 {
				t.Errorf("writer called %d times, want 1", len(writer.callHistory))
			}
			if len(viewer.callHistory) != c.viewerCallCount {
				t.Errorf("viewer called %d times, want %d", len(viewer.callHistory), c.viewerCallCount)
			}
		})
	}
}

// ==== Summary generation ====

func TestConfigActionSummaryGeneration(t *testing.T) {
	runSummary := func(t *testing.T, writer ConfigWriter, outfile string) string {
		display := spyNewDisplay(true)
		deps := libNewConfigDeps(display, stubConfigActionConfigFactory{t: t}, libStubConfigPlugins(), false)
		deps.Writer = writer
		if err := executeConfig(context.Background(), deps, ConfigInput{RuleSelector: []string{"all"}, OutputFile: outfile}); err != nil {
			t.Fatal(err)
		}
		return libJoinedLogEvents(display.getDisplayEvents())
	}

	t.Run("When an Outfile is created, it is mentioned by the Summarizer", func(t *testing.T) {
		displayed := runSummary(t, spyNewConfigWriter(true), "out-config.yml")

		libAssertContains(t, displayed, libConfigActionGoldFile(t, "action-summaries", "pre-execution-summary.txt.goldfile"))
		libAssertContains(t, displayed, libConfigActionGoldFile(t, "action-summaries", "outfile-created.txt.goldfile"))
	})

	cases := []struct {
		name    string
		writer  ConfigWriter
		outfile string
	}{
		{"an Outfile is specified but not written", spyNewConfigWriter(false), "out-config.yml"},
		{"an Outfile is not specified at all", nil, ""},
	}
	for _, c := range cases {
		t.Run("When "+c.name+", the Summarizer mentions no outfile", func(t *testing.T) {
			displayed := runSummary(t, c.writer, c.outfile)

			libAssertContains(t, displayed, libConfigActionGoldFile(t, "action-summaries", "pre-execution-summary.txt.goldfile"))
			libAssertContains(t, displayed, libConfigActionGoldFile(t, "action-summaries", "no-outfile-created.txt.goldfile"))
		})
	}
}
