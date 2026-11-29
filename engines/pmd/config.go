package pmd

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Config is the resolved configuration of the pmd engine (PmdEngineConfig).
type Config struct {
	// JavaCommand is the java_command the user gave; empty when none was
	// given.  The port runs no Java and does not use it.
	JavaCommand string
	// RuleLanguages are the languages whose rules are available, sorted.
	RuleLanguages []string
	// FileExtensions are the extensions of each language of allLanguages,
	// as the user wrote them (duplicates that differ only in case
	// removed).
	FileExtensions map[string][]string
	// JavaClasspathEntries are absolute paths of jar files and folders.
	// The port reads the rulesets in the jar files (and in the jar files of
	// the folders) and does not run their Java classes.
	JavaClasspathEntries []string
	// CustomRulesets are the custom ruleset files: absolute paths of the
	// files found on disk, the others as given.
	CustomRulesets []string
}

// DefaultFileExtensions returns DEFAULT_FILE_EXTENSIONS.
func DefaultFileExtensions() map[string][]string {
	return map[string][]string{
		LanguageApex:        {".cls", ".trigger"},
		LanguageHTML:        {".html", ".htm", ".xhtml", ".xht", ".shtml", ".cmp"},
		LanguageJavaScript:  {".js", ".cjs", ".mjs"},
		LanguageTypeScript:  {".ts"},
		LanguageVisualforce: {".page", ".component"},
		LanguageXML:         {".xml"},
	}
}

// DefaultConfig returns DEFAULT_PMD_ENGINE_CONFIG, without a java_command.
func DefaultConfig() Config {
	return Config{
		RuleLanguages:        append([]string{}, pmdAvailableLanguages...),
		FileExtensions:       DefaultFileExtensions(),
		JavaClasspathEntries: []string{},
		CustomRulesets:       []string{},
	}
}

var fileExtPattern = regexp.MustCompile(`^[.][a-zA-Z0-9]+$`)

// ConfigDescription describes the configuration of the pmd engine.  The
// fields are upstream's; rule_languages stays hidden as upstream keeps it.
// The descriptions of java_command and java_classpath_entries say that the
// port runs no Java.
func ConfigDescription() engineapi.ConfigDescription {
	return engineapi.ConfigDescription{
		Overview: getMessage("PmdConfigOverview"),
		FieldDescriptions: []engineapi.ConfigFieldDescription{
			{Field: "java_command", DescriptionText: getMessage("ConfigFieldDescription_java_command_unused"), ValueType: "string", DefaultValue: nil},
			{Field: "file_extensions", DescriptionText: getMessage("SharedConfigFieldDescription_file_extensions"), ValueType: "object", DefaultValue: fileExtensionsObject(DefaultFileExtensions())},
			{Field: "java_classpath_entries", DescriptionText: getMessage("PmdConfigFieldDescription_java_classpath_entries_port"), ValueType: "array", DefaultValue: []any{}},
			{Field: "custom_rulesets", DescriptionText: getMessage("PmdConfigFieldDescription_custom_rulesets"), ValueType: "array", DefaultValue: []any{}},
		},
	}
}

// validateAndNormalizeConfig is validateAndNormalizePmdConfig without the
// Java checks: java_command must be a command name or an absolute path, as
// upstream checks before it runs the command, but it is not run.
func validateAndNormalizeConfig(extractor *engineapi.ConfigValueExtractor) (Config, error) {
	extractor.AddKeysThatBypassValidation([]string{"rule_languages"})
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{"file_extensions", "java_command", "java_classpath_entries", "custom_rulesets"}); err != nil {
		return Config{}, err
	}
	var config Config
	var err error
	// Upstream validates java_classpath_entries before the other fields.
	if config.JavaClasspathEntries, err = extractJavaClasspathEntries(extractor); err != nil {
		return Config{}, err
	}
	if config.JavaCommand, err = extractJavaCommand(extractor); err != nil {
		return Config{}, err
	}
	if config.RuleLanguages, err = extractRuleLanguages(extractor); err != nil {
		return Config{}, err
	}
	if config.FileExtensions, err = extractFileExtensions(extractor); err != nil {
		return Config{}, err
	}
	if config.CustomRulesets, err = extractCustomRulesets(extractor, config.JavaClasspathEntries); err != nil {
		return Config{}, err
	}
	return config, nil
}

func extractJavaCommand(extractor *engineapi.ConfigValueExtractor) (string, error) {
	javaCommand, err := extractor.ExtractString("java_command", "", nil)
	if err != nil || javaCommand == "" {
		return "", err
	}
	fieldPath := extractor.FieldPath("java_command")
	if _, err := engineapi.ValidateJavaCommand(javaCommand, fieldPath); err != nil {
		return "", errors.New(getMessage("InvalidUserSpecifiedJavaCommand", fieldPath, err.Error()))
	}
	return javaCommand, nil
}

func extractRuleLanguages(extractor *engineapi.ConfigValueExtractor) ([]string, error) {
	if !extractor.HasValueDefinedFor("rule_languages") {
		return append([]string{}, pmdAvailableLanguages...), nil
	}
	values, err := extractor.ExtractStringArray("rule_languages", nil)
	if err != nil {
		return nil, err
	}
	var languages []string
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
		if !slices.Contains(pmdAvailableLanguages, language) {
			return nil, errors.New(getMessage("InvalidRuleLanguage", extractor.FieldPath("rule_languages"), language, availableLanguagesText()))
		}
	}
	engineapi.SortStrings(languages)
	if languages == nil {
		languages = []string{}
	}
	return languages, nil
}

func availableLanguagesText() string {
	quoted := make([]string, len(pmdAvailableLanguages))
	for i, language := range pmdAvailableLanguages {
		quoted[i] = "'" + language + "'"
	}
	return strings.Replace(strings.Join(quoted, ", "), "'javascript'", "'javascript' (or 'ecmascript')", 1)
}

func extractFileExtensions(extractor *engineapi.ConfigValueExtractor) (map[string][]string, error) {
	defaults := DefaultFileExtensions()
	fileExtensionsExtractor, err := extractor.ExtractObjectAsExtractor("file_extensions", fileExtensionsObject(defaults))
	if err != nil {
		return nil, err
	}
	if err := fileExtensionsExtractor.ValidateContainsOnlySpecifiedKeys(allLanguages); err != nil {
		return nil, err
	}
	extToLanguage := map[string]string{}
	result := map[string][]string{}
	for _, language := range allLanguages {
		raw, err := fileExtensionsExtractor.ExtractArray(language, func(element any, fieldPath string) (any, error) {
			return engineapi.ValidateString(element, fieldPath, fileExtPattern)
		}, stringsToAny(defaults[language]))
		if err != nil {
			return nil, err
		}
		exts := makeUniqueCaseInsensitive(anyToStrings(raw))
		for _, ext := range exts {
			lower := strings.ToLower(ext)
			if other, ok := extToLanguage[lower]; ok && other != language {
				pair, _ := engineapi.MarshalJSONNoEscape([]string{other, language})
				return nil, errors.New(getMessage("InvalidFileExtensionDueToItBeingListedTwice",
					fileExtensionsExtractor.FieldPath(""), lower, string(pair)))
			}
			extToLanguage[lower] = language
		}
		result[language] = exts
	}
	return result, nil
}

// makeUniqueCaseInsensitive keeps the first of the values that differ only
// in case.
func makeUniqueCaseInsensitive(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, v := range values {
		lower := strings.ToLower(v)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		result = append(result, v)
	}
	return result
}

func extractJavaClasspathEntries(extractor *engineapi.ConfigValueExtractor) ([]string, error) {
	raw, err := extractor.ExtractArray("java_classpath_entries", func(element any, fieldPath string) (any, error) {
		return engineapi.ValidatePath(element, fieldPath, []string{extractor.ConfigRoot()})
	}, []any{})
	if err != nil {
		return nil, err
	}
	entries := anyToStrings(raw)
	for i, entry := range entries {
		if strings.ToLower(nodeExtname(entry)) == ".jar" {
			continue
		}
		if info, err := os.Stat(entry); err != nil || !info.IsDir() {
			return nil, errors.New(getMessage("InvalidJavaClasspathEntry", extractor.FieldPath("java_classpath_entries")+"["+strconv.Itoa(i)+"]"))
		}
	}
	return uniqueStrings(entries), nil
}

func extractCustomRulesets(extractor *engineapi.ConfigValueExtractor, javaClasspathEntries []string) ([]string, error) {
	rulesets, err := extractor.ExtractStringArray("custom_rulesets", []string{})
	if err != nil {
		return nil, err
	}
	possibleParentFolders := []string{extractor.ConfigRoot()}
	for _, entry := range javaClasspathEntries {
		if !strings.HasSuffix(strings.ToLower(entry), ".jar") {
			possibleParentFolders = append(possibleParentFolders, entry)
		}
	}
	roots := append([]string{extractor.ConfigRoot()}, possibleParentFolders...)
	for i, ruleset := range rulesets {
		// A ruleset that is not on disk may be a resource of a jar file
		// on the class path; upstream leaves it to PMD to find it.
		if resolved, err := engineapi.ValidatePath(ruleset, extractor.FieldPath("custom_rulesets")+"["+strconv.Itoa(i)+"]", roots); err == nil {
			rulesets[i] = resolved
		}
	}
	return uniqueStrings(rulesets), nil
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
		"file_extensions", fileExtensionsObject(c.FileExtensions),
		"java_classpath_entries", stringsToAny(c.JavaClasspathEntries),
		"custom_rulesets", stringsToAny(c.CustomRulesets),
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
			for _, language := range allLanguages {
				if list, ok := extensions.Get(language); ok {
					config.FileExtensions[language] = anyToStrings(list)
				}
			}
		}
	}
	if v, ok := object.Get("java_classpath_entries"); ok {
		config.JavaClasspathEntries = anyToStrings(v)
	}
	if v, ok := object.Get("custom_rulesets"); ok {
		config.CustomRulesets = anyToStrings(v)
	}
	return config
}

// extensionToLanguage is toExtensionsToLanguageMap with lower case keys.
// Upstream keys the map with the extensions as the user wrote them and
// looks up the lower case extension of each file, so an extension written
// with an upper case letter matches no file (see PORT_NOTES.md).
func extensionToLanguage(fileExtensions map[string][]string) map[string]string {
	m := map[string]string{}
	for _, language := range allLanguages {
		for _, ext := range fileExtensions[language] {
			m[strings.ToLower(ext)] = language
		}
	}
	return m
}

func fileExtensionsObject(extensions map[string][]string) *engineapi.ConfigObject {
	object := engineapi.NewConfigObject()
	for _, language := range allLanguages {
		object.Set(language, stringsToAny(extensions[language]))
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

func uniqueStrings(values []string) []string {
	result := []string{}
	for _, v := range values {
		if !slices.Contains(result, v) {
			result = append(result, v)
		}
	}
	return result
}

// nodeExtname returns the extension of a path as Node's path.extname does:
// from the last '.' of the base name, or "" when the base name has no '.'
// other than a leading one.
func nodeExtname(path string) string {
	base := filepath.Base(path)
	i := strings.LastIndex(base, ".")
	if i <= 0 || base == ".." {
		return ""
	}
	return base[i:]
}
