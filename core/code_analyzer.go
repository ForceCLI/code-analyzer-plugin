// Package core is a port of @salesforce/code-analyzer-core 0.53.0: the
// configuration, rule selection, run orchestration, suppressions and output
// formats of Salesforce Code Analyzer.
//
// A client creates a CodeAnalyzer from a CodeAnalyzerConfig, adds engine
// plugins, selects rules with selectors, creates a workspace, runs the
// selected rules and formats the results:
//
//	config, err := core.ConfigFromFile("code-analyzer.yml")
//	analyzer := core.NewCodeAnalyzer(config)
//	defer analyzer.Close()
//	err = analyzer.AddEnginePlugin(ctx, plugin)
//	selection, err := analyzer.SelectRules(ctx, []string{"Recommended"}, core.SelectOptions{})
//	workspace, err := analyzer.CreateWorkspace(ctx, []string{"."}, nil)
//	results, err := analyzer.Run(ctx, selection, core.RunOptions{Workspace: workspace})
//	text, err := results.ToFormattedOutput(core.OutputFormatJSON)
package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Workspace is the set of files to analyze.  *engineapi.Workspace
// implements it, and CreateWorkspace returns one.
type Workspace interface {
	// ID returns the identifier of the workspace.
	ID() string
	// Root returns the longest folder that contains every workspace path,
	// and false when there is none.
	Root() (string, bool)
	// RawFilesAndFolders returns the paths the workspace was created with,
	// without redundant paths.
	RawFilesAndFolders() []string
	// RawTargets returns the targets, and false when the whole workspace is
	// targeted.
	RawTargets() ([]string, bool)
	// TargetedFiles returns the files engines analyze.
	TargetedFiles() ([]string, error)
	// WorkspaceFiles returns every file of the workspace.
	WorkspaceFiles() ([]string, error)
}

// SelectOptions are the options of SelectRules.
type SelectOptions struct {
	// Workspace limits the rules to those that apply to its files; nil for
	// all rules.
	Workspace Workspace
}

// RunOptions are the options of Run.
type RunOptions struct {
	// Workspace holds the files to analyze.
	Workspace Workspace
	// IncludeFixes asks engines for fixes when they have them.
	IncludeFixes bool
	// IncludeSuggestions asks engines for suggestions when they have them.
	IncludeSuggestions bool
}

// APIVersioner is implemented by engine plugins built for a version of the
// engine API other than engineapi.APIVersion.
type APIVersioner interface {
	APIVersion() float64
}

// CodeAnalyzer adds engines, selects their rules and runs them.  Listeners
// added with OnEvent receive log, telemetry and progress events.  Call Close
// when done to remove the temporary working folders.
type CodeAnalyzer struct {
	config            *CodeAnalyzerConfig
	tempFolder        *tempFolder
	clock             engineapi.Clock
	uniqueIDGenerator UniqueIDGenerator

	listenersMu sync.Mutex
	listeners   map[EventType][]func(Event)
	emitMu      sync.Mutex

	mu                        sync.Mutex
	engineNames               []string
	engines                   map[string]engineapi.Engine
	uninstantiableEngineNames []string
	uninstantiableEngines     map[string]error
	engineConfigs             map[string]*engineapi.ConfigObject
	engineConfigDescriptions  map[string]ConfigDescription
	rulesCache                map[string][]*Rule
	errorCallbacks            map[string]func()
	ruleDiscoveryProgress     engineProgressAggregator
	suppressionsMap           *SuppressionsMap
	totalInlineSuppressed     int
	totalBulkSuppressed       int
	bulkSuppressionQuotas     *BulkSuppressionQuotas
	currentWorkspaceRoot      string
	fileProcessingMu          sync.Mutex
	fileProcessingInProgress  map[string]*sync.WaitGroup
}

// NewCodeAnalyzer returns a CodeAnalyzer that uses the operating system's
// file system for its working folders.
func NewCodeAnalyzer(config *CodeAnalyzerConfig) *CodeAnalyzer {
	return NewCodeAnalyzerWithFileSystem(config, RealFileSystem{})
}

// NewCodeAnalyzerWithFileSystem returns a CodeAnalyzer that creates its
// working folders with fileSystem.
func NewCodeAnalyzerWithFileSystem(config *CodeAnalyzerConfig, fileSystem FileSystem) *CodeAnalyzer {
	return &CodeAnalyzer{
		config:                   config,
		tempFolder:               newTempFolder(fileSystem, config.RootWorkingFolder()),
		clock:                    engineapi.RealClock{},
		uniqueIDGenerator:        &RuntimeUniqueIDGenerator{},
		listeners:                map[EventType][]func(Event){},
		engines:                  map[string]engineapi.Engine{},
		uninstantiableEngines:    map[string]error{},
		engineConfigs:            map[string]*engineapi.ConfigObject{},
		engineConfigDescriptions: map[string]ConfigDescription{},
		rulesCache:               map[string][]*Rule{},
		errorCallbacks:           map[string]func(){},
		suppressionsMap:          NewSuppressionsMap(),
		bulkSuppressionQuotas:    NewBulkSuppressionQuotas(),
		fileProcessingInProgress: map[string]*sync.WaitGroup{},
	}
}

// SetClock replaces the clock used for event timestamps and working folder
// names.  It is for tests.
func (c *CodeAnalyzer) SetClock(clock engineapi.Clock) {
	c.clock = clock
}

// SetUniqueIDGenerator replaces the generator of workspace and telemetry
// identifiers.  It is for tests.
func (c *CodeAnalyzer) SetUniqueIDGenerator(generator UniqueIDGenerator) {
	c.uniqueIDGenerator = generator
}

// Close removes the temporary working folder unless a part of it was marked
// to be kept, as upstream does when the process exits.
func (c *CodeAnalyzer) Close() error {
	return c.tempFolder.removeRootIfNotKept()
}

// Config returns the configuration the CodeAnalyzer was created with.
func (c *CodeAnalyzer) Config() *CodeAnalyzerConfig {
	return c.config
}

// CreateWorkspace creates a workspace of files and folders, which may be
// relative to the current directory.  targets, when not empty, limits the
// files engines analyze; each target must lie in one of the workspace
// paths.  Files that match the configured ignores are left out of the
// targeted files.
func (c *CodeAnalyzer) CreateWorkspace(ctx context.Context, filesAndFolders []string, targets []string) (Workspace, error) {
	workspaceID := c.uniqueIDGenerator.LocallyUniqueID("workspace")
	validated := []string{}
	for _, f := range filesAndFolders {
		abs, err := validateFileOrFolder(f)
		if err != nil {
			return nil, err
		}
		validated = append(validated, abs)
	}
	if len(validated) == 0 {
		return nil, errors.New(getMessage("AtLeastOneFileOrFolderMustBeIncludedInWorkspace"))
	}
	var validatedTargets []string
	if len(targets) > 0 {
		validatedTargets = []string{}
		for _, t := range targets {
			abs, err := validateFileOrFolder(t)
			if err != nil {
				return nil, err
			}
			if err := validateTargetLivesWithinWorkspace(abs, validated); err != nil {
				return nil, err
			}
			validatedTargets = append(validatedTargets, abs)
		}
	}
	workspace := &workspaceImpl{delegate: engineapi.NewWorkspace(workspaceID, validated, validatedTargets, c.config.Ignores().Files)}
	if _, err := workspace.WorkspaceFiles(); err != nil {
		return nil, err
	}
	if _, err := workspace.TargetedFiles(); err != nil {
		return nil, err
	}
	return workspace, nil
}

// AddEnginePlugin creates and adds the engines of a plugin.  An engine that
// cannot be created is reported as an UninstantiableEngineError violation
// when rules are run; an engine disabled in the configuration is not added.
func (c *CodeAnalyzer) AddEnginePlugin(ctx context.Context, plugin engineapi.EnginePlugin) error {
	engineNames, err := availableEngineNames(plugin)
	if err != nil {
		return err
	}
	if versioner, ok := plugin.(APIVersioner); ok && versioner.APIVersion() > engineapi.APIVersion {
		c.emitLogEvent(LogLevelWarn, getMessage("EngineFromFutureApiDetected", versioner.APIVersion(),
			`"`+strings.Join(engineNames, `","`)+`"`, float64(engineapi.APIVersion)))
	}
	for _, engineName := range engineNames {
		c.createAndAddEngineIfValid(ctx, engineName, plugin)
	}
	return nil
}

func availableEngineNames(plugin engineapi.EnginePlugin) (names []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(getMessage("PluginErrorFromGetAvailableEngineNames", panicMessage(r)))
		}
	}()
	return plugin.AvailableEngineNames(), nil
}

func panicMessage(r any) string {
	if e, ok := r.(error); ok {
		return e.Error()
	}
	return fmt.Sprint(r)
}

// EngineNames returns the names of the added engines.
func (c *CodeAnalyzer) EngineNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.engineNames...)
}

// EngineConfig returns the resolved configuration of an engine, with all
// values and not only those the user wrote.  For a disabled engine it is
// the user's configuration.
func (c *CodeAnalyzer) EngineConfig(engineName string) (*engineapi.ConfigObject, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if config, ok := c.engineConfigs[engineName]; ok {
		return config, nil
	}
	return nil, errors.New(getMessage("FailedToGetEngineConfig", engineName))
}

// EngineConfigDescription describes the top-level fields of an engine's
// configuration.
func (c *CodeAnalyzer) EngineConfigDescription(engineName string) (ConfigDescription, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if description, ok := c.engineConfigDescriptions[engineName]; ok {
		return description, nil
	}
	return ConfigDescription{}, errors.New(getMessage("FailedToGetEngineConfigDescription", engineName))
}

// OnEvent adds a listener for the events of one type.  Listeners are called
// one at a time, possibly from different goroutines, and must not call
// methods of the CodeAnalyzer.
func (c *CodeAnalyzer) OnEvent(eventType EventType, listener func(Event)) {
	c.listenersMu.Lock()
	defer c.listenersMu.Unlock()
	c.listeners[eventType] = append(c.listeners[eventType], listener)
}

// SelectRules selects the rules that match any of the selectors.  A
// selector is an engine name, a rule name, a tag, a severity name or
// number, or "all"; a colon intersects selectors, a comma unites them and
// parentheses group.  No selectors means "Recommended".  Rules disabled in
// the configuration are left out.
func (c *CodeAnalyzer) SelectRules(ctx context.Context, selectors []string, options SelectOptions) (*RuleSelection, error) {
	c.emitEvent(RuleSelectionProgressEvent{Timestamp: c.clock.Now(), PercentComplete: 0})
	if len(selectors) == 0 {
		selectors = []string{engineapi.TagRecommended}
	}
	selectorObjects := make([]Selector, len(selectors))
	for i, s := range selectors {
		selector, err := ToSelector(s)
		if err != nil {
			return nil, err
		}
		selectorObjects[i] = selector
	}

	allRules, err := c.getAllRules(ctx, options.Workspace)
	if err != nil {
		return nil, err
	}

	selection := NewRuleSelection()
	disabledRules := []string{}
	for _, rule := range allRules {
		matches := false
		for _, s := range selectorObjects {
			if rule.matchesRuleSelector(s) {
				matches = true
				break
			}
		}
		if !matches {
			continue
		}
		override := c.config.RuleOverrideFor(rule.EngineName(), rule.Name())
		if override.Disabled != nil && *override.Disabled {
			disabledRules = append(disabledRules, rule.EngineName()+":"+rule.Name())
			continue
		}
		selection.AddRule(rule)
	}
	if len(disabledRules) > 0 {
		c.emitLogEvent(LogLevelInfo, getMessage("RulesDisabledInConfig", len(disabledRules), strings.Join(disabledRules, ", ")))
	}
	c.emitEvent(RuleSelectionProgressEvent{Timestamp: c.clock.Now(), PercentComplete: 100})
	return selection, nil
}

// engineRun holds the outcome of one engine's RunRules for Run.
type engineRun struct {
	results *EngineRunResults
	err     error
}

// Run runs the selected rules on the workspace.  Engines run concurrently;
// their results are post-processed (validated, filtered by suppressions and
// delivered in an EngineResultsEvent) in the order of the selection's
// engines, and the run results list the engines in that order followed by
// the engines that could not be created.  An engine that fails is reported
// as an UnexpectedEngineError violation; an engine that returns invalid
// violations makes Run fail.
func (c *CodeAnalyzer) Run(ctx context.Context, selection *RuleSelection, options RunOptions) (*RunResults, error) {
	c.mu.Lock()
	c.totalInlineSuppressed = 0
	c.totalBulkSuppressed = 0
	c.mu.Unlock()
	c.suppressionsMap.clear()
	c.bulkSuppressionQuotas.clear()

	workspace := options.Workspace
	if root, ok := workspace.Root(); ok && root != "" {
		c.currentWorkspaceRoot = root
	} else {
		c.currentWorkspaceRoot = c.config.ConfigRoot()
	}

	runningWith := engineapi.NewConfigObject()
	runningWith.Set("filesAndFolders", stringsToAny(workspace.RawFilesAndFolders()))
	if targets, ok := workspace.RawTargets(); ok {
		runningWith.Set("targets", stringsToAny(targets))
	}
	c.emitLogEvent(LogLevelDebug, getMessage("RunningWithWorkspace", jsonStringify(runningWith, "")))

	engApiWorkspace := toEngAPIWorkspace(workspace)
	runWorkingFolderName := "run-" + engineapi.FormatDateTime(c.clock)
	if _, err := c.tempFolder.makeSubfolder(runWorkingFolderName); err != nil {
		return nil, err
	}

	engineNames := selection.EngineNames()
	runs := make([]engineRun, len(engineNames))
	// When bulk suppressions are configured, each engine's bulk
	// suppressions are applied only after those of the engines before it,
	// so that the shared quotas are consumed in the same order on every
	// run. Upstream consumes them in the order the engines finish. Without
	// bulk suppressions, each engine's results are post-processed and
	// reported as soon as it finishes, as upstream does.
	turns := make([]chan struct{}, len(engineNames)+1)
	for i := range turns {
		turns[i] = make(chan struct{})
	}
	close(turns[0])
	var wg sync.WaitGroup
	for i, engineName := range engineNames {
		wg.Add(1)
		go func(i int, engineName string) {
			defer wg.Done()
			defer close(turns[i+1])
			runs[i] = c.runEngine(ctx, engineName, selection, runWorkingFolderName, engApiWorkspace, options, turns[i])
		}(i, engineName)
	}
	if c.config.PreserveAllWorkingFolders() {
		path, err := c.tempFolder.getPath(runWorkingFolderName)
		if err != nil {
			return nil, err
		}
		c.emitLogEvent(LogLevelDebug, getMessage("AllWorkingFoldersKept", path))
	}
	wg.Wait()
	for _, run := range runs {
		if run.err != nil {
			return nil, run.err
		}
	}

	if err := c.tempFolder.removeIfNotKept(runWorkingFolderName); err != nil {
		return nil, err
	}

	runResults := NewRunResults(c.clock, "")
	for _, run := range runs {
		runResults.AddEngineRunResults(run.results)
	}
	c.mu.Lock()
	for _, engineName := range c.uninstantiableEngineNames {
		runResults.AddEngineRunResults(newUninstantiableEngineRunResults(engineName, c.uninstantiableEngines[engineName]))
	}
	inline, bulk := c.totalInlineSuppressed, c.totalBulkSuppressed
	c.mu.Unlock()
	if !c.config.SuppressionsEnabled() {
		return runResults, nil
	}
	if inline > 0 {
		c.emitLogEvent(LogLevelInfo, getMessage("InlineSuppressedViolationsCount", inline))
	}
	if bulk > 0 {
		c.emitLogEvent(LogLevelInfo, getMessage("BulkSuppressedViolationsCount", bulk))
	}
	return runResults, nil
}

func (c *CodeAnalyzer) runEngine(ctx context.Context, engineName string, selection *RuleSelection, runWorkingFolderName string,
	workspace *engineapi.Workspace, options RunOptions, turn <-chan struct{}) engineRun {
	workingFolder, err := c.tempFolder.makeSubfolder(runWorkingFolderName, engineName)
	if err != nil {
		<-turn
		return engineRun{err: err}
	}
	if c.config.PreserveAllWorkingFolders() {
		c.tempFolder.markToBeKept(runWorkingFolderName, engineName)
	}
	engineRunOptions := engineapi.RunOptions{
		LogFolder:          c.config.LogFolder(),
		WorkingFolder:      workingFolder,
		Workspace:          workspace,
		IncludeFixes:       options.IncludeFixes,
		IncludeSuggestions: options.IncludeSuggestions,
	}
	errorCallback := func() {
		if !c.tempFolder.isKept(runWorkingFolderName, engineName) {
			c.emitLogEvent(LogLevelDebug, getMessage("EngineWorkingFolderKeptDueToError", engineName, workingFolder))
			c.tempFolder.markToBeKept(runWorkingFolderName, engineName)
		}
	}
	results, err := c.runEngineAndValidateResults(ctx, engineName, selection, engineRunOptions, errorCallback, turn)
	if err != nil {
		return engineRun{err: err}
	}
	if err := c.tempFolder.removeIfNotKept(runWorkingFolderName, engineName); err != nil {
		return engineRun{err: err}
	}
	return engineRun{results: results}
}

func (c *CodeAnalyzer) runEngineAndValidateResults(ctx context.Context, engineName string, selection *RuleSelection,
	runOptions engineapi.RunOptions, errorCallback func(), turn <-chan struct{}) (*EngineRunResults, error) {
	c.emitEvent(EngineRunProgressEvent{Timestamp: c.clock.Now(), EngineName: engineName, PercentComplete: 0})
	rules := selection.RulesFor(engineName)
	ruleNames := make([]string, len(rules))
	for i, r := range rules {
		ruleNames[i] = r.Name()
	}
	c.emitLogEvent(LogLevelDebug, getMessage("RunningEngineWithRules", engineName, jsonStringify(ruleNames, "")))

	engine := c.getEngine(engineName)
	c.setErrorCallback(engineName, errorCallback)
	apiResults, runErr := callRunRules(ctx, engine, ruleNames, runOptions)
	c.setErrorCallback(engineName, nil)
	if runErr != nil {
		errorCallback()
		version, _ := engine.EngineVersion(ctx)
		return newUnexpectedErrorEngineRunResults(engineName, version, runErr), nil
	}

	if err := validateEngineRunResults(engineName, apiResults, selection); err != nil {
		return nil, err
	}
	version, err := engine.EngineVersion(ctx)
	if err != nil {
		return nil, err
	}
	engineRunResults, err := NewEngineRunResults(engineName, version, apiResults, selection)
	if err != nil {
		return nil, err
	}
	engineRunResults = c.applyInlineSuppressionsToEngineResults(engineRunResults)
	if c.config.SuppressionsEnabled() && len(c.config.BulkSuppressions()) > 0 {
		<-turn
	}
	engineRunResults = c.applyBulkSuppressionsToEngineResults(engineRunResults)

	c.emitEvent(EngineRunProgressEvent{Timestamp: c.clock.Now(), EngineName: engineName, PercentComplete: 100})
	c.emitLogEvent(LogLevelDebug, getMessage("FinishedRunningEngine", engineName))
	c.emitEvent(EngineResultsEvent{Timestamp: c.clock.Now(), Results: engineRunResults})
	return engineRunResults, nil
}

// callRunRules runs an engine's rules and turns a panic into an error, as
// upstream turns a thrown exception into an UnexpectedEngineError.
func callRunRules(ctx context.Context, engine engineapi.Engine, ruleNames []string, options engineapi.RunOptions) (results engineapi.EngineRunResults, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(panicMessage(r))
		}
	}()
	return engine.RunRules(ctx, ruleNames, options)
}

func (c *CodeAnalyzer) suppressionLogger() SuppressionLogger {
	return func(level string, message string) {
		logLevel := LogLevelDebug
		switch level {
		case "error":
			logLevel = LogLevelError
		case "warn":
			logLevel = LogLevelWarn
		}
		c.emitLogEvent(logLevel, message)
	}
}

func (c *CodeAnalyzer) applyInlineSuppressionsToEngineResults(results *EngineRunResults) *EngineRunResults {
	if !c.config.SuppressionsEnabled() {
		return results
	}
	violations := results.Violations()
	if len(violations) == 0 {
		return results
	}
	filePaths := uniqueViolationFiles(violations)
	if len(filePaths) == 0 {
		return results
	}
	c.processFilesForSuppressions(filePaths)
	filtered := ProcessSuppressions(violations, c.suppressionLogger(), c.suppressionsMap)
	suppressedCount := len(violations) - len(filtered)
	if suppressedCount == 0 {
		return results
	}
	c.mu.Lock()
	c.totalInlineSuppressed += suppressedCount
	c.mu.Unlock()
	return results.withViolations(filtered)
}

func (c *CodeAnalyzer) applyBulkSuppressionsToEngineResults(results *EngineRunResults) *EngineRunResults {
	if !c.config.SuppressionsEnabled() {
		return results
	}
	violations := results.Violations()
	if len(violations) == 0 {
		return results
	}
	bulkConfig := c.config.BulkSuppressions()
	if len(bulkConfig) == 0 {
		return results
	}
	workspaceRoot := c.currentWorkspaceRoot
	if workspaceRoot == "" {
		workspaceRoot = c.config.ConfigRoot()
	}
	bulkResult := ApplyBulkSuppressions(violations, bulkConfig, c.bulkSuppressionQuotas, workspaceRoot)
	if bulkResult.SuppressedCount == 0 {
		return results
	}
	c.mu.Lock()
	c.totalBulkSuppressed += bulkResult.SuppressedCount
	c.mu.Unlock()
	return results.withViolations(bulkResult.UnsuppressedViolations)
}

// processFilesForSuppressions parses the suppression markers of the files
// that are not yet cached.  A file that another engine is parsing is
// waited for instead of parsed twice.
func (c *CodeAnalyzer) processFilesForSuppressions(filePaths []string) {
	var waits []*sync.WaitGroup
	for _, filePath := range filePaths {
		if c.suppressionsMap.Has(filePath) {
			continue
		}
		c.fileProcessingMu.Lock()
		wait, inProgress := c.fileProcessingInProgress[filePath]
		if !inProgress {
			wait = &sync.WaitGroup{}
			wait.Add(1)
			c.fileProcessingInProgress[filePath] = wait
		}
		c.fileProcessingMu.Unlock()
		if !inProgress {
			ExtractSuppressionsFromFiles([]string{filePath}, c.suppressionsMap, c.suppressionLogger())
			c.fileProcessingMu.Lock()
			delete(c.fileProcessingInProgress, filePath)
			c.fileProcessingMu.Unlock()
			wait.Done()
		}
		waits = append(waits, wait)
	}
	for _, wait := range waits {
		wait.Wait()
	}
}

func (c *CodeAnalyzer) getAllRules(ctx context.Context, workspace Workspace) ([]*Rule, error) {
	cacheKey := ""
	if workspace != nil {
		cacheKey = "workspace:" + workspace.ID()
	} else {
		cwd, _ := os.Getwd()
		cacheKey = "cwd:" + cwd
	}
	c.mu.Lock()
	cached, ok := c.rulesCache[cacheKey]
	c.mu.Unlock()
	if ok {
		return cached, nil
	}

	engineNames := c.EngineNames()
	c.ruleDiscoveryProgress.reset(engineNames)
	var engApiWorkspace *engineapi.Workspace
	if workspace != nil {
		engApiWorkspace = toEngAPIWorkspace(workspace)
	}
	rulesWorkingFolderName := "rules-" + engineapi.FormatDateTime(c.clock)
	if _, err := c.tempFolder.makeSubfolder(rulesWorkingFolderName); err != nil {
		return nil, err
	}

	// Upstream starts every engine's describeRules before any of them
	// finishes, so for engines that do their work synchronously all their
	// progress and log events come first, engine by engine, and the
	// completion of each engine follows in engine order.  The two loops
	// reproduce that order.
	type describeResult struct {
		descriptions  []engineapi.RuleDescription
		err           error
		errorCallback func()
	}
	describeResults := make([]describeResult, len(engineNames))
	for i, engineName := range engineNames {
		workingFolder, err := c.tempFolder.makeSubfolder(rulesWorkingFolderName, engineName)
		if err != nil {
			return nil, err
		}
		if c.config.PreserveAllWorkingFolders() {
			c.tempFolder.markToBeKept(rulesWorkingFolderName, engineName)
		}
		describeOptions := engineapi.DescribeOptions{
			Workspace:     engApiWorkspace,
			WorkingFolder: workingFolder,
			LogFolder:     c.config.LogFolder(),
		}
		errorCallback := func() {
			if !c.tempFolder.isKept(rulesWorkingFolderName, engineName) {
				c.emitLogEvent(LogLevelDebug, getMessage("EngineWorkingFolderKeptDueToError", engineName, workingFolder))
				c.tempFolder.markToBeKept(rulesWorkingFolderName, engineName)
			}
		}
		c.emitLogEvent(LogLevelDebug, getMessage("GatheringRulesFromEngine", engineName))
		c.setErrorCallback(engineName, errorCallback)
		descriptions, err := callDescribeRules(ctx, c.getEngine(engineName), describeOptions)
		c.setErrorCallback(engineName, nil)
		describeResults[i] = describeResult{descriptions: descriptions, err: err, errorCallback: errorCallback}
	}

	allRules := []*Rule{}
	for i, engineName := range engineNames {
		result := describeResults[i]
		rules, err := c.toRules(engineName, result.descriptions, result.err, result.errorCallback)
		if err != nil {
			return nil, err
		}
		if err := c.tempFolder.removeIfNotKept(rulesWorkingFolderName, engineName); err != nil {
			return nil, err
		}
		allRules = append(allRules, rules...)
	}
	if c.config.PreserveAllWorkingFolders() {
		path, err := c.tempFolder.getPath(rulesWorkingFolderName)
		if err != nil {
			return nil, err
		}
		c.emitLogEvent(LogLevelDebug, getMessage("AllWorkingFoldersKept", path))
	}
	c.mu.Lock()
	c.rulesCache[cacheKey] = allRules
	c.mu.Unlock()
	if err := c.tempFolder.removeIfNotKept(rulesWorkingFolderName); err != nil {
		return nil, err
	}
	return allRules, nil
}

// toRules handles the outcome of an engine's DescribeRules: a failure makes
// the engine uninstantiable, and the descriptions become rules with the
// configured overrides applied.
func (c *CodeAnalyzer) toRules(engineName string, descriptions []engineapi.RuleDescription, err error, errorCallback func()) ([]*Rule, error) {
	if err != nil {
		errorCallback()
		c.addUninstantiableEngine(engineName, err)
		c.emitLogEvent(LogLevelError, getMessage("PluginErrorWhenGettingRules", engineName, err.Error()+"\n\n"+
			getMessage("InstructionsToIgnoreErrorAndDisableEngine", engineName)))
		return []*Rule{}, nil
	}
	c.emitLogEvent(LogLevelDebug, getMessage("FinishedGatheringRulesFromEngine", len(descriptions), engineName))

	seen := map[string]bool{}
	for _, d := range descriptions {
		if seen[d.Name] {
			return nil, errors.New(getMessage("EngineReturnedMultipleRulesWithSameName", engineName, d.Name))
		}
		seen[d.Name] = true
	}
	rules := make([]*Rule, len(descriptions))
	for i, d := range descriptions {
		rules[i] = NewRule(engineName, c.updateRuleDescriptionWithOverrides(engineName, d))
	}
	c.updateRuleGatheringProgressFor(engineName, 100)
	return rules, nil
}

func callDescribeRules(ctx context.Context, engine engineapi.Engine, options engineapi.DescribeOptions) (descriptions []engineapi.RuleDescription, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(panicMessage(r))
		}
	}()
	return engine.DescribeRules(ctx, options)
}

func (c *CodeAnalyzer) updateRuleGatheringProgressFor(engineName string, percentComplete float64) {
	c.ruleDiscoveryProgress.setProgressFor(engineName, percentComplete)
	c.emitEvent(RuleSelectionProgressEvent{Timestamp: c.clock.Now(), PercentComplete: c.ruleDiscoveryProgress.aggregatedProgressPercentage()})
}

func (c *CodeAnalyzer) updateRuleDescriptionWithOverrides(engineName string, desc engineapi.RuleDescription) engineapi.RuleDescription {
	override := c.config.RuleOverrideFor(engineName, desc.Name)
	if override.Severity != nil && desc.SeverityLevel != *override.Severity {
		c.emitLogEvent(LogLevelDebug, getMessage("RulePropertyOverridden", FieldSeverity, desc.Name, engineName,
			int(desc.SeverityLevel), int(*override.Severity)))
		desc.SeverityLevel = *override.Severity
	}
	if override.Tags != nil {
		oldTags := jsonStringify(desc.Tags, "")
		newTags := jsonStringify(override.Tags, "")
		if oldTags != newTags {
			c.emitLogEvent(LogLevelDebug, getMessage("RulePropertyOverridden", FieldTags, desc.Name, engineName, oldTags, newTags))
			desc.Tags = override.Tags
		}
	}
	return desc
}

func (c *CodeAnalyzer) emitEvent(event Event) {
	c.listenersMu.Lock()
	listeners := append([]func(Event){}, c.listeners[event.Type()]...)
	c.listenersMu.Unlock()
	c.emitMu.Lock()
	defer c.emitMu.Unlock()
	for _, listener := range listeners {
		listener(event)
	}
}

func (c *CodeAnalyzer) emitLogEvent(logLevel LogLevel, message string) {
	if c.config.LogLevel() < logLevel {
		return
	}
	c.emitEvent(LogEvent{Timestamp: c.clock.Now(), LogLevel: logLevel, Message: message})
}

func (c *CodeAnalyzer) setErrorCallback(engineName string, callback func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if callback == nil {
		delete(c.errorCallbacks, engineName)
	} else {
		c.errorCallbacks[engineName] = callback
	}
}

func (c *CodeAnalyzer) errorCallback(engineName string) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.errorCallbacks[engineName]
}

func (c *CodeAnalyzer) addUninstantiableEngine(engineName string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.uninstantiableEngines[engineName]; !ok {
		c.uninstantiableEngineNames = append(c.uninstantiableEngineNames, engineName)
	}
	c.uninstantiableEngines[engineName] = err
}

func (c *CodeAnalyzer) getEngine(engineName string) engineapi.Engine {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.engines[engineName]
}

func (c *CodeAnalyzer) createAndAddEngineIfValid(ctx context.Context, engineName string, plugin engineapi.EnginePlugin) {
	c.mu.Lock()
	_, exists := c.engines[engineName]
	c.mu.Unlock()
	if exists {
		c.emitLogEvent(LogLevelError, getMessage("DuplicateEngine", engineName))
		return
	}
	engineOverrides := c.config.EngineOverridesFor(engineName)

	engineConfigDescription, err := describeEngineConfig(plugin, engineName)
	if err != nil {
		c.failEngineCreation(engineName, err)
		return
	}
	c.mu.Lock()
	c.engineConfigDescriptions[engineName] = toConfigDescription(engineConfigDescription, engineName, engineOverrides)
	c.mu.Unlock()

	if isTruthy(engineapi.ValueUsingCaseInsensitiveKey(engineOverrides, FieldDisableEngine)) {
		c.emitLogEvent(LogLevelDebug, getMessage("EngineDisabled", engineName, FieldEngines+"."+engineName+"."+FieldDisableEngine))
		c.mu.Lock()
		c.engineConfigs[engineName] = engineOverrides
		c.mu.Unlock()
		return
	}

	extractor := engineapi.NewConfigValueExtractor(engineOverrides, FieldEngines+"."+engineName, c.config.ConfigRoot())
	extractor.AddKeysThatBypassValidation([]string{FieldDisableEngine})

	engineConfig, err := createEngineConfig(ctx, plugin, engineName, extractor)
	if err != nil {
		c.failEngineCreation(engineName, err)
		return
	}
	engine, err := createEngine(ctx, plugin, engineName, engineConfig)
	if err != nil {
		c.failEngineCreation(engineName, err)
		return
	}
	if engineName != engine.Name() {
		c.emitLogEvent(LogLevelError, getMessage("EngineNameContradiction", engineName, engine.Name()))
		return
	}
	resolvedConfig := engineConfig.Clone()
	if resolvedConfig == nil {
		resolvedConfig = engineapi.NewConfigObject()
	}
	resolvedConfig.Set(FieldDisableEngine, false)
	c.mu.Lock()
	c.engines[engineName] = engine
	c.engineNames = append(c.engineNames, engineName)
	c.engineConfigs[engineName] = resolvedConfig
	c.mu.Unlock()
	c.listenToEngineEvents(engineName, engine)
	c.emitLogEvent(LogLevelDebug, getMessage("EngineAdded", engineName))
}

func (c *CodeAnalyzer) failEngineCreation(engineName string, err error) {
	c.addUninstantiableEngine(engineName, err)
	c.emitLogEvent(LogLevelError, getMessage("PluginErrorWhenCreatingEngine", engineName, err.Error()+"\n\n"+
		getMessage("InstructionsToIgnoreErrorAndDisableEngine", engineName)))
}

func describeEngineConfig(plugin engineapi.EnginePlugin, engineName string) (description engineapi.ConfigDescription, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(panicMessage(r))
		}
	}()
	return plugin.DescribeEngineConfig(engineName), nil
}

func createEngineConfig(ctx context.Context, plugin engineapi.EnginePlugin, engineName string, extractor *engineapi.ConfigValueExtractor) (config *engineapi.ConfigObject, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(panicMessage(r))
		}
	}()
	return plugin.CreateEngineConfig(ctx, engineName, extractor)
}

func createEngine(ctx context.Context, plugin engineapi.EnginePlugin, engineName string, config *engineapi.ConfigObject) (engine engineapi.Engine, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(panicMessage(r))
		}
	}()
	return plugin.CreateEngine(ctx, engineName, config)
}

// listenToEngineEvents forwards an engine's events as core events.  An
// engine's error log also calls the error callback of the engine's current
// describe or run, which keeps its working folder.
func (c *CodeAnalyzer) listenToEngineEvents(engineName string, engine engineapi.Engine) {
	engine.OnEvent(func(event engineapi.Event) {
		switch e := event.(type) {
		case engineapi.LogEvent:
			if c.config.LogLevel() >= e.LogLevel {
				c.emitEvent(EngineLogEvent{Timestamp: c.clock.Now(), EngineName: engine.Name(), LogLevel: e.LogLevel, Message: e.Message})
			}
			if e.LogLevel == engineapi.LogLevelError {
				if callback := c.errorCallback(engineName); callback != nil {
					callback()
				}
			}
		case engineapi.TelemetryEvent:
			c.emitEvent(EngineTelemetryEvent{
				Timestamp:  c.clock.Now(),
				EngineName: engine.Name(),
				EventName:  e.EventName,
				UUID:       c.uniqueIDGenerator.UniversallyUniqueID(),
				Data:       e.Data,
			})
		case engineapi.DescribeRulesProgressEvent:
			c.updateRuleGatheringProgressFor(engine.Name(), e.PercentComplete)
		case engineapi.RunRulesProgressEvent:
			c.emitEvent(EngineRunProgressEvent{
				Timestamp:       c.clock.Now(),
				EngineName:      engine.Name(),
				Message:         e.Message,
				PercentComplete: e.PercentComplete,
			})
		}
	})
}

// workspaceImpl is the Workspace that CreateWorkspace returns.
type workspaceImpl struct {
	delegate *engineapi.Workspace
}

func (w *workspaceImpl) ID() string                        { return w.delegate.ID() }
func (w *workspaceImpl) Root() (string, bool)              { return w.delegate.Root() }
func (w *workspaceImpl) RawFilesAndFolders() []string      { return w.delegate.RawFilesAndFolders() }
func (w *workspaceImpl) RawTargets() ([]string, bool)      { return w.delegate.RawTargets() }
func (w *workspaceImpl) TargetedFiles() ([]string, error)  { return w.delegate.TargetedFiles() }
func (w *workspaceImpl) WorkspaceFiles() ([]string, error) { return w.delegate.WorkspaceFiles() }

// toEngAPIWorkspace returns the engine API workspace of a workspace.  A
// workspace that CreateWorkspace did not create is copied without its
// ignore patterns, as upstream does.
func toEngAPIWorkspace(workspace Workspace) *engineapi.Workspace {
	switch w := workspace.(type) {
	case *workspaceImpl:
		return w.delegate
	case *engineapi.Workspace:
		return w
	}
	targets, ok := workspace.RawTargets()
	if !ok {
		targets = nil
	}
	return engineapi.NewWorkspace(workspace.ID(), workspace.RawFilesAndFolders(), targets, nil)
}

func validateFileOrFolder(fileOrFolder string) (string, error) {
	abs := toAbsolutePath(fileOrFolder)
	if _, err := os.Stat(abs); err != nil {
		return "", errors.New(getMessage("FileOrFolderDoesNotExist", abs))
	}
	return abs, nil
}

func validateTargetLivesWithinWorkspace(target string, workspaceFilesAndFolders []string) error {
	for _, workspacePath := range workspaceFilesAndFolders {
		if strings.HasPrefix(target, workspacePath) {
			return nil
		}
	}
	return errors.New(getMessage("TargetMustLiveWithinWorkspace", target, jsonStringify(workspaceFilesAndFolders, "")))
}

func validateEngineRunResults(engineName string, results engineapi.EngineRunResults, selection *RuleSelection) error {
	for _, violation := range results.Violations {
		if _, err := selection.Rule(engineName, violation.RuleName); err != nil {
			return errors.New(getMessage("EngineReturnedViolationForUnselectedRule", engineName, violation.RuleName))
		}
		if len(violation.CodeLocations) == 0 {
			return errors.New(getMessage("EngineReturnedViolationWithEmptyCodeLocationArray", engineName, violation.RuleName))
		}
		for _, location := range violation.CodeLocations {
			if err := validateCodeLocation(location, engineName, violation.RuleName); err != nil {
				return err
			}
		}
		if violation.PrimaryLocationIndex < 0 || violation.PrimaryLocationIndex > len(violation.CodeLocations)-1 {
			return errors.New(getMessage("EngineReturnedViolationWithInvalidPrimaryLocationIndex",
				engineName, violation.RuleName, violation.PrimaryLocationIndex, len(violation.CodeLocations)))
		}
		for _, fix := range violation.Fixes {
			if err := validateCodeLocation(fix.Location, engineName, violation.RuleName); err != nil {
				return err
			}
		}
		for _, suggestion := range violation.Suggestions {
			if err := validateCodeLocation(suggestion.Location, engineName, violation.RuleName); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCodeLocation(location engineapi.CodeLocation, engineName, ruleName string) error {
	absFile := toAbsolutePath(location.File)
	info, err := os.Stat(absFile)
	if err != nil {
		return errors.New(getMessage("EngineReturnedViolationWithCodeLocationFileThatDoesNotExist", engineName, ruleName, absFile))
	}
	if !info.Mode().IsRegular() {
		return errors.New(getMessage("EngineReturnedViolationWithCodeLocationFileAsFolder", engineName, ruleName, absFile))
	}
	if !isValidLineOrColumn(location.StartLine) {
		return errors.New(getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn", engineName, ruleName, "startLine", location.StartLine))
	}
	if !isValidLineOrColumn(location.StartColumn) {
		return errors.New(getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn", engineName, ruleName, "startColumn", location.StartColumn))
	}
	if location.EndLine != nil {
		if !isValidLineOrColumn(*location.EndLine) {
			return errors.New(getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn", engineName, ruleName, "endLine", *location.EndLine))
		} else if *location.EndLine < location.StartLine {
			return errors.New(getMessage("EngineReturnedViolationWithCodeLocationWithEndLineBeforeStartLine", engineName, ruleName, *location.EndLine, location.StartLine))
		}
		if location.EndColumn != nil {
			if !isValidLineOrColumn(*location.EndColumn) {
				return errors.New(getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn", engineName, ruleName, "endColumn", *location.EndColumn))
			} else if *location.EndLine == location.StartLine && *location.EndColumn < location.StartColumn {
				return errors.New(getMessage("EngineReturnedViolationWithCodeLocationWithEndColumnBeforeStartColumnOnSameLine", engineName, ruleName, *location.EndColumn, location.StartColumn))
			}
		}
	}
	return nil
}

func isValidLineOrColumn(value int) bool {
	return value >= 1 && value <= math.MaxInt
}

// toConfigDescription adds the disable_engine field, which every engine
// has, before the engine's own fields, and a generic overview when the
// engine has none.
func toConfigDescription(engineDescription engineapi.ConfigDescription, engineName string, engineOverrides *engineapi.ConfigObject) ConfigDescription {
	overview := engineDescription.Overview
	if overview == "" {
		overview = getMessage("GenericEngineConfigOverview", strings.ToUpper(engineName))
	}
	fields := []ConfigFieldDescription{{
		ConfigFieldDescription: engineapi.ConfigFieldDescription{
			Field:           FieldDisableEngine,
			DescriptionText: getMessage("EngineConfigFieldDescription_disable_engine", engineName),
			ValueType:       "boolean",
			DefaultValue:    false,
		},
		WasSuppliedByUser: wasFieldSuppliedByUser(engineOverrides, FieldDisableEngine),
	}}
	for _, field := range engineDescription.FieldDescriptions {
		description := ConfigFieldDescription{
			ConfigFieldDescription: field,
			WasSuppliedByUser:      wasFieldSuppliedByUser(engineOverrides, field.Field),
		}
		replaced := false
		for i := range fields {
			if fields[i].Field == field.Field {
				fields[i] = description
				replaced = true
				break
			}
		}
		if !replaced {
			fields = append(fields, description)
		}
	}
	return ConfigDescription{Overview: overview, FieldDescriptions: fields}
}

// wasFieldSuppliedByUser reports whether the first key matching the field
// without regard to case has a value other than null.
func wasFieldSuppliedByUser(engineOverrides *engineapi.ConfigObject, fieldName string) bool {
	lower := strings.ToLower(fieldName)
	for _, key := range engineOverrides.Keys() {
		if strings.ToLower(key) == lower {
			value, _ := engineOverrides.Get(key)
			return value != nil
		}
	}
	return false
}
