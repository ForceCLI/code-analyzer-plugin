package engineapi

import (
	"context"
	"testing"
)

type dummyEnginePluginV1 struct{}

func (dummyEnginePluginV1) AvailableEngineNames() []string { return []string{"dummy"} }

func (dummyEnginePluginV1) DescribeEngineConfig(string) ConfigDescription { return ConfigDescription{} }

func (dummyEnginePluginV1) CreateEngineConfig(_ context.Context, _ string, extractor *ConfigValueExtractor) (*ConfigObject, error) {
	return extractor.Object(), nil
}

func (dummyEnginePluginV1) CreateEngine(context.Context, string, *ConfigObject) (Engine, error) {
	return &dummyEngineV1{}, nil
}

type dummyEngineV1 struct {
	EventEmitter
}

func (e *dummyEngineV1) Name() string { return "dummy" }

func (e *dummyEngineV1) EngineVersion(context.Context) (string, error) { return "0.0.1", nil }

func (e *dummyEngineV1) DescribeRules(context.Context, DescribeOptions) ([]RuleDescription, error) {
	e.EmitDescribeRulesProgressEvent(30)
	e.EmitLogEvent(LogLevelDebug, "describeRules called")
	e.EmitTelemetryEvent("DescribeRulesTelemetry", ObjectOf("someKey", 1.0, "someOtherKey", true, "someThirdKey", "beep"))
	e.EmitDescribeRulesProgressEvent(99)
	return []RuleDescription{}, nil
}

func (e *dummyEngineV1) RunRules(context.Context, []string, RunOptions) (EngineRunResults, error) {
	e.EmitRunRulesProgressEvent(5.0, "")
	e.EmitLogEvent(LogLevelFine, "runRules called")
	e.EmitTelemetryEvent("RunRulesTelemetry", ObjectOf("someKey", 2.0, "someOtherKey", false, "someThirdKey", "boop"))
	e.EmitRunRulesProgressEvent(100.0, "")
	return EngineRunResults{Violations: []Violation{}}, nil
}

var _ EnginePlugin = dummyEnginePluginV1{}

func TestAPIV1(t *testing.T) {
	ctx := context.Background()
	plugin := dummyEnginePluginV1{}

	t.Run("EnginePluginV1 getApiVersion should return 1.0", func(t *testing.T) {
		assertEqual(t, APIVersion, 1.0)
	})
	t.Run("EnginePluginV1's default's implementation of describeEngineConfig should return empty ConfigDescription object", func(t *testing.T) {
		description := plugin.DescribeEngineConfig("dummy")
		assertEqual(t, description.Overview, "")
		assertEqual(t, len(description.FieldDescriptions), 0)
	})
	t.Run("EnginePluginV1's default's implementation of createEngineConfig should return just return the unresolved overrides", func(t *testing.T) {
		config, err := plugin.CreateEngineConfig(ctx, "dummy", NewConfigValueExtractor(ObjectOf("a", 1.0), "engines.dummy", testDir(t)))
		assertNoError(t, err)
		assertJSON(t, config, `{"a":1}`)
	})
	t.Run("Engine onEvent should receive events correctly from emitEvent", func(t *testing.T) {
		engine, err := plugin.CreateEngine(ctx, "dummy", NewConfigObject())
		assertNoError(t, err)
		var logEvents []LogEvent
		var telemetryEvents []TelemetryEvent
		var describeEvents []DescribeRulesProgressEvent
		var runEvents []RunRulesProgressEvent
		engine.OnEvent(func(event Event) {
			switch e := event.(type) {
			case LogEvent:
				logEvents = append(logEvents, e)
			case TelemetryEvent:
				telemetryEvents = append(telemetryEvents, e)
			case DescribeRulesProgressEvent:
				describeEvents = append(describeEvents, e)
			case RunRulesProgressEvent:
				runEvents = append(runEvents, e)
			}
		})
		workspace := NewWorkspace("id", []string{}, nil, nil)
		_, err = engine.DescribeRules(ctx, DescribeOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace})
		assertNoError(t, err)
		_, err = engine.RunRules(ctx, []string{"dummy"}, RunOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace})
		assertNoError(t, err)

		assertEqual(t, logEvents, []LogEvent{
			{LogLevel: LogLevelDebug, Message: "describeRules called"},
			{LogLevel: LogLevelFine, Message: "runRules called"},
		})
		assertEqual(t, len(telemetryEvents), 2)
		assertEqual(t, telemetryEvents[0].EventName, "DescribeRulesTelemetry")
		assertJSON(t, telemetryEvents[0].Data, `{"someKey":1,"someOtherKey":true,"someThirdKey":"beep"}`)
		assertEqual(t, telemetryEvents[1].EventName, "RunRulesTelemetry")
		assertJSON(t, telemetryEvents[1].Data, `{"someKey":2,"someOtherKey":false,"someThirdKey":"boop"}`)
		assertEqual(t, describeEvents, []DescribeRulesProgressEvent{{PercentComplete: 30}, {PercentComplete: 99}})
		assertEqual(t, runEvents, []RunRulesProgressEvent{{PercentComplete: 5}, {PercentComplete: 100}})
	})
	t.Run("Engine removeEventListener should properly remove an event listener that was previously added by onEvent", func(t *testing.T) {
		engine := &dummyEngineV1{}
		workspace := NewWorkspace("id", []string{}, nil, nil)
		var logEvents []LogEvent
		remove := engine.AddListener(func(event Event) {
			if e, ok := event.(LogEvent); ok {
				logEvents = append(logEvents, e)
			}
		})
		describe := func() {
			_, err := engine.DescribeRules(ctx, DescribeOptions{Workspace: workspace})
			assertNoError(t, err)
		}
		describe()
		assertEqual(t, len(logEvents), 1)
		describe()
		assertEqual(t, len(logEvents), 2)
		remove()
		describe()
		assertEqual(t, len(logEvents), 2)
		describe()
		assertEqual(t, len(logEvents), 2)
	})
}

func TestRoundToHundredths(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{30, 30},
		{12.345, 12.35},
		{1.005, 1},
		{-1.255, -1.25},
		{0.125, 0.13},
		{33.333333, 33.33},
	}
	for _, tc := range cases {
		assertEqual(t, RoundToHundredths(tc.in), tc.want)
	}
	assertEqual(t, MathRound(-2.5), -2.0)
	assertEqual(t, MathRound(2.5), 3.0)
	assertEqual(t, MathRound(0.49999999999999994), 0.0)
}
