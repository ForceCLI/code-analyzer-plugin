package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// The stubs in this file are ports of upstream test/stubs.ts.

// sampleWorkspaceFolder is test/test-data/sampleWorkspace.
func sampleWorkspaceFolder() string {
	return filepath.Join(testDir, "test-data", "sampleWorkspace")
}

// stubWorkspace is a Workspace that CreateWorkspace did not create.
type stubWorkspace struct{}

func (stubWorkspace) ID() string { return "dummyId" }
func (stubWorkspace) Root() (string, bool) {
	return sampleWorkspaceFolder(), true
}
func (stubWorkspace) RawFilesAndFolders() []string { return []string{sampleWorkspaceFolder()} }
func (stubWorkspace) RawTargets() ([]string, bool) {
	return []string{filepath.Join(sampleWorkspaceFolder(), "someFile.txt")}, true
}
func (stubWorkspace) WorkspaceFiles() ([]string, error) {
	return []string{
		filepath.Join(sampleWorkspaceFolder(), "sub1", "someFileInSub1.txt"),
		filepath.Join(sampleWorkspaceFolder(), "someFile.txt"),
	}, nil
}
func (stubWorkspace) TargetedFiles() ([]string, error) {
	return []string{filepath.Join(sampleWorkspaceFolder(), "someFile.txt")}, nil
}

// basePlugin supplies the defaults of upstream's EnginePluginV1: no config
// description and the user's configuration as the resolved configuration.
type basePlugin struct{}

func (basePlugin) DescribeEngineConfig(string) engineapi.ConfigDescription {
	return engineapi.ConfigDescription{}
}

func (basePlugin) CreateEngineConfig(_ context.Context, _ string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return extractor.Object(), nil
}

// runRecord is one call of RunRules.
type runRecord struct {
	ruleNames  []string
	runOptions engineapi.RunOptions
}

// stubEngineBase records calls and returns preset results.
type stubEngineBase struct {
	engineapi.EventEmitter
	config                   *engineapi.ConfigObject
	mu                       sync.Mutex
	runRulesCallHistory      []runRecord
	describeRulesCallHistory []engineapi.DescribeOptions
	resultsToReturn          engineapi.EngineRunResults
}

func (e *stubEngineBase) recordRun(ruleNames []string, options engineapi.RunOptions) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.runRulesCallHistory = append(e.runRulesCallHistory, runRecord{ruleNames: ruleNames, runOptions: options})
}

func (e *stubEngineBase) recordDescribe(options engineapi.DescribeOptions) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.describeRulesCallHistory = append(e.describeRulesCallHistory, options)
}

func (e *stubEngineBase) runs() []runRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]runRecord{}, e.runRulesCallHistory...)
}

func (e *stubEngineBase) describes() []engineapi.DescribeOptions {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engineapi.DescribeOptions{}, e.describeRulesCallHistory...)
}

// stubEnginePlugin creates stubEngine1, stubEngine2 and stubEngine3.
type stubEnginePlugin struct {
	mu             sync.Mutex
	createdEngines map[string]engineapi.Engine
}

func newStubEnginePlugin() *stubEnginePlugin {
	return &stubEnginePlugin{createdEngines: map[string]engineapi.Engine{}}
}

func (p *stubEnginePlugin) AvailableEngineNames() []string {
	return []string{"stubEngine1", "stubEngine2", "stubEngine3"}
}

func (p *stubEnginePlugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if engineName == "stubEngine1" {
		return engineapi.ConfigDescription{
			Overview: "OverviewForStub1",
			FieldDescriptions: []engineapi.ConfigFieldDescription{{
				Field:           "misc_value",
				DescriptionText: "someDescriptionFor_misc_value",
				ValueType:       "number",
				DefaultValue:    float64(1987),
			}},
		}
	}
	return engineapi.ConfigDescription{}
}

func (p *stubEnginePlugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	config := extractor.Object().Clone()
	config.Set("engine_name", engineName)
	config.Set("config_root", extractor.ConfigRoot())
	return config, nil
}

func (p *stubEnginePlugin) CreateEngine(_ context.Context, engineName string, config *engineapi.ConfigObject) (engineapi.Engine, error) {
	var engine engineapi.Engine
	switch engineName {
	case "stubEngine1":
		engine = newStubEngine1(config)
	case "stubEngine2":
		engine = newStubEngine2(config)
	case "stubEngine3":
		engine = newStubEngine3(config)
	default:
		return nil, fmt.Errorf("Unsupported engine name: %s", engineName)
	}
	p.mu.Lock()
	p.createdEngines[engineName] = engine
	p.mu.Unlock()
	return engine, nil
}

func (p *stubEnginePlugin) getCreatedEngine(engineName string) engineapi.Engine {
	p.mu.Lock()
	defer p.mu.Unlock()
	if engine, ok := p.createdEngines[engineName]; ok {
		return engine
	}
	panic(fmt.Sprintf("Engine with name %s has not yet been created", engineName))
}

type stubEngine1 struct{ stubEngineBase }

func newStubEngine1(config *engineapi.ConfigObject) *stubEngine1 {
	e := &stubEngine1{}
	e.config = config
	return e
}

func (e *stubEngine1) Name() string { return "stubEngine1" }

func (e *stubEngine1) EngineVersion(context.Context) (string, error) { return "0.0.1", nil }

func (e *stubEngine1) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.recordDescribe(options)
	e.EmitDescribeRulesProgressEvent(20)
	e.EmitLogEvent(engineapi.LogLevelWarn, "someMiscWarnMessageFromStubEngine1")
	e.EmitTelemetryEvent("Engine1DescribeKey", engineapi.ObjectOf(
		"someProperty", float64(4), "someOtherProperty", "klmno", "someThirdProperty", true))
	e.EmitDescribeRulesProgressEvent(80)
	return []engineapi.RuleDescription{
		{Name: "stub1RuleA", SeverityLevel: engineapi.SeverityLow, Tags: []string{"Recommended", "CodeStyle"},
			Description: "Some description for stub1RuleA", ResourceURLs: []string{"https://example.com/stub1RuleA"}},
		{Name: "stub1RuleB", SeverityLevel: engineapi.SeverityHigh, Tags: []string{"Recommended", "Security"},
			Description: "Some description for stub1RuleB", ResourceURLs: []string{"https://example.com/stub1RuleB"}},
		{Name: "stub1RuleC", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended", "Performance", "Custom"},
			Description: "Some description for stub1RuleC", ResourceURLs: []string{"https://example.com/stub1RuleC"}},
		{Name: "stub1RuleD", SeverityLevel: engineapi.SeverityLow, Tags: []string{"CodeStyle"},
			Description: "Some description for stub1RuleD", ResourceURLs: []string{"https://example.com/stub1RuleD"}},
		{Name: "stub1RuleE", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Performance"},
			Description: "Some description for stub1RuleE", ResourceURLs: []string{"https://example.com/stub1RuleE", "https://example.com/stub1RuleE_2"}},
	}, nil
}

func (e *stubEngine1) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.recordRun(ruleNames, options)
	e.EmitRunRulesProgressEvent(0, "")
	e.EmitLogEvent(engineapi.LogLevelFine, "someMiscFineMessageFromStubEngine1")
	e.EmitTelemetryEvent("Engine1RunKey", engineapi.ObjectOf(
		"someProperty", float64(1), "someOtherProperty", "abcde", "someThirdProperty", true))
	e.EmitRunRulesProgressEvent(50, "someProgressMessage")
	e.EmitRunRulesProgressEvent(100, "")
	return e.resultsToReturn, nil
}

type stubEngine2 struct{ stubEngineBase }

func newStubEngine2(config *engineapi.ConfigObject) *stubEngine2 {
	e := &stubEngine2{}
	e.config = config
	return e
}

func (e *stubEngine2) Name() string { return "stubEngine2" }

func (e *stubEngine2) EngineVersion(context.Context) (string, error) { return "0.1.0", nil }

func (e *stubEngine2) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.recordDescribe(options)
	e.EmitDescribeRulesProgressEvent(30)
	e.EmitLogEvent(engineapi.LogLevelError, "someMiscErrorMessageFromStubEngine2")
	e.EmitTelemetryEvent("Engine2DescribeKey", engineapi.ObjectOf(
		"someProperty", float64(5), "someOtherProperty", "pqrst", "someThirdProperty", false))
	e.EmitDescribeRulesProgressEvent(90)
	return []engineapi.RuleDescription{
		{Name: "stub2RuleA", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended", "Security"},
			Description: "Some description for stub2RuleA", ResourceURLs: []string{"https://example.com/stub2RuleA"}},
		{Name: "stub2RuleB", SeverityLevel: engineapi.SeverityLow, Tags: []string{"Performance", "Custom"},
			Description: "Some description for stub2RuleB", ResourceURLs: []string{"https://example.com/stub2RuleB"}},
		{Name: "stub2RuleC", SeverityLevel: engineapi.SeverityHigh, Tags: []string{"Recommended", "BestPractice"},
			Description: "Some description for stub2RuleC", ResourceURLs: []string{}},
	}, nil
}

func (e *stubEngine2) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.recordRun(ruleNames, options)
	e.EmitLogEvent(engineapi.LogLevelInfo, "someMiscInfoMessageFromStubEngine2")
	e.EmitTelemetryEvent("Engine2RunKey", engineapi.ObjectOf(
		"someProperty", float64(2), "someOtherProperty", "fghij", "someThirdProperty", false))
	e.EmitRunRulesProgressEvent(5, "")
	e.EmitRunRulesProgressEvent(63, "")
	return e.resultsToReturn, nil
}

type stubEngine3 struct{ stubEngineBase }

func newStubEngine3(config *engineapi.ConfigObject) *stubEngine3 {
	e := &stubEngine3{}
	e.config = config
	return e
}

func (e *stubEngine3) Name() string { return "stubEngine3" }

func (e *stubEngine3) EngineVersion(context.Context) (string, error) { return "1.0.0", nil }

func (e *stubEngine3) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.recordDescribe(options)
	e.EmitDescribeRulesProgressEvent(50)
	e.EmitLogEvent(engineapi.LogLevelError, "someMiscErrorMessageFromStubEngine3")
	e.EmitDescribeRulesProgressEvent(85)
	return []engineapi.RuleDescription{
		{Name: "stub3RuleA", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended", "ErrorProne"},
			Description: "Some description for stub3RuleA", ResourceURLs: []string{}},
	}, nil
}

func (e *stubEngine3) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.recordRun(ruleNames, options)
	e.EmitLogEvent(engineapi.LogLevelInfo, "someMiscInfoMessageFromStubEngine3")
	e.EmitRunRulesProgressEvent(5, "")
	e.EmitRunRulesProgressEvent(80, "")
	return e.resultsToReturn, nil
}

func sampleViolationForStub1RuleA() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub1RuleA",
		Message:  "SomeViolationMessage1",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/config.test.ts", StartLine: 3, StartColumn: 6, EndLine: intp(11), EndColumn: intp(8)},
		},
		PrimaryLocationIndex: 0,
		ResourceURLs:         []string{"https://example.com/stub1RuleA"},
	}
}

func sampleViolationForStub1RuleAFromDirectoryWithSpaces() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub1RuleA",
		Message:  "SomeViolationMessage1",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/test-data/sample-input-files/subfolder with spaces/some-target-file.ts", StartLine: 10, StartColumn: 4, EndLine: intp(11), EndColumn: intp(2)},
		},
		PrimaryLocationIndex: 0,
		ResourceURLs:         []string{"https://example.com/stub1RuleA"},
	}
}

func sampleViolationForStub1RuleC() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub1RuleC",
		Message:  "SomeViolationMessage2",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/code-analyzer.test.ts", StartLine: 21, StartColumn: 7, EndLine: intp(25), EndColumn: intp(4)},
		},
		PrimaryLocationIndex: 0,
		ResourceURLs:         []string{"https://example.com/aViolationSpecificUrl1", "https://example.com/violationSpecificUrl2"},
	}
}

func sampleViolationForStub1RuleE() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub1RuleE",
		Message:  "Some Violation that contains\na new line in `it` and \"various\" 'quotes'. Also it has <brackets> that may need to be {escaped}.",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/code-analyzer.test.ts", StartLine: 56, StartColumn: 4},
		},
		PrimaryLocationIndex: 0,
	}
}

func sampleViolationForStub2RuleC() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub2RuleC",
		Message:  "SomeViolationMessage3",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/stubs.ts", StartLine: 4, StartColumn: 13},
			{File: "test/test-helpers.ts", StartLine: 9, StartColumn: 1},
			{File: "test/stubs.ts", StartLine: 76, StartColumn: 8},
		},
		PrimaryLocationIndex: 2,
	}
}

func sampleViolationForStub3RuleA() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub3RuleA",
		Message:  "SomeViolationMessage4",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/stubs.ts", StartLine: 20, StartColumn: 10, EndLine: intp(22), EndColumn: intp(25), Comment: "Comment at location 1"},
			{File: "test/test-helpers.ts", StartLine: 5, StartColumn: 10, Comment: "Comment at location 2"},
			{File: "test/stubs.ts", StartLine: 90, StartColumn: 1, EndLine: intp(95), EndColumn: intp(10)},
		},
		PrimaryLocationIndex: 2,
	}
}

func sampleViolationWithFixes() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub1RuleA",
		Message:  "SomeViolationWithFixes",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/config.test.ts", StartLine: 3, StartColumn: 6, EndLine: intp(3), EndColumn: intp(20)},
		},
		PrimaryLocationIndex: 0,
		Fixes: []engineapi.Fix{{
			Location:  engineapi.CodeLocation{File: "test/config.test.ts", StartLine: 3, StartColumn: 6, EndLine: intp(3), EndColumn: intp(20)},
			FixedCode: "const correctedValue = true;",
		}},
	}
}

func sampleViolationWithSuggestions() engineapi.Violation {
	location := engineapi.CodeLocation{File: "test/config.test.ts", StartLine: 5, StartColumn: 1, EndLine: intp(5), EndColumn: intp(10)}
	return engineapi.Violation{
		RuleName:             "stub1RuleA",
		Message:              "SomeViolationWithSuggestions",
		CodeLocations:        []engineapi.CodeLocation{location},
		PrimaryLocationIndex: 0,
		Suggestions: []engineapi.Suggestion{
			{Location: location, Message: "Consider using a boolean literal instead"},
			{Location: location, Message: "Consider removing this unused variable"},
		},
	}
}

func sampleViolationWithFixesAndSuggestions() engineapi.Violation {
	return engineapi.Violation{
		RuleName: "stub1RuleC",
		Message:  "SomeViolationWithBoth",
		CodeLocations: []engineapi.CodeLocation{
			{File: "test/code-analyzer.test.ts", StartLine: 21, StartColumn: 7, EndLine: intp(25), EndColumn: intp(4)},
		},
		PrimaryLocationIndex: 0,
		Fixes: []engineapi.Fix{
			{Location: engineapi.CodeLocation{File: "test/code-analyzer.test.ts", StartLine: 21, StartColumn: 7, EndLine: intp(21), EndColumn: intp(15)}, FixedCode: "const x = 1;"},
			{Location: engineapi.CodeLocation{File: "test/code-analyzer.test.ts", StartLine: 23, StartColumn: 1, EndLine: intp(23), EndColumn: intp(10)}, FixedCode: "let y = 2;"},
		},
		Suggestions: []engineapi.Suggestion{
			{Location: engineapi.CodeLocation{File: "test/code-analyzer.test.ts", StartLine: 21, StartColumn: 7, EndLine: intp(25), EndColumn: intp(4)}, Message: "Refactor this block to use modern syntax"},
		},
		ResourceURLs: []string{"https://example.com/aViolationSpecificUrl1"},
	}
}

// simpleEngine is an engine with fixed rules whose run returns no
// violations, for the small plugins below.
type simpleEngine struct {
	engineapi.EventEmitter
	name    string
	version string
	rules   []engineapi.RuleDescription
}

func (e *simpleEngine) Name() string                                  { return e.name }
func (e *simpleEngine) EngineVersion(context.Context) (string, error) { return e.version, nil }
func (e *simpleEngine) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return e.rules, nil
}
func (e *simpleEngine) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	return engineapi.EngineRunResults{}, nil
}

// singleEnginePlugin offers one engine, created by create.
type singleEnginePlugin struct {
	basePlugin
	name   string
	create func(config *engineapi.ConfigObject) (engineapi.Engine, error)
}

func (p *singleEnginePlugin) AvailableEngineNames() []string { return []string{p.name} }
func (p *singleEnginePlugin) CreateEngine(_ context.Context, _ string, config *engineapi.ConfigObject) (engineapi.Engine, error) {
	return p.create(config)
}

func newEmptyTagEnginePlugin() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "emptyTags", create: func(*engineapi.ConfigObject) (engineapi.Engine, error) {
		return &simpleEngine{name: "emptyTags", version: "1.0.0", rules: []engineapi.RuleDescription{
			{Name: "emptyTagRule", SeverityLevel: engineapi.SeverityModerate, Tags: []string{},
				Description: "Some description for emptyTagRule", ResourceURLs: []string{}},
		}}, nil
	}}
}

func newApexGuruEnginePlugin() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "apexGuruEngine", create: func(*engineapi.ConfigObject) (engineapi.Engine, error) {
		return &simpleEngine{name: "apexGuruEngine", version: "1.0.0", rules: []engineapi.RuleDescription{
			{Name: "apexGuruRule1", SeverityLevel: engineapi.SeverityLow, Tags: []string{"apex-guru", "Performance"},
				Description: "An apex-guru rule with Low severity", ResourceURLs: []string{}},
			{Name: "apexGuruRule2", SeverityLevel: engineapi.SeverityHigh, Tags: []string{"apex-guru"},
				Description: "An apex-guru rule with High severity", ResourceURLs: []string{}},
		}}, nil
	}}
}

func newUIBundleEnginePlugin() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "uibundleEngine", create: func(*engineapi.ConfigObject) (engineapi.Engine, error) {
		return &simpleEngine{name: "uibundleEngine", version: "1.0.0", rules: []engineapi.RuleDescription{
			{Name: "uibundleRule1", SeverityLevel: engineapi.SeverityLow, Tags: []string{"UIBundle", "UIBundleIntegrity"},
				Description: "A UIBundle rule with Low severity", ResourceURLs: []string{}},
			{Name: "uibundleRule2", SeverityLevel: engineapi.SeverityHigh, Tags: []string{"UIBundle", "UIBundleIntegrity"},
				Description: "A UIBundle rule with High severity", ResourceURLs: []string{}},
		}}, nil
	}}
}

// futureEnginePlugin reports an engine API version from the future.
type futureEnginePlugin struct{ singleEnginePlugin }

func (futureEnginePlugin) APIVersion() float64 { return 99.0 }

func newFutureEnginePlugin() engineapi.EnginePlugin {
	return &futureEnginePlugin{singleEnginePlugin{name: "future", create: func(*engineapi.ConfigObject) (engineapi.Engine, error) {
		return &simpleEngine{name: "future", version: "2.0.0", rules: []engineapi.RuleDescription{}}, nil
	}}}
}

// newContradictingEnginePlugin offers "stubEngine1" but creates an engine
// named stubEngine2.
func newContradictingEnginePlugin() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "stubEngine1", create: func(config *engineapi.ConfigObject) (engineapi.Engine, error) {
		return newStubEngine2(config), nil
	}}
}

// throwingPlugin1 panics in AvailableEngineNames, as upstream's throws.
type throwingPlugin1 struct{ basePlugin }

func (throwingPlugin1) AvailableEngineNames() []string {
	panic(errors.New("SomeErrorFromGetAvailableEngineNames"))
}
func (throwingPlugin1) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return nil, errors.New("Should not be called")
}

// throwingPlugin2 panics in DescribeEngineConfig, as upstream's throws.
type throwingPlugin2 struct{ basePlugin }

func (throwingPlugin2) AvailableEngineNames() []string { return []string{"someEngine"} }
func (throwingPlugin2) DescribeEngineConfig(string) engineapi.ConfigDescription {
	panic(errors.New("SomeErrorFromDescribeEngineConfig"))
}
func (throwingPlugin2) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return nil, errors.New("Should not be called")
}

type throwingPlugin3 struct{ basePlugin }

func (throwingPlugin3) AvailableEngineNames() []string { return []string{"someEngine"} }
func (throwingPlugin3) CreateEngineConfig(context.Context, string, *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return nil, errors.New("SomeErrorFromCreateEngineConfig")
}
func (throwingPlugin3) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return nil, errors.New("Should not be called")
}

type throwingPlugin4 struct{ basePlugin }

func (throwingPlugin4) AvailableEngineNames() []string { return []string{"someEngine"} }
func (throwingPlugin4) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return nil, errors.New("SomeErrorFromCreateEngine")
}

// throwingEngine is stubEngine1 with a RunRules that fails.
type throwingEngine struct{ stubEngine1 }

func newThrowingEngine(config *engineapi.ConfigObject) *throwingEngine {
	e := &throwingEngine{}
	e.config = config
	return e
}

func (e *throwingEngine) Name() string                                  { return "throwingEngine" }
func (e *throwingEngine) EngineVersion(context.Context) (string, error) { return "3.0.0", nil }
func (e *throwingEngine) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	return engineapi.EngineRunResults{}, errors.New("SomeErrorMessageFromThrowingEngine")
}

func newThrowingEnginePlugin() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "throwingEngine", create: func(config *engineapi.ConfigObject) (engineapi.Engine, error) {
		return newThrowingEngine(config), nil
	}}
}

// throwingEngine2 fails in DescribeRules.
type throwingEngine2 struct{ engineapi.EventEmitter }

func (*throwingEngine2) Name() string                                  { return "someEngine" }
func (*throwingEngine2) EngineVersion(context.Context) (string, error) { return "0.0.1", nil }
func (*throwingEngine2) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return nil, errors.New("SomeErrorFromDescribeRules")
}
func (*throwingEngine2) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	return engineapi.EngineRunResults{}, errors.New("This method should never be called")
}

func newThrowingEnginePlugin2() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "someEngine", create: func(*engineapi.ConfigObject) (engineapi.Engine, error) {
		return &throwingEngine2{}, nil
	}}
}

func newRepeatedRuleNameEnginePlugin() engineapi.EnginePlugin {
	return &singleEnginePlugin{name: "repeatedRuleNameEngine", create: func(*engineapi.ConfigObject) (engineapi.Engine, error) {
		return &simpleEngine{name: "repeatedRuleNameEngine", version: "4.0.0", rules: []engineapi.RuleDescription{
			{Name: "repeatedRule", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended", "Security"},
				Description: "Some description 1", ResourceURLs: []string{"https://example.com/repeatedRule1"}},
			{Name: "repeatedRule", SeverityLevel: engineapi.SeverityLow, Tags: []string{"Performance", "Custom"},
				Description: "Some description 2", ResourceURLs: []string{"https://example.com/repeatedRule2"}},
		}}, nil
	}}
}

// flexibleEnginePlugin offers the engines it was given.
type flexibleEnginePlugin struct {
	basePlugin
	engines []engineapi.Engine
}

func (p *flexibleEnginePlugin) AvailableEngineNames() []string {
	names := make([]string, len(p.engines))
	for i, e := range p.engines {
		names[i] = e.Name()
	}
	return names
}

func (p *flexibleEnginePlugin) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	for _, e := range p.engines {
		if e.Name() == engineName {
			return e, nil
		}
	}
	return nil, fmt.Errorf("No engine with name '%s' found.", engineName)
}

// engineWithRunMethodThatIssuesErrorLog logs an error while running.
type engineWithRunMethodThatIssuesErrorLog struct{ engineapi.EventEmitter }

func (*engineWithRunMethodThatIssuesErrorLog) Name() string {
	return "engineWithRunMethodThatIssuesErrorLog"
}
func (*engineWithRunMethodThatIssuesErrorLog) EngineVersion(context.Context) (string, error) {
	return "1.0.0", nil
}
func (*engineWithRunMethodThatIssuesErrorLog) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return []engineapi.RuleDescription{{Name: "someRule", SeverityLevel: 3, Tags: []string{}, Description: "someDescription", ResourceURLs: []string{}}}, nil
}
func (e *engineWithRunMethodThatIssuesErrorLog) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.EmitLogEvent(engineapi.LogLevelError, "Some Error Log")
	return engineapi.EngineRunResults{}, nil
}
