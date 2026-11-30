package cmd

// The stubs and spies in this file are ports of upstream's test/stubs.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// ==== Display ====

type spyDisplayEventType int

const (
	spyEventError spyDisplayEventType = iota
	spyEventWarn
	spyEventInfo
	spyEventLog
	spyEventTable
	spyEventConfirm
	spyEventSpinnerStart
	spyEventSpinnerUpdate
	spyEventSpinnerStop
)

func (t spyDisplayEventType) String() string {
	return [...]string{"ERROR", "WARN", "INFO", "LOG", "TABLE", "CONFIRM", "SPINNER_START", "SPINNER_UPDATE", "SPINNER_STOP"}[t]
}

type spyDisplayEvent struct {
	Type spyDisplayEventType
	Data string
}

// spyDisplay records every call.  Tables are recorded as the JSON
// {"columns":[names],"rows":[rows]}, and spinner starts as the JSON
// {"msg":action,"status":status}, without status when it is empty.
type spyDisplay struct {
	mu                 sync.Mutex
	confirmReturnValue bool
	events             []spyDisplayEvent
}

func spyNewDisplay(confirmReturnValue bool) *spyDisplay {
	return &spyDisplay{confirmReturnValue: confirmReturnValue}
}

func (d *spyDisplay) record(eventType spyDisplayEventType, data string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, spyDisplayEvent{Type: eventType, Data: data})
}

func (d *spyDisplay) DisplayError(message string)   { d.record(spyEventError, message) }
func (d *spyDisplay) DisplayWarning(message string) { d.record(spyEventWarn, message) }
func (d *spyDisplay) DisplayInfo(message string)    { d.record(spyEventInfo, message) }
func (d *spyDisplay) DisplayLog(message string)     { d.record(spyEventLog, message) }

// DisplayLogParts records the parts as one log message, as upstream logs
// the whole text with one displayLog.
func (d *spyDisplay) DisplayLogParts(produce func(write func(text string))) {
	var message strings.Builder
	produce(func(text string) { message.WriteString(text) })
	d.record(spyEventLog, message.String())
}

func (d *spyDisplay) DisplayTable(options TableOptions) {
	names := make([]string, len(options.Columns))
	for i, column := range options.Columns {
		names[i] = column.Name
		if names[i] == "" {
			names[i] = column.Key
		}
	}
	columns, err := engineapi.MarshalJSONNoEscape(names)
	if err != nil {
		panic(err)
	}
	data := make([]*engineapi.ConfigObject, options.rowCount())
	for i := range data {
		data[i] = options.row(i)
	}
	rows, err := engineapi.MarshalJSONNoEscape(data)
	if err != nil {
		panic(err)
	}
	d.record(spyEventTable, `{"columns":`+string(columns)+`,"rows":`+string(rows)+`}`)
}

func (d *spyDisplay) Confirm(message string) bool {
	d.record(spyEventConfirm, message)
	return d.confirmReturnValue
}

func (d *spyDisplay) SpinnerStart(action, status string) {
	data := engineapi.ObjectOf("msg", action)
	if status != "" {
		data.Set("status", status)
	}
	encoded, err := engineapi.MarshalJSONNoEscape(data)
	if err != nil {
		panic(err)
	}
	d.record(spyEventSpinnerStart, string(encoded))
}

func (d *spyDisplay) SpinnerUpdate(status string) { d.record(spyEventSpinnerUpdate, status) }
func (d *spyDisplay) SpinnerStop(status string)   { d.record(spyEventSpinnerStop, status) }

func (d *spyDisplay) getDisplayEvents() []spyDisplayEvent {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]spyDisplayEvent{}, d.events...)
}

// ==== Writers, viewers, telemetry and log ====

type spyResultsWriter struct {
	callHistory []formattable
}

func (w *spyResultsWriter) Write(results formattable) error {
	w.callHistory = append(w.callHistory, results)
	return nil
}

type spyRuleWriter struct {
	callHistory []formattable
}

func (w *spyRuleWriter) Write(rules formattable) error {
	w.callHistory = append(w.callHistory, rules)
	return nil
}

type spyResultsViewer struct {
	callHistory []*core.RunResults
}

func (v *spyResultsViewer) View(results *core.RunResults) {
	v.callHistory = append(v.callHistory, results)
}

type spyRuleViewer struct {
	callHistory [][]*core.Rule
}

func (v *spyRuleViewer) View(rules []*core.Rule) {
	v.callHistory = append(v.callHistory, rules)
}

type spyConfigWriter struct {
	simulateSuccessfulWrites bool
	callHistory              []ConfigModel
}

func spyNewConfigWriter(simulateSuccessfulWrites bool) *spyConfigWriter {
	return &spyConfigWriter{simulateSuccessfulWrites: simulateSuccessfulWrites}
}

func (w *spyConfigWriter) Write(model ConfigModel) (bool, error) {
	w.callHistory = append(w.callHistory, model)
	return w.simulateSuccessfulWrites, nil
}

type spyConfigViewer struct {
	callHistory []ConfigModel
}

func (v *spyConfigViewer) View(model ConfigModel) error {
	v.callHistory = append(v.callHistory, model)
	return nil
}

type spyCapturedTelemetry struct {
	source    string
	eventName string
	data      *engineapi.ConfigObject
}

type spyTelemetryEmitter struct {
	mu       sync.Mutex
	captured []spyCapturedTelemetry
}

func (e *spyTelemetryEmitter) EmitTelemetry(source, eventName string, data *engineapi.ConfigObject) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.captured = append(e.captured, spyCapturedTelemetry{source: source, eventName: eventName, data: data})
}

func (e *spyTelemetryEmitter) getCapturedTelemetry() []spyCapturedTelemetry {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]spyCapturedTelemetry{}, e.captured...)
}

type spyLogWriter struct {
	mu       sync.Mutex
	log      string
	isClosed bool
}

func (w *spyLogWriter) WriteToLog(message string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log += message
}

func (w *spyLogWriter) LogDestination() string { return "this value does not matter" }

func (w *spyLogWriter) CloseLog() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.isClosed = true
}

func (w *spyLogWriter) getWrittenLog() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.log
}

type spyWriteStream struct {
	mu               sync.Mutex
	writeCallHistory []string
	endCallCount     int
}

func (s *spyWriteStream) Write(content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCallHistory = append(s.writeCallHistory, content)
}

func (s *spyWriteStream) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endCallCount++
}

type stubWriteFileCall struct {
	file     string
	contents string
}

// stubFileSystem writes nothing to disk.  The log file of an action goes to
// its write stream.
type stubFileSystem struct {
	existsReturnValue            bool
	writeFileSyncCallHistory     []stubWriteFileCall
	createWriteStreamReturnValue WriteStream
}

func stubNewFileSystem() *stubFileSystem {
	return &stubFileSystem{createWriteStreamReturnValue: &spyWriteStream{}}
}

func (f *stubFileSystem) Exists(string) bool { return f.existsReturnValue }

func (f *stubFileSystem) WriteFile(file, contents string) error {
	f.writeFileSyncCallHistory = append(f.writeFileSyncCallHistory, stubWriteFileCall{file: file, contents: contents})
	return nil
}

func (f *stubFileSystem) CreateWriteStream(string) (WriteStream, error) {
	return f.createWriteStreamReturnValue, nil
}

// ==== Models, results and rules ====

type stubConfigModel struct{}

func (stubConfigModel) ToFormattedOutput(format configOutputFormat) (string, error) {
	return "# This is a leading comment\nResults formatted as " + string(format), nil
}

// stubFormattableResults stands in for upstream's StubEmptyResults and
// StubNonEmptyResults, of which the writers use only toFormattedOutput.
type stubFormattableResults struct{}

func (stubFormattableResults) ToFormattedOutput(format core.OutputFormat) (string, error) {
	return "Results formatted as " + string(format), nil
}

type stubEmptyRuleSelection struct{}

func (stubEmptyRuleSelection) ToFormattedOutput(format core.OutputFormat) (string, error) {
	return "Rules formatted as " + string(format), nil
}

func stubRule1() *core.Rule {
	return core.NewRule("FakeEngine1", engineapi.RuleDescription{
		Name:          "StubRule1",
		SeverityLevel: engineapi.SeverityHigh,
		Tags:          []string{"Recommended", "Security"},
		Description:   "This is the description for a stub rule. Blah blah blah.",
		ResourceURLs:  []string{"www.google.com"},
	})
}

func stubRule2() *core.Rule {
	return core.NewRule("FakeEngine1", engineapi.RuleDescription{
		Name:          "StubRule2",
		SeverityLevel: engineapi.SeverityLow,
		Tags:          []string{"CodeStyle", "Performance"},
		Description:   "This is the description for a second stub rule. Blah blah blah.",
		ResourceURLs:  []string{"www.bing.com", "www.salesforce.com"},
	})
}

// ==== Factories ====

// stubConfigFactory returns a fixed configuration and records its calls.
type stubConfigFactory struct {
	config *core.CodeAnalyzerConfig
	calls  []stubConfigFactoryCall
}

type stubConfigFactoryCall struct {
	configPath string
	overrides  *CLIOverrides
}

// stubNewDefaultConfigFactory is upstream's StubDefaultConfigFactory.
func stubNewDefaultConfigFactory() *stubConfigFactory {
	return &stubConfigFactory{config: core.ConfigWithDefaults()}
}

func (f *stubConfigFactory) Create(configPath string, overrides *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	f.calls = append(f.calls, stubConfigFactoryCall{configPath: configPath, overrides: overrides})
	return f.config, nil
}

// stubPluginsFactory returns the plugins its function creates.
type stubPluginsFactory func() []engineapi.EnginePlugin

func (f stubPluginsFactory) Create() []engineapi.EnginePlugin { return f() }

func stubPluginsFactoryWithFunctionalStubEngine() stubPluginsFactory {
	return func() []engineapi.EnginePlugin { return []engineapi.EnginePlugin{stubNewFunctionalPlugin1()} }
}

func stubPluginsFactoryWithTargetDependentStubEngine() stubPluginsFactory {
	return func() []engineapi.EnginePlugin { return []engineapi.EnginePlugin{stubNewTargetDependentPlugin()} }
}

func stubPluginsFactoryWithPreconfiguredStubEngines(plugins ...engineapi.EnginePlugin) stubPluginsFactory {
	return func() []engineapi.EnginePlugin { return plugins }
}

func stubPluginsFactoryWithNoPlugins() stubPluginsFactory {
	return func() []engineapi.EnginePlugin { return nil }
}

func stubPluginsFactoryWithThrowingStubPlugin() stubPluginsFactory {
	return func() []engineapi.EnginePlugin { return []engineapi.EnginePlugin{stubThrowingPlugin1{}} }
}

// ==== Engine plugins ====

// stubBasePlugin supplies the defaults of upstream's EnginePluginV1: no
// config description, and the user's configuration as the resolved
// configuration.
type stubBasePlugin struct{}

func (stubBasePlugin) DescribeEngineConfig(string) engineapi.ConfigDescription {
	return engineapi.ConfigDescription{}
}

func (stubBasePlugin) CreateEngineConfig(_ context.Context, _ string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return extractor.Object(), nil
}

// stubCreatedEngines holds the engines a plugin created.
type stubCreatedEngines struct {
	mu      sync.Mutex
	engines map[string]engineapi.Engine
}

func (c *stubCreatedEngines) set(name string, engine engineapi.Engine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.engines == nil {
		c.engines = map[string]engineapi.Engine{}
	}
	c.engines[name] = engine
}

func (c *stubCreatedEngines) getCreatedEngine(name string) engineapi.Engine {
	c.mu.Lock()
	defer c.mu.Unlock()
	if engine, ok := c.engines[name]; ok {
		return engine
	}
	panic(fmt.Sprintf("Engine with name %s has not yet been created", name))
}

// stubFunctionalPlugin1 is upstream's FunctionalStubEnginePlugin1.
type stubFunctionalPlugin1 struct {
	stubBasePlugin
	stubCreatedEngines
}

func stubNewFunctionalPlugin1() *stubFunctionalPlugin1 { return &stubFunctionalPlugin1{} }

func (p *stubFunctionalPlugin1) AvailableEngineNames() []string {
	return []string{"stubEngine1", "stubEngine2"}
}

func (p *stubFunctionalPlugin1) CreateEngine(_ context.Context, engineName string, config *engineapi.ConfigObject) (engineapi.Engine, error) {
	switch engineName {
	case "stubEngine1":
		p.set(engineName, stubNewEngine1(config))
	case "stubEngine2":
		p.set(engineName, stubNewEngine2(config))
	default:
		return nil, fmt.Errorf("Unsupported engine name: %s", engineName)
	}
	return p.getCreatedEngine(engineName), nil
}

// stubConfigurablePlugin1 is upstream's ConfigurableStubEnginePlugin1: it
// returns engines that were created beforehand.
type stubConfigurablePlugin1 struct {
	stubBasePlugin
	mu      sync.Mutex
	names   []string
	engines map[string]engineapi.Engine
}

func stubNewConfigurablePlugin1() *stubConfigurablePlugin1 {
	return &stubConfigurablePlugin1{engines: map[string]engineapi.Engine{}}
}

func (p *stubConfigurablePlugin1) addEngine(engine engineapi.Engine) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.engines[engine.Name()]; !ok {
		p.names = append(p.names, engine.Name())
	}
	p.engines[engine.Name()] = engine
}

func (p *stubConfigurablePlugin1) AvailableEngineNames() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.names...)
}

func (p *stubConfigurablePlugin1) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	engine, ok := p.engines[engineName]
	if !ok {
		return nil, fmt.Errorf("Plugin not preconfigured with engine %s", engineName)
	}
	return engine, nil
}

type stubRunRecord struct {
	ruleNames  []string
	runOptions engineapi.RunOptions
}

// stubRecordingEngine records the calls of RunRules and returns preset
// results.
type stubRecordingEngine struct {
	engineapi.EventEmitter
	config          *engineapi.ConfigObject
	mu              sync.Mutex
	runCallHistory  []stubRunRecord
	resultsToReturn engineapi.EngineRunResults
}

func (e *stubRecordingEngine) recordRun(ruleNames []string, options engineapi.RunOptions) engineapi.EngineRunResults {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.runCallHistory = append(e.runCallHistory, stubRunRecord{ruleNames: ruleNames, runOptions: options})
	return e.resultsToReturn
}

func (e *stubRecordingEngine) runRulesCallHistory() []stubRunRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]stubRunRecord{}, e.runCallHistory...)
}

func (e *stubRecordingEngine) setResultsToReturn(results engineapi.EngineRunResults) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.resultsToReturn = results
}

type stubEngine1 struct{ stubRecordingEngine }

func stubNewEngine1(config *engineapi.ConfigObject) *stubEngine1 {
	e := &stubEngine1{}
	e.config = config
	return e
}

func (e *stubEngine1) Name() string { return "stubEngine1" }

func (e *stubEngine1) EngineVersion(context.Context) (string, error) { return "1.0.0", nil }

func (e *stubEngine1) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.EmitDescribeRulesProgressEvent(0)
	e.EmitTelemetryEvent("engine1DescribeTelemetry", engineapi.ObjectOf("someArg", true))
	e.EmitLogEvent(engineapi.LogLevelFine, "someMiscFineMessageFromStubEngine1")
	e.EmitDescribeRulesProgressEvent(50)
	e.EmitDescribeRulesProgressEvent(100)
	return stubEngine1RuleDescriptions(), nil
}

func stubEngine1RuleDescriptions() []engineapi.RuleDescription {
	return []engineapi.RuleDescription{
		{
			Name:          "stub1RuleA",
			SeverityLevel: engineapi.SeverityLow,
			Tags:          []string{"Recommended", "CodeStyle"},
			Description:   "Some description for stub1RuleA",
			ResourceURLs:  []string{"https://example.com/stub1RuleA"},
		},
		{
			Name:          "stub1RuleB",
			SeverityLevel: engineapi.SeverityHigh,
			Tags:          []string{"Recommended", "Security"},
			Description:   "Some description for stub1RuleB",
			ResourceURLs:  []string{"https://example.com/stub1RuleB"},
		},
		{
			Name:          "stub1RuleC",
			SeverityLevel: engineapi.SeverityModerate,
			Tags:          []string{"Recommended", "Performance", "Custom"},
			Description:   "Some description for stub1RuleC",
			ResourceURLs:  []string{"https://example.com/stub1RuleC"},
		},
		{
			Name:          "stub1RuleD",
			SeverityLevel: engineapi.SeverityLow,
			Tags:          []string{"CodeStyle"},
			Description:   "Some description for stub1RuleD",
			ResourceURLs:  []string{"https://example.com/stub1RuleD"},
		},
		{
			Name:          "stub1RuleE",
			SeverityLevel: engineapi.SeverityModerate,
			Tags:          []string{"Performance"},
			Description:   "Some description for stub1RuleE",
			ResourceURLs:  []string{"https://example.com/stub1RuleE", "https://example.com/stub1RuleE_2"},
		},
	}
}

func (e *stubEngine1) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	results := e.recordRun(ruleNames, options)
	e.EmitRunRulesProgressEvent(0, "")
	e.EmitTelemetryEvent("engine1ExecuteTelemetry", engineapi.ObjectOf("someArg", true))
	e.EmitLogEvent(engineapi.LogLevelFine, "someMiscFineMessageFromStubEngine1")
	e.EmitRunRulesProgressEvent(50, "")
	e.EmitRunRulesProgressEvent(100, "")
	return results, nil
}

type stubEngine2 struct{ stubRecordingEngine }

func stubNewEngine2(config *engineapi.ConfigObject) *stubEngine2 {
	e := &stubEngine2{}
	e.config = config
	return e
}

func (e *stubEngine2) Name() string { return "stubEngine2" }

func (e *stubEngine2) EngineVersion(context.Context) (string, error) { return "1.2.3", nil }

func (e *stubEngine2) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return []engineapi.RuleDescription{
		{
			Name:          "stub2RuleA",
			SeverityLevel: engineapi.SeverityModerate,
			Tags:          []string{"Recommended", "Security"},
			Description:   "Some description for stub2RuleA",
			ResourceURLs:  []string{"https://example.com/stub2RuleA"},
		},
		{
			Name:          "stub2RuleB",
			SeverityLevel: engineapi.SeverityLow,
			Tags:          []string{"Performance", "Custom"},
			Description:   "Some description for stub2RuleB",
			ResourceURLs:  []string{"https://example.com/stub2RuleB"},
		},
		{
			Name:          "stub2RuleC",
			SeverityLevel: engineapi.SeverityHigh,
			Tags:          []string{"Recommended", "BestPractice"},
			Description:   "Some description for stub2RuleC",
			ResourceURLs:  []string{},
		},
	}, nil
}

func (e *stubEngine2) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	results := e.recordRun(ruleNames, options)
	e.EmitLogEvent(engineapi.LogLevelInfo, "someMiscInfoMessageFromStubEngine2")
	e.EmitRunRulesProgressEvent(5, "")
	e.EmitRunRulesProgressEvent(63, "")
	return results, nil
}

// stubThrowingPlugin1 panics in AvailableEngineNames, as upstream's throws.
type stubThrowingPlugin1 struct{ stubBasePlugin }

func (stubThrowingPlugin1) AvailableEngineNames() []string {
	panic(errors.New("SomeErrorFromGetAvailableEngineNames"))
}

func (stubThrowingPlugin1) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return nil, errors.New("Should not be called")
}

// stubTimeablePlugin1 is upstream's TimeableStubEnginePlugin1.
type stubTimeablePlugin1 struct {
	stubBasePlugin
	stubCreatedEngines
}

func (p *stubTimeablePlugin1) AvailableEngineNames() []string {
	return []string{"timeableEngine1", "timeableEngine2"}
}

func (p *stubTimeablePlugin1) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	if engineName != "timeableEngine1" && engineName != "timeableEngine2" {
		return nil, fmt.Errorf("Unsupported engine name: %s", engineName)
	}
	p.set(engineName, &stubTimeableEngine{name: engineName})
	return p.getCreatedEngine(engineName), nil
}

// stubTimeableEngine waits between the events it emits.
type stubTimeableEngine struct {
	engineapi.EventEmitter
	name              string
	mu                sync.Mutex
	selectionWaitTime time.Duration
	executionWaitTime time.Duration
}

func (e *stubTimeableEngine) Name() string { return e.name }

func (e *stubTimeableEngine) EngineVersion(context.Context) (string, error) { return "1.0.1", nil }

func (e *stubTimeableEngine) setRuleSelectionWaitTime(wait time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.selectionWaitTime = wait
}

func (e *stubTimeableEngine) setEngineExecutionWaitTime(wait time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.executionWaitTime = wait
}

func (e *stubTimeableEngine) waitTimes() (selection, execution time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.selectionWaitTime, e.executionWaitTime
}

func (e *stubTimeableEngine) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	wait, _ := e.waitTimes()
	time.Sleep(wait)
	e.EmitDescribeRulesProgressEvent(0)
	time.Sleep(wait)
	e.EmitDescribeRulesProgressEvent(40)
	time.Sleep(wait)
	e.EmitDescribeRulesProgressEvent(60)
	time.Sleep(wait)
	e.EmitDescribeRulesProgressEvent(100)
	return []engineapi.RuleDescription{{
		Name:          "stub1RuleA",
		SeverityLevel: engineapi.SeverityLow,
		Tags:          []string{"Recommended", "CodeStyle"},
		Description:   "Some description for stub1RuleA",
		ResourceURLs:  []string{"https://example.com/stub1RuleA"},
	}}, nil
}

func (e *stubTimeableEngine) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	_, wait := e.waitTimes()
	time.Sleep(wait)
	e.EmitRunRulesProgressEvent(0, "")
	time.Sleep(wait)
	e.EmitLogEvent(engineapi.LogLevelFine, "someMiscFineMessageFromStubEngine1")
	time.Sleep(wait)
	e.EmitRunRulesProgressEvent(50, "")
	time.Sleep(wait)
	e.EmitRunRulesProgressEvent(100, "")
	time.Sleep(wait)
	return engineapi.EngineRunResults{}, nil
}

type stubLogEventSpec struct {
	logLevel engineapi.LogLevel
	message  string
}

type stubRunProgressSpec struct {
	percentComplete float64
	message         string
}

// stubEventConfigurableEngine1 emits the log and progress events it was
// given when it runs.
type stubEventConfigurableEngine1 struct {
	engineapi.EventEmitter
	logEvents         []stubLogEventSpec
	runProgressEvents []stubRunProgressSpec
}

func (e *stubEventConfigurableEngine1) Name() string { return "eventConfigurableEngine1" }

func (e *stubEventConfigurableEngine1) EngineVersion(context.Context) (string, error) {
	return "1.0.5", nil
}

func (e *stubEventConfigurableEngine1) addLogEvents(events ...stubLogEventSpec) {
	e.logEvents = append(e.logEvents, events...)
}

func (e *stubEventConfigurableEngine1) addRunProgressEvents(events ...stubRunProgressSpec) {
	e.runProgressEvents = append(e.runProgressEvents, events...)
}

func (e *stubEventConfigurableEngine1) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return []engineapi.RuleDescription{{
		Name:          "stub1RuleA",
		SeverityLevel: engineapi.SeverityLow,
		Tags:          []string{"Recommended", "CodeStyle"},
		Description:   "Some description for stub1RuleA",
		ResourceURLs:  []string{"https://example.com/stub1RuleA"},
	}}, nil
}

func (e *stubEventConfigurableEngine1) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	for _, event := range e.logEvents {
		e.EmitLogEvent(event.logLevel, event.message)
	}
	for _, event := range e.runProgressEvents {
		e.EmitRunRulesProgressEvent(event.percentComplete, event.message)
	}
	return engineapi.EngineRunResults{}, nil
}

// stubTargetDependentPlugin is upstream's
// StubEnginePluginWithTargetDependentEngine.
type stubTargetDependentPlugin struct {
	stubBasePlugin
	stubCreatedEngines
}

func stubNewTargetDependentPlugin() *stubTargetDependentPlugin { return &stubTargetDependentPlugin{} }

func (p *stubTargetDependentPlugin) AvailableEngineNames() []string {
	return []string{"targetDependentEngine1"}
}

func (p *stubTargetDependentPlugin) CreateEngine(_ context.Context, engineName string, config *engineapi.ConfigObject) (engineapi.Engine, error) {
	if engineName != "targetDependentEngine1" {
		return nil, fmt.Errorf("Unsupported engine name: %s", engineName)
	}
	p.set(engineName, stubNewTargetDependentEngine1(config))
	return p.getCreatedEngine(engineName), nil
}

// stubTargetDependentEngine1 describes one rule for each targeted file.
type stubTargetDependentEngine1 struct{ stubRecordingEngine }

func stubNewTargetDependentEngine1(config *engineapi.ConfigObject) *stubTargetDependentEngine1 {
	e := &stubTargetDependentEngine1{}
	e.config = config
	return e
}

func (e *stubTargetDependentEngine1) Name() string { return "targetDependentEngine1" }

func (e *stubTargetDependentEngine1) EngineVersion(context.Context) (string, error) {
	return "1.3.0", nil
}

func (e *stubTargetDependentEngine1) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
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
			Name:          "ruleFor" + file,
			SeverityLevel: engineapi.SeverityLow,
			Tags:          []string{"Recommended"},
			Description:   `Rule synthesized for target "` + file,
			ResourceURLs:  []string{"https://example.com/" + file},
		}
	}
	return descriptions, nil
}

func (e *stubTargetDependentEngine1) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.recordRun(ruleNames, options)
	return engineapi.EngineRunResults{}, nil
}

type stubApexGuruEngine struct{ stubRecordingEngine }

func (e *stubApexGuruEngine) Name() string { return "apexguru" }

func (e *stubApexGuruEngine) EngineVersion(context.Context) (string, error) { return "1.0.0", nil }

func (e *stubApexGuruEngine) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return []engineapi.RuleDescription{{
		Name:          "stubApexGuruRuleA",
		SeverityLevel: engineapi.SeverityHigh,
		Tags:          []string{"Recommended", "Performance"},
		Description:   "Some description for stubApexGuruRuleA",
		ResourceURLs:  []string{"https://example.com/stubApexGuruRuleA"},
	}}, nil
}

func (e *stubApexGuruEngine) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	return e.recordRun(ruleNames, options), nil
}

// ==== Helpers ====

// libPackageDir is the folder of the cmd package, which is the current
// folder when the test binary starts; tests change the current folder
// later with t.Chdir.
var libPackageDir = func() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return dir
}()

// libTestdata returns the absolute path of a file under testdata/lib.
func libTestdata(t testing.TB, parts ...string) string {
	t.Helper()
	return filepath.Join(append([]string{libPackageDir, "testdata", "lib"}, parts...)...)
}

// libReadFile returns the contents of a file.
func libReadFile(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// libComparisonFile reads a file under
// testdata/lib/fixtures/comparison-files/lib.
func libComparisonFile(t testing.TB, parts ...string) string {
	t.Helper()
	return libReadFile(t, libTestdata(t, append([]string{"fixtures", "comparison-files", "lib"}, parts...)...))
}

// libJoinedLogEvents joins the data of the Log events with line breaks and
// removes the styling.
func libJoinedLogEvents(events []spyDisplayEvent) string {
	var data []string
	for _, event := range events {
		if event.Type == spyEventLog {
			data = append(data, event.Data)
		}
	}
	return stripANSIStyles(strings.Join(data, "\n"))
}

// libForceColor turns on every color, as upstream's tests do with
// new Ansis(3), until the test ends.
func libForceColor(t testing.TB) {
	t.Helper()
	original := theme
	theme = detectColors(environment{vars: map[string]string{"FORCE_COLOR": "3"}})
	t.Cleanup(func() { theme = original })
}

// libNewAnalyzer creates a CodeAnalyzer that is closed when the test ends.
func libNewAnalyzer(t testing.TB, config *core.CodeAnalyzerConfig) *core.CodeAnalyzer {
	t.Helper()
	analyzer := core.NewCodeAnalyzer(config)
	t.Cleanup(func() { analyzer.Close() })
	return analyzer
}

// libAddPlugins adds plugins to an analyzer and fails the test on error.
func libAddPlugins(t testing.TB, analyzer *core.CodeAnalyzer, plugins ...engineapi.EnginePlugin) {
	t.Helper()
	for _, plugin := range plugins {
		if err := analyzer.AddEnginePlugin(context.Background(), plugin); err != nil {
			t.Fatal(err)
		}
	}
}

// libAnyFile is an existing file to create workspaces with where upstream
// uses package.json; which file it is does not matter to those tests.
func libAnyFile(t testing.TB) string {
	return libTestdata(t, "fixtures", "example-workspaces", "workspace-with-misc-files", "package.json")
}
