package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Names of the fields of the code analyzer configuration.
const (
	FieldConfigRoot                  = "config_root"
	FieldLogFolder                   = "log_folder"
	FieldLogLevel                    = "log_level"
	FieldRootWorkingFolder           = "root_working_folder"          // hidden
	FieldPreserveAllWorkingFolders   = "preserve_all_working_folders" // hidden
	FieldSuppressions                = "suppressions"
	FieldDisableSuppressions         = "disable_suppressions"
	FieldRules                       = "rules"
	FieldEngines                     = "engines"
	FieldSeverity                    = "severity"
	FieldTags                        = "tags"
	FieldDisabled                    = "disabled"
	FieldDisableEngine               = "disable_engine"
	FieldIgnores                     = "ignores"
	FieldFiles                       = "files"
	fieldBulkSuppressionsPlaceholder = "bulk_suppressions"
)

// RuleOverride holds the user's overrides of one rule.  A nil field is not
// overridden.
type RuleOverride struct {
	Severity *SeverityLevel
	Tags     []string
	Disabled *bool
}

// RuleOverrides maps rule names to overrides, in the order of the
// configuration.
type RuleOverrides struct {
	names     []string
	overrides map[string]RuleOverride
}

// RuleNames returns the names of the overridden rules as the user wrote
// them.
func (r RuleOverrides) RuleNames() []string {
	return append([]string{}, r.names...)
}

// Get returns the override of a rule, matching the name exactly first and
// then without regard to case.
func (r RuleOverrides) Get(ruleName string) (RuleOverride, bool) {
	if override, ok := r.overrides[ruleName]; ok {
		return override, true
	}
	lower := strings.ToLower(ruleName)
	for _, name := range r.names {
		if strings.ToLower(name) == lower {
			return r.overrides[name], true
		}
	}
	return RuleOverride{}, false
}

// Len returns the number of overridden rules.
func (r RuleOverrides) Len() int {
	return len(r.names)
}

func (r *RuleOverrides) set(ruleName string, override RuleOverride) {
	if r.overrides == nil {
		r.overrides = map[string]RuleOverride{}
	}
	if _, ok := r.overrides[ruleName]; !ok {
		r.names = append(r.names, ruleName)
	}
	r.overrides[ruleName] = override
}

// Ignores holds the glob patterns of files to leave out of the targets.
type Ignores struct {
	Files []string
}

// BulkSuppressionRule suppresses violations of the selected rules in a file
// or folder.  MaxSuppressedViolations is nil when all matching violations
// are suppressed.
type BulkSuppressionRule struct {
	RuleSelector            string
	MaxSuppressedViolations *float64
	Reason                  string
}

// BulkSuppressionEntry holds the bulk suppression rules of one file or
// folder path, relative to the workspace root or absolute.
type BulkSuppressionEntry struct {
	Path  string
	Rules []BulkSuppressionRule
}

// Suppressions holds the suppression settings.  BulkSuppressions keeps the
// order of the configuration; it is nil for the default configuration.
type Suppressions struct {
	DisableSuppressions bool
	BulkSuppressions    []BulkSuppressionEntry
}

// ConfigFieldDescription describes one field of a configuration.
type ConfigFieldDescription struct {
	engineapi.ConfigFieldDescription
	// WasSuppliedByUser reports whether the user's configuration gave a
	// value for the field.
	WasSuppliedByUser bool
}

// ConfigDescription describes the top-level fields of a configuration, in
// the order they are documented.
type ConfigDescription struct {
	Overview          string
	FieldDescriptions []ConfigFieldDescription
}

// Field returns the description of the named field.
func (d ConfigDescription) Field(name string) (ConfigFieldDescription, bool) {
	for _, field := range d.FieldDescriptions {
		if field.Field == name {
			return field, true
		}
	}
	return ConfigFieldDescription{}, false
}

type topLevelConfig struct {
	configRoot                string
	logFolder                 string
	logLevel                  LogLevel
	suppressions              Suppressions
	rules                     []string
	ruleOverrides             map[string]RuleOverrides
	engines                   *engineapi.ConfigObject
	ignores                   Ignores
	rootWorkingFolder         string
	preserveAllWorkingFolders bool
}

// defaultConfig holds the default values.  Like upstream, which computes
// them when the module loads, they are computed when the package is
// initialized.
var defaultConfig topLevelConfig

func init() {
	resetDefaultConfig()
}

// resetDefaultConfig recomputes the defaults from the current directory and
// the temporary directory.
func resetDefaultConfig() {
	cwd, _ := os.Getwd()
	defaultConfig = topLevelConfig{
		configRoot:        cwd,
		logFolder:         tempDir(),
		logLevel:          LogLevelDebug,
		suppressions:      Suppressions{},
		ruleOverrides:     map[string]RuleOverrides{},
		engines:           engineapi.NewConfigObject(),
		ignores:           Ignores{Files: []string{}},
		rootWorkingFolder: tempDir(),
	}
}

// CodeAnalyzerConfig is a code analyzer configuration.
type CodeAnalyzerConfig struct {
	config topLevelConfig
}

// ConfigWithDefaults returns a configuration with only default values.
func ConfigWithDefaults() *CodeAnalyzerConfig {
	return &CodeAnalyzerConfig{config: defaultConfig}
}

// ConfigFromFile reads a YAML (.yaml, .yml) or JSON (.json) configuration
// file.  Relative paths in it are relative to the file's folder unless it
// sets config_root.
func ConfigFromFile(file string) (*CodeAnalyzerConfig, error) {
	file = toAbsolutePath(file)
	if _, err := os.Stat(file); err != nil {
		return nil, errors.New(getMessage("ConfigFileDoesNotExist", file))
	}
	contents, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	text := string(contents)
	if text == "" {
		text = "{}"
	}
	switch strings.ToLower(filepath.Ext(file)) {
	case ".json":
		return ConfigFromJSONString(text, filepath.Dir(file))
	case ".yaml", ".yml":
		return ConfigFromYAMLString(text, filepath.Dir(file))
	}
	return nil, errors.New(getMessage("ConfigFileExtensionUnsupported", file, "json,yaml,yml"))
}

// ConfigFromJSONString parses a JSON configuration.  configRoot is the folder
// relative paths are relative to unless the configuration sets
// config_root; the current directory when empty.
func ConfigFromJSONString(jsonString, configRoot string) (*CodeAnalyzerConfig, error) {
	data, err := engineapi.ParseJSON([]byte(jsonString))
	if err != nil {
		return nil, errors.New(getMessage("ConfigContentFailedToParse", err.Error()))
	}
	object, err := validateParsedConfig(data, false)
	if err != nil {
		return nil, err
	}
	return ConfigFromObject(object, configRoot)
}

// ConfigFromYAMLString parses a YAML configuration.  configRoot is as for
// ConfigFromJSONString.
func ConfigFromYAMLString(yamlString, configRoot string) (*CodeAnalyzerConfig, error) {
	data, err := engineapi.ParseYAML([]byte(yamlString))
	if err != nil {
		return nil, errors.New(getMessage("ConfigContentFailedToParse", err.Error()))
	}
	object, err := validateParsedConfig(data, data == nil && yamlDocumentIsEmpty(yamlString))
	if err != nil {
		return nil, err
	}
	return ConfigFromObject(object, configRoot)
}

// yamlDocumentIsEmpty reports whether js-yaml loads the text as undefined
// rather than null: js-yaml appends a newline to text that lacks one, drops a
// leading byte order mark, and returns undefined when no more than one
// character follows the leading spaces.  A document of only comments loads
// as null.
func yamlDocumentIsEmpty(yamlString string) bool {
	if yamlString != "" && !strings.HasSuffix(yamlString, "\n") && !strings.HasSuffix(yamlString, "\r") {
		yamlString += "\n"
	}
	yamlString = strings.TrimPrefix(yamlString, "\uFEFF")
	return len(strings.TrimLeft(yamlString, " ")) <= 1
}

func validateParsedConfig(data any, undefined bool) (*engineapi.ConfigObject, error) {
	if undefined {
		return nil, errors.New(getMessage("ConfigContentNotAnObject", "undefined"))
	}
	if data == nil {
		return engineapi.NewConfigObject(), nil
	}
	object, ok := data.(*engineapi.ConfigObject)
	if !ok {
		return nil, errors.New(getMessage("ConfigContentNotAnObject", engineapi.DataType(data)))
	}
	return object, nil
}

// ConfigFromObject builds a configuration from parsed values.  configRoot is
// as for ConfigFromJSONString.
func ConfigFromObject(rawConfig *engineapi.ConfigObject, configRoot string) (*CodeAnalyzerConfig, error) {
	if rawConfig == nil {
		rawConfig = engineapi.NewConfigObject()
	}
	if rawRoot, _ := rawConfig.Get(FieldConfigRoot); isTruthy(rawRoot) {
		root, err := validateAbsoluteFolder(rawRoot, FieldConfigRoot)
		if err != nil {
			return nil, err
		}
		configRoot = root
	} else if configRoot == "" {
		configRoot, _ = os.Getwd()
	}
	extractor := engineapi.NewConfigValueExtractor(rawConfig, "", configRoot)
	extractor.AddKeysThatBypassValidation([]string{FieldPreserveAllWorkingFolders, FieldRootWorkingFolder})
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{FieldConfigRoot, FieldLogFolder, FieldLogLevel,
		FieldRules, FieldEngines, FieldIgnores, FieldSuppressions}); err != nil {
		return nil, err
	}
	config := topLevelConfig{configRoot: configRoot}
	var err error
	if config.logFolder, err = extractor.ExtractFolder(FieldLogFolder, defaultConfig.logFolder); err != nil {
		return nil, err
	}
	if config.logLevel, err = extractLogLevel(extractor); err != nil {
		return nil, err
	}
	if config.suppressions, err = extractSuppressionsValue(extractor); err != nil {
		return nil, err
	}
	if config.rootWorkingFolder, err = extractor.ExtractFolder(FieldRootWorkingFolder, defaultConfig.rootWorkingFolder); err != nil {
		return nil, err
	}
	if config.preserveAllWorkingFolders, err = extractor.ExtractBoolean(FieldPreserveAllWorkingFolders, false); err != nil {
		return nil, err
	}
	if config.rules, config.ruleOverrides, err = extractRulesValue(extractor); err != nil {
		return nil, err
	}
	if config.engines, err = extractEnginesValue(extractor); err != nil {
		return nil, err
	}
	if config.ignores, err = extractIgnoresValue(extractor); err != nil {
		return nil, err
	}
	return &CodeAnalyzerConfig{config: config}, nil
}

// isTruthy reports whether a value is truthy in JavaScript.
func isTruthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case float64:
		return v != 0 && v == v
	}
	return true
}

// ConfigDescription describes the top-level fields of the configuration.
func (c *CodeAnalyzerConfig) ConfigDescription() ConfigDescription {
	field := func(name, valueType string, defaultValue any, supplied bool) ConfigFieldDescription {
		return ConfigFieldDescription{
			ConfigFieldDescription: engineapi.ConfigFieldDescription{
				Field:           name,
				DescriptionText: getMessage("ConfigFieldDescription_" + name),
				ValueType:       valueType,
				DefaultValue:    defaultValue,
			},
			WasSuppliedByUser: supplied,
		}
	}
	return ConfigDescription{
		Overview: getMessage("ConfigOverview"),
		FieldDescriptions: []ConfigFieldDescription{
			field(FieldConfigRoot, "string", nil, c.config.configRoot != defaultConfig.configRoot),
			field(FieldLogFolder, "string", nil, c.config.logFolder != defaultConfig.logFolder),
			field(FieldLogLevel, "number", float64(LogLevelDebug), c.config.logLevel != defaultConfig.logLevel),
			field(FieldRules, "object", engineapi.NewConfigObject(), len(c.config.rules) > 0),
			field(FieldEngines, "object", engineapi.NewConfigObject(), c.config.engines.Len() > 0),
			field(FieldIgnores, "object", engineapi.ObjectOf(FieldFiles, []any{}), len(c.config.ignores.Files) > 0),
			field(FieldSuppressions, "object", engineapi.ObjectOf(FieldDisableSuppressions, false),
				c.config.suppressions.DisableSuppressions || c.config.suppressions.BulkSuppressions != nil),
		},
	}
}

// LogFolder returns the absolute path of the folder for log files.
func (c *CodeAnalyzerConfig) LogFolder() string { return c.config.logFolder }

// LogLevel returns the level at which to log messages to log files.
func (c *CodeAnalyzerConfig) LogLevel() LogLevel { return c.config.logLevel }

// SuppressionsEnabled reports whether suppression markers and bulk
// suppressions are applied; true unless suppressions.disable_suppressions
// is set.
func (c *CodeAnalyzerConfig) SuppressionsEnabled() bool {
	return !c.config.suppressions.DisableSuppressions
}

// Suppressions returns the suppression settings.
func (c *CodeAnalyzerConfig) Suppressions() Suppressions { return c.config.suppressions }

// BulkSuppressions returns the bulk suppression rules by path.
func (c *CodeAnalyzerConfig) BulkSuppressions() []BulkSuppressionEntry {
	if c.config.suppressions.BulkSuppressions == nil {
		return []BulkSuppressionEntry{}
	}
	return c.config.suppressions.BulkSuppressions
}

// ConfigRoot returns the absolute folder that paths in the configuration may
// be relative to.
func (c *CodeAnalyzerConfig) ConfigRoot() string { return c.config.configRoot }

// PreserveAllWorkingFolders reports whether the temporary working folders
// are kept even when no engine reports an error.
func (c *CodeAnalyzerConfig) PreserveAllWorkingFolders() bool {
	return c.config.preserveAllWorkingFolders
}

// RootWorkingFolder returns the folder the temporary working folders are
// created in.
func (c *CodeAnalyzerConfig) RootWorkingFolder() string { return c.config.rootWorkingFolder }

// EngineNamesWithRuleOverrides returns the names of the engines that have
// rule overrides, as the user wrote them.
func (c *CodeAnalyzerConfig) EngineNamesWithRuleOverrides() []string {
	return append([]string{}, c.config.rules...)
}

// RuleOverridesFor returns the rule overrides of an engine, matching the
// engine name exactly first and then without regard to case.
func (c *CodeAnalyzerConfig) RuleOverridesFor(engineName string) RuleOverrides {
	if overrides, ok := c.config.ruleOverrides[engineName]; ok {
		return overrides
	}
	lower := strings.ToLower(engineName)
	for _, name := range c.config.rules {
		if strings.ToLower(name) == lower {
			return c.config.ruleOverrides[name]
		}
	}
	return RuleOverrides{}
}

// RuleOverrideFor returns the overrides of one rule.
func (c *CodeAnalyzerConfig) RuleOverrideFor(engineName, ruleName string) RuleOverride {
	override, _ := c.RuleOverridesFor(engineName).Get(ruleName)
	return override
}

// EngineOverridesFor returns the user's unresolved configuration of an
// engine; an empty object when there is none.
func (c *CodeAnalyzerConfig) EngineOverridesFor(engineName string) *engineapi.ConfigObject {
	if overrides, ok := engineapi.ValueUsingCaseInsensitiveKey(c.config.engines, engineName).(*engineapi.ConfigObject); ok {
		return overrides
	}
	return engineapi.NewConfigObject()
}

// Ignores returns the patterns of files to leave out of the targets.
func (c *CodeAnalyzerConfig) Ignores() Ignores { return c.config.ignores }

func extractLogLevel(extractor *engineapi.ConfigValueExtractor) (LogLevel, error) {
	if !extractor.HasValueDefinedFor(FieldLogLevel) {
		return LogLevelDebug, nil
	}
	value := engineapi.ValueUsingCaseInsensitiveKey(extractor.Object(), FieldLogLevel)
	return validateLogLevel(value, extractor.FieldPath(FieldLogLevel))
}

var logLevelNames = []string{"Error", "Warn", "Info", "Debug", "Fine"}

// validateLogLevel accepts a log level number or a name in any case.
func validateLogLevel(rawValue any, fieldPath string) (LogLevel, error) {
	switch v := rawValue.(type) {
	case string:
		normalized := v
		if runes := []rune(v); utf16Length(v) > 1 {
			normalized = strings.ToUpper(string(runes[0])) + strings.ToLower(string(runes[1:]))
		}
		for i, name := range logLevelNames {
			if name == normalized {
				return LogLevel(i + 1), nil
			}
		}
	case float64:
		if v >= 1 && v <= 5 && v == float64(int(v)) {
			return LogLevel(int(v)), nil
		}
	}
	received, err := engineapi.MarshalJSONNoEscape(rawValue)
	if err != nil {
		received = []byte("undefined")
	}
	return 0, errors.New(getMessage("ConfigValueNotAValidEnumValue", fieldPath,
		`["Error","Warn","Info","Debug","Fine",1,2,3,4,5]`, string(received)))
}

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func extractRulesValue(extractor *engineapi.ConfigValueExtractor) ([]string, map[string]RuleOverrides, error) {
	rulesExtractor, err := extractor.ExtractObjectAsExtractor(FieldRules, engineapi.NewConfigObject())
	if err != nil {
		return nil, nil, err
	}
	engineNames := []string{}
	overrides := map[string]RuleOverrides{}
	for _, engineName := range rulesExtractor.Keys() {
		engineExtractor, err := rulesExtractor.ExtractRequiredObjectAsExtractor(engineName)
		if err != nil {
			return nil, nil, err
		}
		var engineOverrides RuleOverrides
		for _, ruleName := range engineExtractor.Keys() {
			ruleExtractor, err := engineExtractor.ExtractRequiredObjectAsExtractor(ruleName)
			if err != nil {
				return nil, nil, err
			}
			override, err := extractRuleOverride(ruleExtractor)
			if err != nil {
				return nil, nil, err
			}
			engineOverrides.set(ruleName, override)
		}
		if _, ok := overrides[engineName]; !ok {
			engineNames = append(engineNames, engineName)
		}
		overrides[engineName] = engineOverrides
	}
	return engineNames, overrides, nil
}

func extractRuleOverride(extractor *engineapi.ConfigValueExtractor) (RuleOverride, error) {
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{FieldSeverity, FieldTags, FieldDisabled}); err != nil {
		return RuleOverride{}, err
	}
	var override RuleOverride
	if extractor.HasValueDefinedFor(FieldSeverity) {
		severity, err := extractor.ExtractRequiredSeverityLevel(FieldSeverity)
		if err != nil {
			return RuleOverride{}, err
		}
		override.Severity = &severity
	}
	tags, err := extractor.ExtractStringArray(FieldTags, nil)
	if err != nil {
		return RuleOverride{}, err
	}
	override.Tags = tags
	if extractor.HasValueDefinedFor(FieldDisabled) {
		disabled, err := extractor.ExtractRequiredBoolean(FieldDisabled)
		if err != nil {
			return RuleOverride{}, err
		}
		override.Disabled = &disabled
	}
	return override, nil
}

func extractEnginesValue(extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	enginesExtractor, err := extractor.ExtractObjectAsExtractor(FieldEngines, engineapi.NewConfigObject())
	if err != nil {
		return nil, err
	}
	for _, engineName := range enginesExtractor.Keys() {
		engineExtractor, err := enginesExtractor.ExtractRequiredObjectAsExtractor(engineName)
		if err != nil {
			return nil, err
		}
		if _, err := engineExtractor.ExtractBoolean(FieldDisableEngine, false); err != nil {
			return nil, err
		}
	}
	return enginesExtractor.Object(), nil
}

func extractIgnoresValue(extractor *engineapi.ConfigValueExtractor) (Ignores, error) {
	ignoresExtractor, err := extractor.ExtractObjectAsExtractor(FieldIgnores, engineapi.ObjectOf(FieldFiles, []any{}))
	if err != nil {
		return Ignores{}, err
	}
	if err := ignoresExtractor.ValidateContainsOnlySpecifiedKeys([]string{FieldFiles}); err != nil {
		return Ignores{}, err
	}
	values, err := ignoresExtractor.ExtractArray(FieldFiles, validateGlobPattern, []any{})
	if err != nil {
		return Ignores{}, err
	}
	files := make([]string, len(values))
	for i, v := range values {
		files[i] = v.(string)
	}
	return Ignores{Files: files}, nil
}

func extractSuppressionsValue(extractor *engineapi.ConfigValueExtractor) (Suppressions, error) {
	suppressionsExtractor, err := extractor.ExtractObjectAsExtractor(FieldSuppressions, engineapi.ObjectOf(FieldDisableSuppressions, false))
	if err != nil {
		return Suppressions{}, err
	}
	disable, err := suppressionsExtractor.ExtractBoolean(FieldDisableSuppressions, false)
	if err != nil {
		return Suppressions{}, err
	}
	bulk := []BulkSuppressionEntry{}
	for _, key := range suppressionsExtractor.Keys() {
		if key == FieldDisableSuppressions || key == fieldBulkSuppressionsPlaceholder {
			continue
		}
		values, err := suppressionsExtractor.ExtractArray(key, validateBulkSuppressionRule, nil)
		if err != nil {
			return Suppressions{}, err
		}
		if len(values) > 0 {
			rules := make([]BulkSuppressionRule, len(values))
			for i, v := range values {
				rules[i] = v.(BulkSuppressionRule)
			}
			bulk = append(bulk, BulkSuppressionEntry{Path: key, Rules: rules})
		}
	}
	return Suppressions{DisableSuppressions: disable, BulkSuppressions: bulk}, nil
}

func validateBulkSuppressionRule(value any, fieldPath string) (any, error) {
	rule, ok := value.(*engineapi.ConfigObject)
	if !ok {
		return nil, errors.New(getMessage("InvalidBulkSuppressionRule", fieldPath, "Expected an object"))
	}
	selectorValue, _ := rule.Get("rule_selector")
	selector, ok := selectorValue.(string)
	if !ok || selector == "" {
		return nil, errors.New(getMessage("InvalidBulkSuppressionRule", fieldPath, "rule_selector is required and must be a string"))
	}
	result := BulkSuppressionRule{RuleSelector: selector}
	if maxValue, present := rule.Get("max_suppressed_violations"); present && maxValue != nil {
		max, ok := engineapi.ToFloat(maxValue)
		if !ok {
			return nil, errors.New(getMessage("InvalidBulkSuppressionRule", fieldPath, "max_suppressed_violations must be a number or null"))
		}
		if max < 0 {
			return nil, errors.New(getMessage("InvalidBulkSuppressionRule", fieldPath, "max_suppressed_violations must be a non-negative number"))
		}
		result.MaxSuppressedViolations = &max
	}
	if reasonValue, present := rule.Get("reason"); present {
		reason, ok := reasonValue.(string)
		if !ok {
			return nil, errors.New(getMessage("InvalidBulkSuppressionRule", fieldPath, "reason must be a string"))
		}
		result.Reason = reason
	}
	return result, nil
}

// validateGlobPattern checks that a value is a non-empty string whose
// brackets, braces and parentheses are balanced.
func validateGlobPattern(value any, fieldPath string) (any, error) {
	pattern, err := engineapi.ValidateString(value, fieldPath, nil)
	if err != nil {
		return nil, err
	}
	if pattern == "" {
		return nil, errors.New(getMessage("InvalidGlobPatternEmpty", fieldPath))
	}
	if issue := globPatternSyntaxIssue(pattern); issue != "" {
		return nil, errors.New(getMessage("InvalidGlobPattern", fieldPath, pattern, issue))
	}
	return pattern, nil
}

func globPatternSyntaxIssue(pattern string) string {
	bracketDepth, braceDepth, parenDepth := 0, 0, 0
	escaped := false
	for _, char := range pattern {
		if escaped {
			escaped = false
			continue
		}
		if char == '\\' {
			escaped = true
			continue
		}
		switch char {
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
		case '{':
			braceDepth++
		case '}':
			braceDepth--
		case '(':
			parenDepth++
		case ')':
			parenDepth--
		}
		if bracketDepth < 0 {
			return "unmatched closing bracket ]"
		}
		if braceDepth < 0 {
			return "unmatched closing brace }"
		}
		if parenDepth < 0 {
			return "unmatched closing parenthesis )"
		}
	}
	if bracketDepth != 0 {
		return "unclosed bracket ["
	}
	if braceDepth != 0 {
		return "unclosed brace {"
	}
	if parenDepth != 0 {
		return "unclosed parenthesis ("
	}
	return ""
}

func validateAbsoluteFolder(value any, fieldPath string) (string, error) {
	folder, err := validateAbsolutePath(value, fieldPath)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(folder); err == nil && !info.IsDir() {
		return "", errors.New(engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog,
			"ConfigFolderValueMustNotBeFile", fieldPath, folder))
	}
	return folder, nil
}

func validateAbsolutePath(value any, fieldPath string) (string, error) {
	pathValue, err := engineapi.ValidateString(value, fieldPath, nil)
	if err != nil {
		return "", err
	}
	if absolute := toAbsolutePath(pathValue); pathValue != absolute {
		return "", errors.New(getMessage("ConfigPathValueMustBeAbsolute", fieldPath, pathValue, absolute))
	}
	if _, err := os.Stat(pathValue); err != nil {
		return "", errors.New(engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog,
			"ConfigPathValueDoesNotExist", fieldPath, pathValue))
	}
	return pathValue, nil
}
