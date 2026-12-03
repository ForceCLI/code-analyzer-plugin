package eslint

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/flatconfig"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// EngineName is the name of the eslint engine.
const EngineName = "eslint"

// EngineVersion is the version of the upstream engine this package ports.
const EngineVersion = "0.48.0"

// TagFixable is the tag of rules whose violations ESLint can fix.
const TagFixable = "Fixable"

// Engine is the eslint engine.  It describes the rules of the base
// configurations that apply to the workspace and runs the rules that are
// ported to Go.
type Engine struct {
	engineapi.EventEmitter
	config Config

	mu              sync.Mutex
	userConfigInfos map[string]*userConfigInfo
	contexts        map[string]*eslintContext
	// userConfigs caches the evaluated flat configuration files.
	userConfigs map[string]*loadedUserConfig
	// normalized caches the validated options of base configuration
	// entries (normalizedOptions).
	normalized sync.Map
}

// NewEngine creates the eslint engine with a resolved configuration.
func NewEngine(config Config) *Engine {
	return &Engine{config: config, userConfigInfos: map[string]*userConfigInfo{}, contexts: map[string]*eslintContext{}, userConfigs: map[string]*loadedUserConfig{}}
}

func (e *Engine) Name() string {
	return EngineName
}

func (e *Engine) EngineVersion(context.Context) (string, error) {
	return EngineVersion, nil
}

// Config returns the configuration of the engine.
func (e *Engine) Config() Config {
	return e.config
}

// eslintContext ports upstream's ESLintContext: the files to scan and the
// highest severity each rule has for any of them.
type eslintContext struct {
	baseDirectory string
	filesToScan   []string
	ruleStatus    map[string]int
	configs       *configArray
}

// DescribeRules returns the rules that the base configurations turn on for
// at least one file of the workspace, sorted by name.  Without a
// workspace, it uses one file of each relevant extension.
func (e *Engine) DescribeRules(ctx context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.EmitDescribeRulesProgressEvent(0)
	userConfig := e.userConfigInfo(options.Workspace)
	e.EmitLogEvent(engineapi.LogLevelFine, "Detected the following state regarding the user's ESLint configuration: "+userConfig.String())
	if err := userConfigError(e.config, userConfig); err != nil {
		return nil, err
	}
	if file := userConfig.ChosenUserConfigFile(); file != "" {
		e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("ApplyingFlatConfigFile", file))
	} else if discovered := userConfig.DiscoveredConfigFile(); discovered != "" {
		cwd, _ := os.Getwd()
		e.EmitLogEvent(engineapi.LogLevelInfo, getMessage("UnusedESLintConfigFile",
			makeRelativeTo(cwd, discovered), makeRelativeTo(e.config.ConfigRoot, discovered)))
	}
	if ignoreFile := userConfig.ChosenUserIgnoreFile(); ignoreFile != "" {
		e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("IgnoringLegacyIgnoreFile", ignoreFile))
	}

	e.EmitDescribeRulesProgressEvent(10)
	eslintCtx, err := e.eslintContext(options.Workspace, func(percent float64) {
		e.EmitDescribeRulesProgressEvent(10 + 80*(percent/100))
	})
	if err != nil {
		return nil, err
	}

	descriptions := []engineapi.RuleDescription{}
	for name, status := range eslintCtx.ruleStatus {
		// A rule that every file turns off is not selectable, since its
		// options are not known.
		if status == 0 {
			continue
		}
		info, ok := LookupRule(name)
		if !ok || info.Deprecated {
			continue
		}
		descriptions = append(descriptions, toRuleDescription(info, status))
	}
	e.EmitDescribeRulesProgressEvent(95)
	collator := collate.New(language.English)
	slices.SortStableFunc(descriptions, func(a, b engineapi.RuleDescription) int {
		return collator.CompareString(a.Name, b.Name)
	})
	e.EmitDescribeRulesProgressEvent(100)
	return descriptions, nil
}

// RunRules runs the selected rules that are ported to Go on the files to
// scan, as upstream's runRules runs ESLint. Selected rules without a Go
// implementation are not run; a warning gives their number.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.EmitRunRulesProgressEvent(0, "")
	userConfig := e.userConfigInfo(options.Workspace)
	if err := userConfigError(e.config, userConfig); err != nil {
		return engineapi.EngineRunResults{}, err
	}
	eslintCtx, err := e.eslintContext(options.Workspace, func(percent float64) {
		e.EmitRunRulesProgressEvent(30*(percent/100), "")
	})
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	if len(eslintCtx.filesToScan) == 0 {
		e.EmitRunRulesProgressEvent(100, "")
		return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
	}
	if unported := unportedRules(ruleNames); len(unported) > 0 {
		e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("RulesNotPorted", len(unported), len(ruleNames)))
		e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("RulesNotPortedList", strings.Join(unported, ", ")))
	}
	results := e.runFiles(eslintCtx, ruleNames)
	emitProcessWarnings(results)
	for _, result := range results {
		if result.err != nil {
			if re, ok := result.err.(*linter.RuleError); ok {
				return engineapi.EngineRunResults{}, errors.New(ruleErrorMessage(re))
			}
			return engineapi.EngineRunResults{}, result.err
		}
	}
	specified := map[string]bool{}
	for _, name := range ruleNames {
		specified[name] = true
	}
	violations := e.toViolations(results, specified, options.IncludeFixes, options.IncludeSuggestions)
	e.EmitRunRulesProgressEvent(100, "")
	return engineapi.EngineRunResults{Violations: violations}, nil
}

func (e *Engine) cacheKey(workspace *engineapi.Workspace) string {
	if workspace != nil {
		return "workspace:" + workspace.ID()
	}
	cwd, _ := os.Getwd()
	return "cwd:" + cwd
}

func (e *Engine) userConfigInfo(workspace *engineapi.Workspace) *userConfigInfo {
	key := e.cacheKey(workspace)
	e.mu.Lock()
	defer e.mu.Unlock()
	info, ok := e.userConfigInfos[key]
	if !ok {
		info = newUserConfigInfo(e.config, workspace, e.EmitLogEvent)
		e.userConfigInfos[key] = info
	}
	return info
}

// userConfigError returns the error that a legacy configuration or
// ignore file applies, for which upstream delegates to its ESLint v8
// engine, which this port does not include. A flat configuration file is
// applied (see loadUserConfig).
func userConfigError(config Config, info *userConfigInfo) error {
	if info.State() != LegacyUserConfig {
		return nil
	}
	if file := info.ChosenUserConfigFile(); file != "" {
		advice := getMessage("TurnOffAutoDiscoveryToUseBaseConfig")
		if config.ESLintConfigFile != "" {
			advice = getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")
		}
		return errors.New(getMessage("LegacyConfigFileNotSupported", file, advice))
	}
	advice := getMessage("TurnOffAutoDiscoveryToUseBaseConfig")
	if config.ESLintIgnoreFile != "" {
		advice = getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_ignore_file")
	}
	return errors.New(getMessage("LegacyIgnoreFileNotSupported", info.ChosenUserIgnoreFile(), advice))
}

type loadedUserConfig struct {
	once   sync.Once
	config *userFlatConfig
	err    error
}

// loadUserConfig evaluates the flat configuration file that applies, once
// per engine, as upstream's createESLintOptions loads it. It returns nil
// when no file applies. The error is the engine error: Node.js's message
// for an error that loading the file gives upstream too, or
// UserConfigFileNotSupported for a construct the port does not apply.
func (e *Engine) loadUserConfig(info *userConfigInfo) (*userFlatConfig, error) {
	file := info.ChosenUserConfigFile()
	if file == "" || info.State() != FlatUserConfig {
		return nil, nil
	}
	e.mu.Lock()
	loaded, ok := e.userConfigs[file]
	if !ok {
		loaded = &loadedUserConfig{}
		e.userConfigs[file] = loaded
	}
	e.mu.Unlock()
	loaded.once.Do(func() {
		loaded.config, loaded.err = loadUserFlatConfig(file)
		if loaded.err != nil {
			loaded.err = e.userConfigLoadError(file, loaded.err)
		}
	})
	return loaded.config, loaded.err
}

func (e *Engine) userConfigLoadError(file string, err error) error {
	var moduleErr *flatconfig.ModuleError
	if errors.As(err, &moduleErr) {
		return errors.New(moduleErr.Message)
	}
	return e.unsupportedUserConfig(file, err)
}

func (e *Engine) unsupportedUserConfig(file string, err error) error {
	advice := getMessage("TurnOffAutoDiscoveryToUseBaseConfig")
	if e.config.ESLintConfigFile != "" {
		advice = getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")
	}
	return errors.New(getMessage("UserConfigFileNotSupported", file, err.Error(), advice))
}

// newConfigArray returns the configuration array of a workspace: ESLint's
// defaults, the base configuration and the user's objects.
func (e *Engine) newConfigArray(baseDirectory string, elements []configElement, user *userFlatConfig) *configArray {
	configs := newConfigArray(baseDirectory, elements, user)
	configs.cssLanguage = func(file string) bool {
		return !e.config.DisableSLDSBaseConfig && e.fileKind(file) == kindCSS
	}
	configs.validateOptions = e.validateUserOptions
	return configs
}

// validateUserOptions validates the options that the user's configuration
// gives a rule that is on, as ESLint's validateRulesConfig validates the
// options of every rule that is on.
func (e *Engine) validateUserOptions(name string, entry ruleEntry) error {
	rule := ruleDefinition(name)
	if rule == nil {
		return nil
	}
	var options []any
	for _, raw := range entry.Options {
		var v any
		if err := json.Unmarshal(raw, &v); err == nil {
			options = append(options, v)
		}
	}
	if _, err := e.normalizedOptions(name, rule, entry, options); err != nil {
		return &configError{"Error", err.Error()}
	}
	return nil
}

// configLookupError converts an error of the configuration lookup of a
// file to the engine error.
func (e *Engine) configLookupError(err error, file string, configs *configArray) error {
	var ce *configError
	if errors.As(err, &ce) {
		return errors.New(configs.explainConfigError(ce, file))
	}
	if configs.user != nil {
		return e.unsupportedUserConfig(configs.user.file, err)
	}
	return err
}

// eslintContext ports ESLintContextFactory.calculateESLintContext,
// including its progress events, with the base configuration array of
// this port in place of ESLint's calculateConfigForFile.
func (e *Engine) eslintContext(workspace *engineapi.Workspace, emitProgress func(float64)) (*eslintContext, error) {
	key := e.cacheKey(workspace)
	e.mu.Lock()
	cached, ok := e.contexts[key]
	e.mu.Unlock()
	if ok {
		return cached, nil
	}
	userConfig := e.userConfigInfo(workspace)
	ws := newESLintWorkspace(workspace, e.config.ConfigRoot, e.config.FileExtensions, userConfig.ChosenUserConfigFile())
	baseDirectory, err := ws.BaseDirectory()
	if err != nil {
		return nil, err
	}
	elements := createBaseConfigArray(e.config)
	user, err := e.loadUserConfig(userConfig)
	if err != nil {
		return nil, err
	}
	configs := e.newConfigArray(baseDirectory, elements, user)
	emitProgress(5)

	preIgnored, err := ws.preIgnoredFilesToScan()
	if err != nil {
		return nil, err
	}
	if len(preIgnored) > 0 {
		if index := emptyFilesIndex(elements); index >= 0 {
			encoded, _ := engineapi.MarshalJSONNoEscape(preIgnored[0])
			return nil, errors.New(getMessage("InvalidConfigArrayFiles", string(encoded), index))
		}
	}
	// ESLint's isPathIgnored looks up the configuration of each file: a
	// file that is ignored, outside the base directory or that no element
	// with files patterns matches is not scanned.
	var files []string
	fileConfigs := map[string]*fileConfiguration{}
	for _, file := range preIgnored {
		config, status, err := configs.configFor(file)
		if err != nil {
			return nil, e.configLookupError(err, file, configs)
		}
		if status == statusMatched {
			files = append(files, file)
			fileConfigs[file] = config
		}
	}
	result := &eslintContext{baseDirectory: baseDirectory, filesToScan: files, ruleStatus: map[string]int{}, configs: configs}
	emitProgress(10)

	for i, file := range files {
		emitProgress(10 + 75*(float64(i+1)/float64(len(files))))
		for name, entry := range fileConfigs[file].rules {
			if existing, ok := result.ruleStatus[name]; !ok || existing < entry.Severity {
				result.ruleStatus[name] = entry.Severity
			}
		}
	}
	emitProgress(90)
	emitProgress(95)
	emitProgress(100)

	e.mu.Lock()
	e.contexts[key] = result
	e.mu.Unlock()
	return result, nil
}

func toRuleDescription(info RuleInfo, status int) engineapi.RuleDescription {
	severity := info.Severity
	tags := slices.Clone(info.Tags)
	if info.RuleSet == "" {
		severity = severityForCustomRule(info.Type, status)
		tags = tagsForCustomRule(info.Type)
	}
	url := info.URL
	// The lwc-platform rules link to a repository that only Salesforce
	// employees can reach, so upstream leaves their URLs out.
	if strings.Contains(url, "://git.soma") {
		url = ""
	}
	if info.Fixable != "" {
		tags = append(tags, TagFixable)
	}
	urls := []string{}
	if url != "" {
		urls = append(urls, url)
	}
	return engineapi.RuleDescription{
		Name:          info.Name,
		SeverityLevel: severity,
		Tags:          tags,
		Description:   info.Description,
		ResourceURLs:  urls,
	}
}

// severityForCustomRule gives a rule that upstream's rule mappings do not
// list the severity upstream gives custom rules: Info for rules the
// configuration sets to "warn", High for problems, Low for layout rules
// and Moderate for the rest.
func severityForCustomRule(ruleType string, status int) engineapi.SeverityLevel {
	switch {
	case status == 1:
		return engineapi.SeverityInfo
	case ruleType == "problem":
		return engineapi.SeverityHigh
	case ruleType == "layout":
		return engineapi.SeverityLow
	}
	return engineapi.SeverityModerate
}

func tagsForCustomRule(ruleType string) []string {
	tags := []string{engineapi.TagRecommended}
	switch ruleType {
	case "layout":
		tags = append(tags, engineapi.TagCodeStyle)
	case "problem":
		tags = append(tags, engineapi.TagErrorProne)
	case "suggestion":
		tags = append(tags, engineapi.TagBestPractices)
	}
	return append(tags, engineapi.TagCustom)
}

func makeRelativeTo(folder, file string) string {
	if !strings.HasSuffix(folder, string(filepath.Separator)) {
		folder += string(filepath.Separator)
	}
	return strings.TrimPrefix(file, folder)
}
