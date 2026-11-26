package core

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/add-engines.test.ts.

// caAddEnginesFixture holds the state of the upstream beforeEach.
type caAddEnginesFixture struct {
	ctx       context.Context
	analyzer  *CodeAnalyzer
	logEvents *eventRecorder
}

func caNewAddEnginesFixture(t *testing.T) *caAddEnginesFixture {
	t.Helper()
	f := &caAddEnginesFixture{ctx: context.Background()}
	f.analyzer = caCreateAnalyzerForAddEngines(ConfigWithDefaults())
	f.logEvents = recordEvents(f.analyzer, EventTypeLog)
	return f
}

func caCreateAnalyzerForAddEngines(config *CodeAnalyzerConfig) *CodeAnalyzer {
	analyzer := NewCodeAnalyzerWithFileSystem(config, newFakeFileSystem())
	analyzer.SetUniqueIDGenerator(fixedUniqueIDGenerator{})
	return analyzer
}

func caConfigFromFile(t *testing.T, name string) *CodeAnalyzerConfig {
	t.Helper()
	config, err := ConfigFromFile(filepath.Join(testDir, "test-data", name))
	mustNoErr(t, err)
	return config
}

func caLogEventsOfLevel(level LogLevel, events []LogEvent) []LogEvent {
	var result []LogEvent
	for _, e := range events {
		if e.LogLevel == level {
			result = append(result, e)
		}
	}
	return result
}

func caSortedEngineNames(analyzer *CodeAnalyzer) []string {
	names := analyzer.EngineNames()
	sort.Strings(names)
	return names
}

func caEngineConfig(t *testing.T, analyzer *CodeAnalyzer, engineName string) *engineapi.ConfigObject {
	t.Helper()
	config, err := analyzer.EngineConfig(engineName)
	mustNoErr(t, err)
	return config
}

func caFieldDescription(field, descriptionText, valueType string, defaultValue any, wasSuppliedByUser bool) ConfigFieldDescription {
	return ConfigFieldDescription{
		ConfigFieldDescription: engineapi.ConfigFieldDescription{
			Field:           field,
			DescriptionText: descriptionText,
			ValueType:       valueType,
			DefaultValue:    defaultValue,
		},
		WasSuppliedByUser: wasSuppliedByUser,
	}
}

func caExpectConfigDescription(t *testing.T, actual, expected ConfigDescription) {
	t.Helper()
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("config description differs:\nactual:   %+v\nexpected: %+v", actual, expected)
	}
}

func TestAddEngines(t *testing.T) {
	defaultConfigRoot := packageRoot
	testDataDir := filepath.Join(testDir, "test-data")

	t.Run("When adding engine plugin then all its engines are correctly added", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		plugin := newStubEnginePlugin()
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, plugin))

		caExpectStrings(t, caSortedEngineNames(f.analyzer), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		for _, engineName := range []string{"stubEngine1", "stubEngine2", "stubEngine3"} {
			if name := plugin.getCreatedEngine(engineName).Name(); name != engineName {
				t.Errorf("engine name = %q, expected %q", name, engineName)
			}
			caExpectPlainEqual(t, caEngineConfig(t, f.analyzer, engineName), map[string]any{
				"disable_engine": false,
				"engine_name":    engineName,
				"config_root":    defaultConfigRoot,
			})
		}
	})

	t.Run("When adding engine plugin using non-default config then engines are correctly added with engine specific configurations", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		f.analyzer = caCreateAnalyzerForAddEngines(caConfigFromFile(t, "sample-config-02b.Yml"))
		plugin := newStubEnginePlugin()
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, plugin))

		caExpectStrings(t, caSortedEngineNames(f.analyzer), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		if name := plugin.getCreatedEngine("stubEngine1").Name(); name != "stubEngine1" {
			t.Errorf("engine name = %q", name)
		}
		caExpectPlainEqual(t, caEngineConfig(t, f.analyzer, "stubEngine1"), map[string]any{
			"disable_engine": false,
			"miscSetting1":   true,
			"miscSetting2": map[string]any{
				"miscSetting2A": float64(3),
				"miscSetting2B": []any{"hello", "world"},
			},
			"config_root": testDataDir,
			"engine_name": "stubEngine1",
		})
		for _, engineName := range []string{"stubEngine2", "stubEngine3"} {
			if name := plugin.getCreatedEngine(engineName).Name(); name != engineName {
				t.Errorf("engine name = %q, expected %q", name, engineName)
			}
			caExpectPlainEqual(t, caEngineConfig(t, f.analyzer, engineName), map[string]any{
				"disable_engine": false,
				"engine_name":    engineName,
				"config_root":    testDataDir,
			})
		}
	})

	t.Run("(Forward Compatibility) When addEnginePlugin receives a plugin with a future api version then cast down to current api version", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newFutureEnginePlugin()))

		warnEvents := caLogEventsOfLevel(LogLevelWarn, f.logEvents.logEvents())
		if len(warnEvents) != 1 {
			t.Fatalf("%d warn events", len(warnEvents))
		}
		if expected := getMessage("EngineFromFutureApiDetected", 99, `"future"`, 1); warnEvents[0].Message != expected {
			t.Errorf("message = %q, expected %q", warnEvents[0].Message, expected)
		}
		caExpectStrings(t, f.analyzer.EngineNames(), []string{"future"})
	})

	t.Run("Attempt to add duplicate engines emits error log line but continues without adding the engines", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))

		errorEvents := caLogEventsOfLevel(LogLevelError, f.logEvents.logEvents())
		if len(errorEvents) != 3 {
			t.Fatalf("%d error events", len(errorEvents))
		}
		for i, engineName := range []string{"stubEngine1", "stubEngine2", "stubEngine3"} {
			if expected := getMessage("DuplicateEngine", engineName); errorEvents[i].Message != expected {
				t.Errorf("message %d = %q, expected %q", i, errorEvents[i].Message, expected)
			}
		}
		caExpectStrings(t, caSortedEngineNames(f.analyzer), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
	})

	t.Run("When plugin returns engine that contradicts the plugin availableEngineNames method, then we emit error log line and skip that engine", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newContradictingEnginePlugin()))

		errorEvents := caLogEventsOfLevel(LogLevelError, f.logEvents.logEvents())
		if len(errorEvents) != 1 {
			t.Fatalf("%d error events", len(errorEvents))
		}
		if expected := getMessage("EngineNameContradiction", "stubEngine1", "stubEngine2"); errorEvents[0].Message != expected {
			t.Errorf("message = %q, expected %q", errorEvents[0].Message, expected)
		}
		caExpectStrings(t, caSortedEngineNames(f.analyzer), []string{})
	})

	t.Run("When plugin throws error during getAvailableEngineNames, then we throw an exception", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		err := f.analyzer.AddEnginePlugin(f.ctx, throwingPlugin1{})
		expectErrContains(t, err, getMessage("PluginErrorFromGetAvailableEngineNames", "SomeErrorFromGetAvailableEngineNames"))
	})

	throwingCases := []struct {
		plugin    engineapi.EnginePlugin
		msg       string
		caseLabel string
	}{
		{throwingPlugin2{}, "SomeErrorFromDescribeEngineConfig", "describeEngineConfig"},
		{throwingPlugin3{}, "SomeErrorFromCreateEngineConfig", "createEngineConfig"},
		{throwingPlugin4{}, "SomeErrorFromCreateEngine", "createEngine"},
	}
	for _, tc := range throwingCases {
		t.Run("When plugin throws error during "+tc.caseLabel+", then we emit error log line and skip that engine", func(t *testing.T) {
			f := caNewAddEnginesFixture(t)
			mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, tc.plugin))

			errorEvents := caLogEventsOfLevel(LogLevelError, f.logEvents.logEvents())
			if len(errorEvents) != 1 {
				t.Fatalf("%d error events", len(errorEvents))
			}
			expected := getMessage("PluginErrorWhenCreatingEngine", "someEngine", tc.msg) + "\n\n" +
				getMessage("InstructionsToIgnoreErrorAndDisableEngine", "someEngine")
			if errorEvents[0].Message != expected {
				t.Errorf("message = %q, expected %q", errorEvents[0].Message, expected)
			}
			caExpectStrings(t, caSortedEngineNames(f.analyzer), []string{})
		})
	}

	t.Run("[Security] dynamicallyAddEnginePlugin method does not exist on CodeAnalyzer", func(t *testing.T) {
		analyzerType := reflect.TypeOf(&CodeAnalyzer{})
		for _, name := range []string{"DynamicallyAddEnginePlugin", "dynamicallyAddEnginePlugin"} {
			if _, ok := analyzerType.MethodByName(name); ok {
				t.Errorf("CodeAnalyzer has the method %s", name)
			}
		}
	})

	t.Run("When an engine is disabled, then addEnginePlugin does not add that particular engine and gives debug log", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		f.analyzer = caCreateAnalyzerForAddEngines(caConfigFromFile(t, "sample-config-04.yml"))
		f.logEvents = recordEvents(f.analyzer, EventTypeLog)
		sampleTimestamp := time.Date(2024, 8, 30, 11, 14, 34, 567000000, time.Local)
		f.analyzer.SetClock(engineapi.FixedClock{Time: sampleTimestamp})
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))

		caExpectStrings(t, f.analyzer.EngineNames(), []string{"stubEngine2", "stubEngine3"})
		caExpectLogEvent(t, f.logEvents.logEvents(), LogEvent{
			Timestamp: sampleTimestamp,
			LogLevel:  LogLevelDebug,
			Message:   getMessage("EngineDisabled", "stubEngine1", "engines.stubEngine1.disable_engine"),
		})
	})

	t.Run("After engine is added, then getEngineConfigDescription returns the correct description", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))

		description1, err := f.analyzer.EngineConfigDescription("stubEngine1")
		mustNoErr(t, err)
		caExpectConfigDescription(t, description1, ConfigDescription{
			Overview: "OverviewForStub1",
			FieldDescriptions: []ConfigFieldDescription{
				caFieldDescription("disable_engine", getMessage("EngineConfigFieldDescription_disable_engine", "stubEngine1"), "boolean", false, false),
				caFieldDescription("misc_value", "someDescriptionFor_misc_value", "number", float64(1987), false),
			},
		})
		description2, err := f.analyzer.EngineConfigDescription("stubEngine2")
		mustNoErr(t, err)
		caExpectConfigDescription(t, description2, ConfigDescription{
			Overview: getMessage("GenericEngineConfigOverview", "STUBENGINE2"),
			FieldDescriptions: []ConfigFieldDescription{
				caFieldDescription("disable_engine", getMessage("EngineConfigFieldDescription_disable_engine", "stubEngine2"), "boolean", false, false),
			},
		})
	})

	t.Run("If an engine configuration value is overridden with a null value, then getEngineConfigDescription should be treated as if it has not been overridden", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		f.analyzer = caCreateAnalyzerForAddEngines(caConfigFromObject(t, engineapi.ObjectOf(
			"engines", engineapi.ObjectOf("stubEngine1", engineapi.ObjectOf("misc_value", nil)))))
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))

		description, err := f.analyzer.EngineConfigDescription("stubEngine1")
		mustNoErr(t, err)
		field, ok := description.Field("misc_value")
		if !ok {
			t.Fatal("misc_value is not described")
		}
		if field.WasSuppliedByUser {
			t.Error("misc_value was reported as supplied by the user")
		}
	})

	t.Run("If engine has not been added, then getEngineConfig and getEngineConfigDescription should error", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		_, err := f.analyzer.EngineConfig("stubEngine1")
		expectErrContains(t, err, getMessage("FailedToGetEngineConfig", "stubEngine1"))
		_, err = f.analyzer.EngineConfigDescription("stubEngine1")
		expectErrContains(t, err, getMessage("FailedToGetEngineConfigDescription", "stubEngine1"))
	})

	t.Run("If engine cannot be successfully added, then getEngineConfig and getEngineConfigDescription should error", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, throwingPlugin2{}))
		_, err := f.analyzer.EngineConfig("someEngine")
		expectErrContains(t, err, getMessage("FailedToGetEngineConfig", "someEngine"))
		_, err = f.analyzer.EngineConfigDescription("someEngine")
		expectErrContains(t, err, getMessage("FailedToGetEngineConfigDescription", "someEngine"))
	})

	t.Run("When engine is disabled, we can still access its unresolved user provided properties", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		f.analyzer = caCreateAnalyzerForAddEngines(caConfigFromFile(t, "sample-config-04.yml"))
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))
		caExpectPlainEqual(t, caEngineConfig(t, f.analyzer, "stubEngine1"), map[string]any{
			"disable_enginE": true,
			"misc_valuE":     float64(3),
		})
	})

	t.Run("When engine is disabled, we can still access its config description", func(t *testing.T) {
		f := caNewAddEnginesFixture(t)
		f.analyzer = caCreateAnalyzerForAddEngines(caConfigFromFile(t, "sample-config-04.yml"))
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))
		description, err := f.analyzer.EngineConfigDescription("stubEngine1")
		mustNoErr(t, err)
		caExpectConfigDescription(t, description, ConfigDescription{
			Overview: "OverviewForStub1",
			FieldDescriptions: []ConfigFieldDescription{
				caFieldDescription("disable_engine", getMessage("EngineConfigFieldDescription_disable_engine", "stubEngine1"), "boolean", false, true),
				caFieldDescription("misc_value", "someDescriptionFor_misc_value", "number", float64(1987), true),
			},
		})
	})
}
