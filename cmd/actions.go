package cmd

import (
	"context"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// actionBase holds the dependencies the three actions share.
type actionBase struct {
	ConfigFactory    ConfigFactory
	PluginsFactory   EnginePluginsFactory
	LogListeners     []LogEventListener
	TelemetryEmitter TelemetryEmitter
	// FileSystem and Clock are used for the log file; the real ones when
	// nil.
	FileSystem FileSystem
	Clock      Clock
}

func (b actionBase) logWriter(config *core.CodeAnalyzerConfig) (*logFileWriter, error) {
	fileSystem := b.FileSystem
	if fileSystem == nil {
		fileSystem = realFileSystem{}
	}
	clock := b.Clock
	if clock == nil {
		clock = realClock{}
	}
	return logWriterFromConfig(config, clock, fileSystem)
}

func (b actionBase) telemetry() TelemetryEmitter {
	if b.TelemetryEmitter == nil {
		return noTelemetry{}
	}
	return b.TelemetryEmitter
}

func addPlugins(ctx context.Context, analyzer *core.CodeAnalyzer, plugins []engineapi.EnginePlugin) error {
	for _, plugin := range plugins {
		if err := analyzer.AddEnginePlugin(ctx, plugin); err != nil {
			return err
		}
	}
	return nil
}

func availableEngineNames(plugins []engineapi.EnginePlugin) []string {
	var names []string
	for _, plugin := range plugins {
		names = append(names, plugin.AvailableEngineNames()...)
	}
	return names
}

// RunDependencies are the collaborators of the run action.
type RunDependencies struct {
	actionBase
	ProgressListeners   []ProgressEventListener
	Writer              ResultsWriter
	ResultsViewer       ResultsViewer
	ActionSummaryViewer runActionSummaryViewer
}

// RunInput holds the flag values of the run command.
type RunInput struct {
	ConfigFile   string
	OutputFile   []string
	RuleSelector []string
	// SeverityThreshold is 0 when not given.
	SeverityThreshold core.SeverityLevel
	// Target is nil when not given.
	Target             []string
	TargetOrg          *string
	Workspace          []string
	IncludeFixes       bool
	IncludeSuggestions bool
	NoSuppressions     *bool
}

func executeRun(ctx context.Context, deps RunDependencies, input RunInput) error {
	var overrides *CLIOverrides
	if input.NoSuppressions != nil || input.TargetOrg != nil {
		overrides = &CLIOverrides{NoSuppressions: input.NoSuppressions, TargetOrg: input.TargetOrg}
	}
	config, err := deps.ConfigFactory.Create(input.ConfigFile, overrides)
	if err != nil {
		return err
	}
	logWriter, err := deps.logWriter(config)
	if err != nil {
		return err
	}
	deps.ActionSummaryViewer.ViewPreExecutionSummary(logWriter.LogDestination())
	logListeners := append(append([]LogEventListener{}, deps.LogListeners...), newLogEventLogger(logWriter))
	analyzer := core.NewCodeAnalyzer(config)
	defer analyzer.Close()
	for _, listener := range logListeners {
		listener.Listen(analyzer)
	}
	telemetryEventListener{emitter: deps.telemetry()}.Listen(analyzer)
	plugins := deps.PluginsFactory.Create()
	if err := addPlugins(ctx, analyzer, plugins); err != nil {
		return err
	}
	workspace, err := createWorkspace(ctx, analyzer, input.Workspace, input.Target)
	if err != nil {
		return err
	}
	for _, listener := range deps.ProgressListeners {
		if err := listener.Listen(analyzer); err != nil {
			return err
		}
	}
	selection, err := analyzer.SelectRules(ctx, input.RuleSelector, core.SelectOptions{Workspace: workspace})
	if err != nil {
		return err
	}
	results, err := analyzer.Run(ctx, selection, core.RunOptions{
		Workspace:          workspace,
		IncludeFixes:       input.IncludeFixes,
		IncludeSuggestions: input.IncludeSuggestions,
	})
	if err != nil {
		return err
	}
	emitEngineTelemetry(deps.telemetry(), "run", selection, results, availableEngineNames(plugins))
	for _, listener := range deps.ProgressListeners {
		listener.StopListening()
	}
	for _, listener := range logListeners {
		listener.StopListening()
	}
	if err := deps.Writer.Write(results); err != nil {
		return err
	}
	deps.ResultsViewer.View(results)
	deps.ActionSummaryViewer.ViewPostExecutionSummary(results, logWriter.LogDestination(), input.OutputFile)
	if input.SeverityThreshold != 0 {
		return checkSeverityThreshold(input.SeverityThreshold, results)
	}
	return nil
}

// checkSeverityThreshold returns an error whose exit code is the most
// severe level among the violations at or above the threshold.
func checkSeverityThreshold(threshold core.SeverityLevel, results *core.RunResults) error {
	exceeding := 0
	mostIntense := 0
	for level := threshold; level > 0; level-- {
		if count := results.ViolationCountOfSeverity(level); count > 0 {
			exceeding += count
			mostIntense = int(level)
		}
	}
	if exceeding == 0 {
		return nil
	}
	return &commandError{
		name:     "ThresholdExceeded",
		message:  getMessage(bundleRunAction, "error.severity-threshold-exceeded", exceeding, threshold.String()),
		exitCode: mostIntense,
	}
}

func emitEngineTelemetry(emitter TelemetryEmitter, command string, selection *core.RuleSelection, results *core.RunResults, engineNames []string) {
	selected := selection.EngineNames()
	for _, engineName := range engineNames {
		if !containsString(selected, engineName) {
			continue
		}
		emitter.EmitTelemetry(telemetrySource, telemetryEventName, engineapi.ObjectOf(
			"sfcaEvent", "engine_selection",
			"command", command,
			"engine", engineName,
			"ruleCount", len(selection.RulesFor(engineName)),
		))
		if results == nil {
			continue
		}
		violationCount := 0
		if engineResults, err := results.EngineRunResults(engineName); err == nil {
			violationCount = engineResults.ViolationCount()
		}
		emitter.EmitTelemetry(telemetrySource, telemetryEventName, engineapi.ObjectOf(
			"sfcaEvent", "engine_execution",
			"command", command,
			"engine", engineName,
			"violationCount", violationCount,
		))
	}
}

// RulesDependencies are the collaborators of the rules action.
type RulesDependencies struct {
	actionBase
	ProgressListeners   []ProgressEventListener
	ActionSummaryViewer rulesActionSummaryViewer
	Viewer              RuleViewer
	Writer              RulesWriter
}

// RulesInput holds the flag values of the rules command.  Nil slices are
// flags not given.
type RulesInput struct {
	ConfigFile   string
	RuleSelector []string
	OutputFile   []string
	Workspace    []string
	Target       []string
}

func executeRules(ctx context.Context, deps RulesDependencies, input RulesInput) error {
	config, err := deps.ConfigFactory.Create(input.ConfigFile, nil)
	if err != nil {
		return err
	}
	logWriter, err := deps.logWriter(config)
	if err != nil {
		return err
	}
	deps.ActionSummaryViewer.ViewPreExecutionSummary(logWriter.LogDestination())
	logListeners := append(append([]LogEventListener{}, deps.LogListeners...), newLogEventLogger(logWriter))
	analyzer := core.NewCodeAnalyzer(config)
	defer analyzer.Close()
	for _, listener := range logListeners {
		listener.Listen(analyzer)
	}
	telemetryEventListener{emitter: deps.telemetry()}.Listen(analyzer)
	plugins := deps.PluginsFactory.Create()
	if err := addPlugins(ctx, analyzer, plugins); err != nil {
		return err
	}
	workspacePaths := implicitWorkspace(input.Workspace, input.Target)
	var options core.SelectOptions
	if workspacePaths != nil {
		if options.Workspace, err = createWorkspace(ctx, analyzer, workspacePaths, input.Target); err != nil {
			return err
		}
	}
	for _, listener := range deps.ProgressListeners {
		if err := listener.Listen(analyzer); err != nil {
			return err
		}
	}
	selection, err := analyzer.SelectRules(ctx, input.RuleSelector, options)
	if err != nil {
		return err
	}
	emitEngineTelemetry(deps.telemetry(), "rules", selection, nil, availableEngineNames(plugins))
	for _, listener := range deps.ProgressListeners {
		listener.StopListening()
	}
	for _, listener := range logListeners {
		listener.StopListening()
	}
	var rules []*core.Rule
	for _, name := range analyzer.EngineNames() {
		rules = append(rules, selection.RulesFor(name)...)
	}
	if err := deps.Writer.Write(selection); err != nil {
		return err
	}
	deps.Viewer.View(rules)
	deps.ActionSummaryViewer.ViewPostExecutionSummary(selection, logWriter.LogDestination(), input.OutputFile)
	return nil
}

// implicitWorkspace is the workspace of the rules and config commands: the
// given one, or "." when only targets are given, or nil for none.
func implicitWorkspace(workspace, target []string) []string {
	if workspace != nil {
		return workspace
	}
	if target != nil {
		return []string{"."}
	}
	return nil
}

// ConfigDependencies are the collaborators of the config action.
type ConfigDependencies struct {
	actionBase
	ProgressListeners []ProgressEventListener
	// Writer is nil when no output file is given.
	Writer              ConfigWriter
	ActionSummaryViewer configActionSummaryViewer
	Viewer              ConfigViewer
}

// ConfigInput holds the flag values of the config command.
type ConfigInput struct {
	ConfigFile             string
	OutputFile             string
	RuleSelector           []string
	Workspace              []string
	Target                 []string
	IncludeUnmodifiedRules bool
	NoSuppressions         bool
}

func executeConfig(ctx context.Context, deps ConfigDependencies, input ConfigInput) error {
	userConfig, err := deps.ConfigFactory.Create(input.ConfigFile, nil)
	if err != nil {
		return err
	}
	logWriter, err := deps.logWriter(userConfig)
	if err != nil {
		return err
	}
	deps.ActionSummaryViewer.ViewPreExecutionSummary(logWriter.LogDestination())
	logListeners := append(append([]LogEventListener{}, deps.LogListeners...), newLogEventLogger(logWriter))
	userCore := core.NewCodeAnalyzer(userConfig)
	defer userCore.Close()
	for _, listener := range logListeners {
		listener.Listen(userCore)
	}
	telemetryEventListener{emitter: deps.telemetry()}.Listen(userCore)
	plugins := deps.PluginsFactory.Create()
	if err := addPlugins(ctx, userCore, plugins); err != nil {
		return err
	}

	enabled := userCore.EngineNames()
	var disabledEngines []string
	for _, name := range availableEngineNames(plugins) {
		if !containsString(enabled, name) {
			disabledEngines = append(disabledEngines, name)
		}
	}
	engines := engineapi.NewConfigObject()
	for _, name := range disabledEngines {
		engines.Set(name, engineapi.ObjectOf("disable_engine", true))
	}
	defaultConfig, err := core.ConfigFromObject(engineapi.ObjectOf("engines", engines), "")
	if err != nil {
		return err
	}
	defaultCoreForAllRules := core.NewCodeAnalyzer(defaultConfig)
	defer defaultCoreForAllRules.Close()
	defaultCoreForSelectRules := core.NewCodeAnalyzer(defaultConfig)
	defer defaultCoreForSelectRules.Close()
	for _, analyzer := range []*core.CodeAnalyzer{defaultCoreForAllRules, defaultCoreForSelectRules} {
		if err := addPlugins(ctx, analyzer, plugins); err != nil {
			return err
		}
	}

	workspacePaths := implicitWorkspace(input.Workspace, input.Target)
	options := make([]core.SelectOptions, 3)
	if workspacePaths != nil {
		for i, analyzer := range []*core.CodeAnalyzer{userCore, defaultCoreForAllRules, defaultCoreForSelectRules} {
			if options[i].Workspace, err = createWorkspace(ctx, analyzer, workspacePaths, input.Target); err != nil {
				return err
			}
		}
	}
	for _, listener := range deps.ProgressListeners {
		if err := listener.Listen(userCore, defaultCoreForAllRules, defaultCoreForSelectRules); err != nil {
			return err
		}
	}

	var userRules, allDefaultRules, selectedDefaultRules *core.RuleSelection
	var errs [3]error
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		userRules, errs[0] = userCore.SelectRules(ctx, input.RuleSelector, options[0])
	}()
	go func() {
		defer wg.Done()
		allDefaultRules, errs[1] = defaultCoreForAllRules.SelectRules(ctx, []string{"all"}, options[1])
	}()
	go func() {
		defer wg.Done()
		selectedDefaultRules, errs[2] = defaultCoreForSelectRules.SelectRules(ctx, input.RuleSelector, options[2])
	}()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	for _, listener := range deps.ProgressListeners {
		listener.StopListening()
	}
	for _, listener := range logListeners {
		listener.StopListening()
	}
	emitEngineTelemetry(deps.telemetry(), "config", userRules, nil, availableEngineNames(plugins))

	var relevantEngines []string
	for _, names := range [][]string{disabledEngines, userRules.EngineNames(), selectedDefaultRules.EngineNames()} {
		for _, name := range names {
			if !containsString(relevantEngines, name) {
				relevantEngines = append(relevantEngines, name)
			}
		}
	}
	model := &annotatedConfigModel{
		analyzer:               userCore,
		userRules:              userRules,
		allDefaultRules:        allDefaultRules,
		relevantEngines:        relevantEngines,
		includeUnmodifiedRules: input.IncludeUnmodifiedRules,
		includeSuppressions:    !input.NoSuppressions,
	}
	fileWritten := false
	if deps.Writer != nil {
		if fileWritten, err = deps.Writer.Write(model); err != nil {
			return err
		}
	}
	if !fileWritten {
		if err := deps.Viewer.View(model); err != nil {
			return err
		}
	}
	outfile := ""
	if fileWritten {
		outfile = input.OutputFile
	}
	deps.ActionSummaryViewer.ViewPostExecutionSummary(logWriter.LogDestination(), outfile)
	return nil
}
