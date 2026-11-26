package cmd

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/cmd/internal/jsyaml"
	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type configOutputFormat string

const (
	formatRawYAML    configOutputFormat = "RAW_YAML"
	formatStyledYAML configOutputFormat = "STYLED_YAML"
)

// ConfigModel is a configuration that can be written as YAML.
type ConfigModel interface {
	ToFormattedOutput(format configOutputFormat) (string, error)
}

// annotatedConfigModel writes the user's configuration as YAML annotated
// with the description of each field and with comments that show the
// default of each modified value.
type annotatedConfigModel struct {
	analyzer               *core.CodeAnalyzer
	userRules              *core.RuleSelection
	allDefaultRules        *core.RuleSelection
	relevantEngines        []string
	includeUnmodifiedRules bool
	includeSuppressions    bool
}

func (m *annotatedConfigModel) ToFormattedOutput(format configOutputFormat) (string, error) {
	f := &yamlFormatter{model: m, config: m.analyzer.Config()}
	if format == formatStyledYAML {
		f.comment = func(s string) string { return makeGrey(s) }
	} else {
		f.comment = func(s string) string { return s }
	}
	return f.toYAML()
}

type yamlFormatter struct {
	model   *annotatedConfigModel
	config  *core.CodeAnalyzerConfig
	comment func(string) string
}

var lineStart = regexp.MustCompile(`(?m)^.*`)

func (f *yamlFormatter) toYAMLComment(text string) string {
	return lineStart.ReplaceAllStringFunc(text, func(line string) string {
		return f.comment("# " + line)
	})
}

func (f *yamlFormatter) toYAMLSectionHeadingComment(text string) string {
	line := strings.Repeat("=", 70)
	return f.toYAMLComment(line + "\n" + text + "\n" + line)
}

func toYAMLUncheckedField(name string, value any) string {
	return strings.TrimSpace(jsyaml.Dump(engineapi.ObjectOf(name, value)))
}

var firstLineEnd = regexp.MustCompile(`(\r?\n|$)`)

func (f *yamlFormatter) toYAMLUncheckedFieldWithInlineComment(name string, value any, commentText string) string {
	yamlCode := toYAMLUncheckedField(name, value)
	comment := f.toYAMLComment(commentText)
	location := firstLineEnd.FindStringIndex(yamlCode)
	return yamlCode[:location[0]] + " " + comment + yamlCode[location[0]:]
}

func jsonStringify(value any) string {
	encoded, err := engineapi.MarshalJSONNoEscape(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func isSame(a, b any) bool {
	return jsonStringify(a) == jsonStringify(b)
}

func (f *yamlFormatter) toYAMLFieldWithFieldDescription(name string, resolved any, description engineapi.ConfigFieldDescription, suppliedByUser bool) string {
	var field string
	if !suppliedByUser && !isSame(resolved, description.DefaultValue) {
		commentText := getMessage(bundleConfigModel, "template.last-calculated-as", jsonStringify(resolved))
		field = f.toYAMLUncheckedFieldWithInlineComment(name, description.DefaultValue, commentText)
	} else {
		field = f.toYAMLField(name, resolved, description.DefaultValue)
	}
	return f.toYAMLComment(description.DescriptionText) + "\n" + field
}

func (f *yamlFormatter) toYAMLField(name string, resolved, defaultValue any) string {
	if isSame(resolved, defaultValue) {
		return toYAMLUncheckedField(name, resolved)
	}
	commentText := getMessage(bundleConfigModel, "template.modified-from", jsonStringify(defaultValue))
	resolved = replaceAbsolutePathsWithRelativePaths(resolved, f.config.ConfigRoot()+string(filepath.Separator))
	return f.toYAMLUncheckedFieldWithInlineComment(name, resolved, commentText)
}

func (f *yamlFormatter) toYAMLSuppressions(description engineapi.ConfigFieldDescription) string {
	bulk := f.config.BulkSuppressions()
	disable := !f.config.SuppressionsEnabled()
	flattened := engineapi.NewConfigObject()
	if disable {
		flattened.Set("disable_suppressions", true)
	}
	for _, entry := range bulk {
		rules := make([]any, len(entry.Rules))
		for i, rule := range entry.Rules {
			object := engineapi.ObjectOf("rule_selector", rule.RuleSelector)
			if rule.MaxSuppressedViolations != nil {
				object.Set("max_suppressed_violations", *rule.MaxSuppressedViolations)
			}
			if rule.Reason != "" {
				object.Set("reason", rule.Reason)
			}
			rules[i] = object
		}
		flattened.Set(entry.Path, rules)
	}
	output := f.toYAMLComment(description.DescriptionText) + "\n"
	hasAny := disable || len(bulk) > 0
	switch {
	case hasAny && disable:
		output += f.toYAMLUncheckedFieldWithInlineComment("suppressions", flattened,
			getMessage(bundleConfigModel, "template.modified-from", jsonStringify(description.DefaultValue)))
	case hasAny:
		output += toYAMLUncheckedField("suppressions", flattened)
	default:
		output += toYAMLUncheckedField("suppressions", description.DefaultValue)
	}
	return output
}

func (f *yamlFormatter) toYAML() (string, error) {
	top := f.config.ConfigDescription()
	field := func(name string) core.ConfigFieldDescription {
		description, _ := top.Field(name)
		return description
	}
	describe := func(name string, value any) string {
		description := field(name)
		return f.toYAMLFieldWithFieldDescription(name, value, description.ConfigFieldDescription, description.WasSuppliedByUser)
	}
	ignores := engineapi.ObjectOf("files", stringsToAny(f.config.Ignores().Files))
	output := f.toYAMLSectionHeadingComment(top.Overview) + "\n" +
		"\n" +
		describe("config_root", f.config.ConfigRoot()) + "\n" +
		"\n" +
		describe("log_folder", f.config.LogFolder()) + "\n" +
		"\n" +
		describe("log_level", float64(f.config.LogLevel())) + "\n" +
		"\n" +
		describe("ignores", ignores) + "\n"
	if f.model.includeSuppressions {
		output += "\n" + f.toYAMLSuppressions(field("suppressions").ConfigFieldDescription) + "\n"
	}
	engineOverrides, err := f.toYAMLEngineOverrides()
	if err != nil {
		return "", err
	}
	output += "\n" +
		f.toYAMLComment(field("rules").DescriptionText) + "\n" +
		f.toYAMLRuleOverrides() + "\n" +
		"\n" +
		f.toYAMLComment(field("engines").DescriptionText) + "\n" +
		engineOverrides + "\n" +
		"\n" +
		f.toYAMLSectionHeadingComment(getMessage(bundleConfigModel, "template.common.end-of-config")) + "\n"
	return output, nil
}

func (f *yamlFormatter) toYAMLRuleOverrides() string {
	if f.model.userRules.Count() == 0 {
		return "rules: {} " + f.toYAMLComment(getMessage(bundleConfigModel, "template.yaml.no-rules-selected"))
	}
	yamlCode := "rules:\n"
	for _, engineName := range f.model.userRules.EngineNames() {
		yamlCode += "\n" + indent(f.toYAMLRuleOverridesForEngine(engineName), 2) + "\n"
	}
	return strings.TrimRight(yamlCode, jsWhitespace)
}

func (f *yamlFormatter) toYAMLRuleOverridesForEngine(engineName string) string {
	header := getMessage(bundleConfigModel, "template.rule-overrides-section", strings.ToUpper(engineName))
	var overrides []string
	processed := map[string]bool{}
	for _, userRule := range f.model.userRules.RulesFor(engineName) {
		defaultRule, err := f.model.allDefaultRules.Rule(engineName, userRule.Name())
		if err != nil {
			defaultRule = nil
		}
		if yamlCode := f.toYAMLRuleOverridesForRule(userRule, defaultRule); yamlCode != "" {
			overrides = append(overrides, indent(yamlCode, 2))
		}
		processed[userRule.Name()] = true
	}
	userOverrides := f.config.RuleOverridesFor(engineName)
	for _, ruleName := range userOverrides.RuleNames() {
		if processed[ruleName] {
			continue
		}
		override, _ := userOverrides.Get(ruleName)
		if override.Disabled != nil && *override.Disabled {
			if yamlCode := f.toYAMLDisabledRule(ruleName, override); yamlCode != "" {
				overrides = append(overrides, indent(yamlCode, 2))
			}
		}
	}
	yamlCode := f.toYAMLSectionHeadingComment(header) + "\n"
	if len(overrides) > 0 {
		yamlCode += engineName + ":\n" + strings.Join(overrides, "\n")
	} else {
		yamlCode += engineName + ": {} " + f.toYAMLComment(getMessage(bundleConfigModel, "template.yaml.no-rule-overrides"))
	}
	return yamlCode
}

func (f *yamlFormatter) toYAMLRuleOverridesForRule(userRule, defaultRule *core.Rule) string {
	userSeverity := float64(userRule.SeverityLevel())
	defaultSeverity := userSeverity
	userTags := stringsToAny(userRule.Tags())
	defaultTags := userTags
	if defaultRule != nil {
		defaultSeverity = float64(defaultRule.SeverityLevel())
		defaultTags = stringsToAny(defaultRule.Tags())
	}
	yamlCode := ""
	if f.model.includeUnmodifiedRules || !isSame(userSeverity, defaultSeverity) {
		yamlCode += indent(f.toYAMLField("severity", userSeverity, defaultSeverity), 2) + "\n"
	}
	if f.model.includeUnmodifiedRules || !isSame(userTags, defaultTags) {
		yamlCode += indent(f.toYAMLField("tags", userTags, defaultTags), 2) + "\n"
	}
	override := f.config.RuleOverrideFor(userRule.EngineName(), userRule.Name())
	if override.Disabled != nil {
		yamlCode += indent(f.toYAMLField("disabled", *override.Disabled, false), 2)
	}
	if yamlCode == "" {
		return ""
	}
	return `"` + userRule.Name() + "\":\n" + strings.TrimRight(yamlCode, jsWhitespace)
}

func (f *yamlFormatter) toYAMLDisabledRule(ruleName string, override core.RuleOverride) string {
	yamlCode := ""
	if override.Severity != nil {
		yamlCode += indent(toYAMLUncheckedField("severity", float64(*override.Severity)), 2) + "\n"
	}
	if override.Tags != nil {
		yamlCode += indent(toYAMLUncheckedField("tags", stringsToAny(override.Tags)), 2) + "\n"
	}
	yamlCode += indent(f.toYAMLField("disabled", true, false), 2)
	return `"` + ruleName + "\":\n" + strings.TrimRight(yamlCode, jsWhitespace)
}

func (f *yamlFormatter) toYAMLEngineOverrides() (string, error) {
	if len(f.model.relevantEngines) == 0 {
		return "engines: {} " + f.toYAMLComment(getMessage(bundleConfigModel, "template.yaml.no-rules-selected")), nil
	}
	yamlCode := "engines:\n"
	for _, engineName := range f.model.relevantEngines {
		engineYAML, err := f.toYAMLEngineOverridesForEngine(engineName)
		if err != nil {
			return "", err
		}
		yamlCode += indent(engineYAML, 2) + "\n"
	}
	return strings.TrimRight(yamlCode, jsWhitespace), nil
}

func (f *yamlFormatter) toYAMLEngineOverridesForEngine(engineName string) (string, error) {
	descriptor, err := f.model.analyzer.EngineConfigDescription(engineName)
	if err != nil {
		return "", err
	}
	var userConfig *engineapi.ConfigObject
	if containsString(f.model.analyzer.EngineNames(), engineName) {
		if userConfig, err = f.model.analyzer.EngineConfig(engineName); err != nil {
			return "", err
		}
	} else {
		userConfig = f.config.EngineOverridesFor(engineName)
	}
	yamlCode := "\n" + f.toYAMLSectionHeadingComment(descriptor.Overview) + "\n" + engineName + ":\n"
	for _, description := range descriptor.FieldDescriptions {
		resolved, ok := userConfig.Get(description.Field)
		if !ok || resolved == nil {
			resolved = description.DefaultValue
		}
		yamlCode += "\n" + indent(f.toYAMLFieldWithFieldDescription(description.Field, resolved, description.ConfigFieldDescription, description.WasSuppliedByUser), 2) + "\n"
	}
	return strings.TrimRight(yamlCode, jsWhitespace), nil
}

// replaceAbsolutePathsWithRelativePaths removes the parent folder from the
// start of every string in a value.
func replaceAbsolutePathsWithRelativePaths(value any, parentFolder string) any {
	switch v := value.(type) {
	case string:
		return strings.TrimPrefix(v, parentFolder)
	case []any:
		result := make([]any, len(v))
		for i, item := range v {
			result[i] = replaceAbsolutePathsWithRelativePaths(item, parentFolder)
		}
		return result
	case *engineapi.ConfigObject:
		if v == nil {
			return v
		}
		result := engineapi.NewConfigObject()
		for _, key := range v.Keys() {
			item, _ := v.Get(key)
			result.Set(key, replaceAbsolutePathsWithRelativePaths(item, parentFolder))
		}
		return result
	}
	return value
}

func stringsToAny(values []string) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = v
	}
	return result
}
