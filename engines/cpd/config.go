package cpd

import (
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
)

// The languages of CPD (CPD_AVAILABLE_LANGUAGES), with upstream's ids.
const (
	LanguageApex        = pmd.LanguageApex
	LanguageHTML        = pmd.LanguageHTML
	LanguageJavaScript  = pmd.LanguageJavaScript
	LanguageTypeScript  = pmd.LanguageTypeScript
	LanguageVisualforce = pmd.LanguageVisualforce
	LanguageXML         = pmd.LanguageXML
)

// availableLanguages is CPD_AVAILABLE_LANGUAGES: every language of the
// Language enum, in its order.
var availableLanguages = pmd.AllLanguages()

// defaultMinimumTokens is DEFAULT_MINIMUM_TOKENS.
const defaultMinimumTokens = 100

// Config is the resolved configuration of the cpd engine
// (CpdEngineConfig).
type Config struct {
	// JavaCommand is the java_command the user gave; empty when none was
	// given.  The port runs no Java and does not use it.
	JavaCommand string
	// RuleLanguages are the languages whose rules are available, sorted.
	RuleLanguages []string
	// FileExtensions are the extensions of each language.
	FileExtensions map[string][]string
	// MinimumTokens is the minimum number of tokens of a duplicate block
	// for each language.
	MinimumTokens map[string]int
	// SkipDuplicateFiles leaves out files whose name and size equal those
	// of a file before them.
	SkipDuplicateFiles bool
}

// DefaultConfig returns DEFAULT_CPD_ENGINE_CONFIG, without a java_command.
func DefaultConfig() Config {
	return Config{
		RuleLanguages:  append([]string{}, availableLanguages...),
		FileExtensions: pmd.DefaultFileExtensions(),
		MinimumTokens:  defaultMinimumTokensMap(),
	}
}

func defaultMinimumTokensMap() map[string]int {
	m := map[string]int{}
	for _, language := range availableLanguages {
		m[language] = defaultMinimumTokens
	}
	return m
}

// ConfigDescription describes the configuration of the cpd engine
// (CPD_ENGINE_CONFIG_DESCRIPTION).  rule_languages stays hidden as
// upstream keeps it; the description of java_command says that the port
// runs no Java.
func ConfigDescription() engineapi.ConfigDescription {
	return engineapi.ConfigDescription{
		Overview: getMessage("CpdConfigOverview"),
		FieldDescriptions: []engineapi.ConfigFieldDescription{
			{Field: "java_command", DescriptionText: getMessage("ConfigFieldDescription_java_command_unused"), ValueType: "string", DefaultValue: nil},
			{Field: "file_extensions", DescriptionText: getMessage("SharedConfigFieldDescription_file_extensions"), ValueType: "object", DefaultValue: pmd.FileExtensionsObject(pmd.DefaultFileExtensions())},
			{Field: "minimum_tokens", DescriptionText: getMessage("CpdConfigFieldDescription_minimum_tokens"), ValueType: "object", DefaultValue: minimumTokensObject(defaultMinimumTokensMap())},
			{Field: "skip_duplicate_files", DescriptionText: getMessage("CpdConfigFieldDescription_skip_duplicate_files"), ValueType: "boolean", DefaultValue: false},
		},
	}
}

// validateAndNormalizeConfig is validateAndNormalizeCpdConfig without the
// Java checks: java_command must be a command name or an absolute path, as
// upstream checks before it runs the command, but it is not run.
func validateAndNormalizeConfig(extractor *engineapi.ConfigValueExtractor) (Config, error) {
	extractor.AddKeysThatBypassValidation([]string{"rule_languages"})
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{"file_extensions", "java_command", "minimum_tokens", "skip_duplicate_files"}); err != nil {
		return Config{}, err
	}
	var config Config
	var err error
	if config.JavaCommand, err = pmd.ExtractJavaCommand(extractor); err != nil {
		return Config{}, err
	}
	if config.RuleLanguages, err = extractRuleLanguages(extractor); err != nil {
		return Config{}, err
	}
	if config.FileExtensions, err = pmd.ExtractFileExtensions(extractor); err != nil {
		return Config{}, err
	}
	if config.MinimumTokens, err = extractMinimumTokens(extractor); err != nil {
		return Config{}, err
	}
	if config.SkipDuplicateFiles, err = extractor.ExtractBoolean("skip_duplicate_files", false); err != nil {
		return Config{}, err
	}
	return config, nil
}

// extractRuleLanguages is SharedConfigValueExtractor.extractRuleLanguages
// for the languages of CPD.
func extractRuleLanguages(extractor *engineapi.ConfigValueExtractor) ([]string, error) {
	if !extractor.HasValueDefinedFor("rule_languages") {
		return append([]string{}, availableLanguages...), nil
	}
	values, err := extractor.ExtractStringArray("rule_languages", nil)
	if err != nil {
		return nil, err
	}
	languages := []string{}
	for _, v := range values {
		lower := strings.ToLower(v)
		if lower == "ecmascript" {
			lower = LanguageJavaScript
		}
		if !slices.Contains(languages, lower) {
			languages = append(languages, lower)
		}
	}
	for _, language := range languages {
		if !slices.Contains(availableLanguages, language) {
			return nil, errors.New(getMessage("InvalidRuleLanguage", extractor.FieldPath("rule_languages"), language, availableLanguagesText()))
		}
	}
	engineapi.SortStrings(languages)
	return languages, nil
}

func availableLanguagesText() string {
	quoted := make([]string, len(availableLanguages))
	for i, language := range availableLanguages {
		quoted[i] = "'" + language + "'"
	}
	return strings.Replace(strings.Join(quoted, ", "), "'javascript'", "'javascript' (or 'ecmascript')", 1)
}

// extractMinimumTokens is CpdConfigValueExtractor.extractMinimumTokens.
func extractMinimumTokens(extractor *engineapi.ConfigValueExtractor) (map[string]int, error) {
	tokensExtractor, err := extractor.ExtractObjectAsExtractor("minimum_tokens", minimumTokensObject(defaultMinimumTokensMap()))
	if err != nil {
		return nil, err
	}
	if err := tokensExtractor.ValidateContainsOnlySpecifiedKeys(availableLanguages); err != nil {
		return nil, err
	}
	result := map[string]int{}
	for _, language := range availableLanguages {
		value, err := tokensExtractor.ExtractNumber(language, defaultMinimumTokens)
		if err != nil {
			return nil, err
		}
		if value <= 0 || math.Floor(value) != value {
			return nil, errors.New(getMessage("InvalidPositiveInteger", tokensExtractor.FieldPath(language)))
		}
		result[language] = int(value)
	}
	return result, nil
}

// Object returns the configuration as createEngineConfig returns it, with
// the fields in upstream's order.  java_command is null when the user gave
// none, where upstream gives the java command it found.
func (c Config) Object() *engineapi.ConfigObject {
	var javaCommand any
	if c.JavaCommand != "" {
		javaCommand = c.JavaCommand
	}
	return engineapi.ObjectOf(
		"java_command", javaCommand,
		"rule_languages", stringsToAny(c.RuleLanguages),
		"file_extensions", pmd.FileExtensionsObject(c.FileExtensions),
		"minimum_tokens", minimumTokensObject(c.MinimumTokens),
		"skip_duplicate_files", c.SkipDuplicateFiles,
	)
}

// configFromObject reads a configuration that Config.Object produced.
// Fields that are missing take their default values.
func configFromObject(object *engineapi.ConfigObject) Config {
	config := DefaultConfig()
	if object == nil {
		return config
	}
	if v, ok := object.Get("java_command"); ok {
		if s, ok := v.(string); ok {
			config.JavaCommand = s
		}
	}
	if v, ok := object.Get("rule_languages"); ok {
		config.RuleLanguages = anyToStrings(v)
	}
	if v, ok := object.Get("file_extensions"); ok {
		if extensions, ok := v.(*engineapi.ConfigObject); ok {
			for _, language := range availableLanguages {
				if list, ok := extensions.Get(language); ok {
					config.FileExtensions[language] = anyToStrings(list)
				}
			}
		}
	}
	if v, ok := object.Get("minimum_tokens"); ok {
		if tokens, ok := v.(*engineapi.ConfigObject); ok {
			for _, language := range availableLanguages {
				if n, ok := tokens.Get(language); ok {
					if f, ok := engineapi.ToFloat(n); ok {
						config.MinimumTokens[language] = int(f)
					}
				}
			}
		}
	}
	if v, ok := object.Get("skip_duplicate_files"); ok {
		if b, ok := v.(bool); ok {
			config.SkipDuplicateFiles = b
		}
	}
	return config
}

func minimumTokensObject(tokens map[string]int) *engineapi.ConfigObject {
	object := engineapi.NewConfigObject()
	for _, language := range availableLanguages {
		object.Set(language, tokens[language])
	}
	return object
}

func stringsToAny(values []string) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = v
	}
	return result
}

func anyToStrings(value any) []string {
	result := []string{}
	switch list := value.(type) {
	case []any:
		for _, v := range list {
			if s, ok := v.(string); ok {
				result = append(result, s)
			}
		}
	case []string:
		result = append(result, list...)
	}
	return result
}
