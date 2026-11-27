package eslint

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Config is the resolved configuration of the eslint engine.
type Config struct {
	// ConfigRoot is the folder of the code analyzer configuration (for
	// internal use; it is not a field users set).
	ConfigRoot string
	// ESLintConfigFile is the absolute path of the user's ESLint
	// configuration file; empty when none is given.
	ESLintConfigFile string
	// ESLintIgnoreFile is the absolute path of the user's .eslintignore
	// file; empty when none is given.
	ESLintIgnoreFile            string
	AutoDiscoverESLintConfig    bool
	DisableJavaScriptBaseConfig bool
	DisableLWCBaseConfig        bool
	DisableSLDSBaseConfig       bool
	DisableTypeScriptBaseConfig bool
	DisableReactBaseConfig      bool
	FileExtensions              FileExtensions
}

// FileExtensions are the lower case extensions, with their dots, of the
// files of each language.
type FileExtensions struct {
	JavaScript []string
	TypeScript []string
	HTML       []string
	CSS        []string
	Other      []string
}

// All returns the extensions of every language: JavaScript, TypeScript,
// HTML, CSS and then other.
func (f FileExtensions) All() []string {
	return slices.Concat(f.JavaScript, f.TypeScript, f.HTML, f.CSS, f.Other)
}

// languages are the keys of the file_extensions object in the order
// upstream's DEFAULT_CONFIG lists them.
var languages = []string{"javascript", "typescript", "html", "css", "other"}

func (f *FileExtensions) forLanguage(language string) *[]string {
	switch language {
	case "javascript":
		return &f.JavaScript
	case "typescript":
		return &f.TypeScript
	case "html":
		return &f.HTML
	case "css":
		return &f.CSS
	}
	return &f.Other
}

// DefaultFileExtensions returns the default value of file_extensions.
func DefaultFileExtensions() FileExtensions {
	return FileExtensions{
		JavaScript: []string{".js", ".cjs", ".mjs", ".jsx"},
		TypeScript: []string{".ts", ".tsx"},
		HTML:       []string{".html", ".htm", ".cmp"},
		CSS:        []string{".css", ".scss"},
		Other:      []string{},
	}
}

// DefaultConfig returns the configuration used when the user sets no
// field, with the current folder as the config root.
func DefaultConfig() Config {
	cwd, _ := os.Getwd()
	return Config{ConfigRoot: cwd, FileExtensions: DefaultFileExtensions()}
}

var (
	// DiscoverableFlatConfigFiles are the flat configuration files that
	// auto-discovery looks for.  TypeScript configuration files are not
	// supported upstream, since they need additional setup.
	DiscoverableFlatConfigFiles = []string{"eslint.config.js", "eslint.config.cjs", "eslint.config.mjs"}
	// FlatConfigFileExts are the extensions a flat configuration file may
	// have.
	FlatConfigFileExts = []string{".js", ".cjs", ".mjs"}
	// LegacyConfigFiles are the names of legacy eslintrc configuration
	// files.
	LegacyConfigFiles = []string{".eslintrc.js", ".eslintrc.cjs", ".eslintrc.yaml", ".eslintrc.yml", ".eslintrc.json"}
	// ExecutableConfigFileExts are the extensions of configuration files
	// whose contents ESLint evaluates as JavaScript.
	ExecutableConfigFileExts = []string{".js", ".cjs", ".mjs"}
)

// LegacyIgnoreFile is the name of a legacy ignore file.
const LegacyIgnoreFile = ".eslintignore"

// IsExecutableConfigFile reports whether ESLint would run the file as
// JavaScript when it loads it.
func IsExecutableConfigFile(filePath string) bool {
	return slices.Contains(ExecutableConfigFileExts, strings.ToLower(nodeExtname(filePath)))
}

const fileExtPatternString = `^[.][a-zA-Z0-9]+$`

var fileExtPattern = regexp.MustCompile(fileExtPatternString)

// ConfigDescription describes the configuration of the eslint engine.
func ConfigDescription() engineapi.ConfigDescription {
	return engineapi.ConfigDescription{
		Overview: getMessage("ConfigOverview"),
		FieldDescriptions: []engineapi.ConfigFieldDescription{
			{Field: "eslint_config_file", DescriptionText: getMessage("ConfigFieldDescription_eslint_config_file"), ValueType: "string", DefaultValue: nil},
			{Field: "eslint_ignore_file", DescriptionText: getMessage("ConfigFieldDescription_eslint_ignore_file"), ValueType: "string", DefaultValue: nil},
			{Field: "auto_discover_eslint_config", DescriptionText: getMessage("ConfigFieldDescription_auto_discover_eslint_config"), ValueType: "boolean", DefaultValue: false},
			{Field: "disable_javascript_base_config", DescriptionText: getMessage("ConfigFieldDescription_disable_javascript_base_config"), ValueType: "boolean", DefaultValue: false},
			{Field: "disable_lwc_base_config", DescriptionText: getMessage("ConfigFieldDescription_disable_lwc_base_config"), ValueType: "boolean", DefaultValue: false},
			{Field: "disable_slds_base_config", DescriptionText: getMessage("ConfigFieldDescription_disable_slds_base_config"), ValueType: "boolean", DefaultValue: false},
			{Field: "disable_typescript_base_config", DescriptionText: getMessage("ConfigFieldDescription_disable_typescript_base_config"), ValueType: "boolean", DefaultValue: false},
			{Field: "disable_react_base_config", DescriptionText: getMessage("ConfigFieldDescription_disable_react_base_config"), ValueType: "boolean", DefaultValue: false},
			{Field: "file_extensions", DescriptionText: getMessage("ConfigFieldDescription_file_extensions"), ValueType: "object", DefaultValue: fileExtensionsObject(DefaultFileExtensions())},
		},
	}
}

var configKeys = []string{"eslint_config_file", "eslint_ignore_file", "auto_discover_eslint_config",
	"disable_javascript_base_config", "disable_lwc_base_config", "disable_slds_base_config",
	"disable_typescript_base_config", "disable_react_base_config", "file_extensions"}

// validateAndNormalizeConfig validates the user's configuration of the
// engine and returns it with the defaults filled in.
func validateAndNormalizeConfig(extractor *engineapi.ConfigValueExtractor) (Config, error) {
	if err := extractor.ValidateContainsOnlySpecifiedKeys(configKeys); err != nil {
		return Config{}, err
	}
	config := Config{ConfigRoot: extractor.ConfigRoot()}
	var err error
	if config.ESLintConfigFile, err = extractESLintConfigFile(extractor); err != nil {
		return Config{}, err
	}
	if config.ESLintIgnoreFile, err = extractESLintIgnoreFile(extractor); err != nil {
		return Config{}, err
	}
	for _, field := range []struct {
		key    string
		target *bool
	}{
		{"auto_discover_eslint_config", &config.AutoDiscoverESLintConfig},
		{"disable_javascript_base_config", &config.DisableJavaScriptBaseConfig},
		{"disable_lwc_base_config", &config.DisableLWCBaseConfig},
		{"disable_slds_base_config", &config.DisableSLDSBaseConfig},
		{"disable_typescript_base_config", &config.DisableTypeScriptBaseConfig},
		{"disable_react_base_config", &config.DisableReactBaseConfig},
	} {
		if *field.target, err = extractor.ExtractBoolean(field.key, false); err != nil {
			return Config{}, err
		}
	}
	if config.FileExtensions, err = extractFileExtensions(extractor); err != nil {
		return Config{}, err
	}
	return config, nil
}

func extractESLintConfigFile(extractor *engineapi.ConfigValueExtractor) (string, error) {
	const field = "eslint_config_file"
	file, err := extractor.ExtractFile(field, "")
	if err != nil {
		return "", err
	}
	if file != "" && !isValidLegacyConfigFileName(file) && !isValidFlatConfigFileName(file) {
		flatExts, _ := engineapi.MarshalJSONNoEscape(FlatConfigFileExts)
		legacyFiles, _ := engineapi.MarshalJSONNoEscape(LegacyConfigFiles)
		return "", errors.New(getMessage("InvalidESLintConfigFileName", extractor.FieldPath(field), string(flatExts), string(legacyFiles)))
	}
	return file, nil
}

func extractESLintIgnoreFile(extractor *engineapi.ConfigValueExtractor) (string, error) {
	const field = "eslint_ignore_file"
	file, err := extractor.ExtractFile(field, "")
	if err != nil {
		return "", err
	}
	if file != "" && filepath.Base(file) != LegacyIgnoreFile {
		return "", errors.New(getMessage("InvalidLegacyIgnoreFileName", extractor.FieldPath(field), filepath.Base(file), LegacyIgnoreFile))
	}
	return file, nil
}

func extractFileExtensions(extractor *engineapi.ConfigValueExtractor) (FileExtensions, error) {
	defaults := DefaultFileExtensions()
	fileExtensionsExtractor, err := extractor.ExtractObjectAsExtractor("file_extensions", fileExtensionsObject(defaults))
	if err != nil {
		return FileExtensions{}, err
	}
	if err := fileExtensionsExtractor.ValidateContainsOnlySpecifiedKeys(languages); err != nil {
		return FileExtensions{}, err
	}
	extToLanguage := map[string]string{}
	result := FileExtensions{}
	for _, language := range languages {
		raw, err := fileExtensionsExtractor.ExtractArray(language, func(element any, fieldPath string) (any, error) {
			return engineapi.ValidateString(element, fieldPath, fileExtPattern)
		}, stringsToAny(*defaults.forLanguage(language)))
		if err != nil {
			return FileExtensions{}, err
		}
		exts := []string{}
		for _, ext := range raw {
			lower := strings.ToLower(ext.(string))
			if !slices.Contains(exts, lower) {
				exts = append(exts, lower)
			}
		}
		for _, ext := range exts {
			if other, ok := extToLanguage[ext]; ok && other != language {
				pair, _ := engineapi.MarshalJSONNoEscape([]string{other, language})
				return FileExtensions{}, errors.New(getMessage("InvalidFileExtensionDueToItBeingListedTwice",
					fileExtensionsExtractor.FieldPath(""), ext, string(pair)))
			}
			extToLanguage[ext] = language
		}
		*result.forLanguage(language) = exts
	}
	return result, nil
}

func isValidLegacyConfigFileName(file string) bool {
	return slices.Contains(LegacyConfigFiles, strings.ToLower(filepath.Base(file)))
}

func isValidFlatConfigFileName(file string) bool {
	return slices.Contains(FlatConfigFileExts, strings.ToLower(nodeExtname(file)))
}

// Object returns the configuration as the object that CreateEngineConfig
// returns, with the fields in upstream's order.  The configuration file
// fields are left out when they are empty.
func (c Config) Object() *engineapi.ConfigObject {
	object := engineapi.ObjectOf("config_root", c.ConfigRoot)
	if c.ESLintConfigFile != "" {
		object.Set("eslint_config_file", c.ESLintConfigFile)
	}
	if c.ESLintIgnoreFile != "" {
		object.Set("eslint_ignore_file", c.ESLintIgnoreFile)
	}
	object.Set("auto_discover_eslint_config", c.AutoDiscoverESLintConfig)
	object.Set("disable_javascript_base_config", c.DisableJavaScriptBaseConfig)
	object.Set("disable_lwc_base_config", c.DisableLWCBaseConfig)
	object.Set("disable_slds_base_config", c.DisableSLDSBaseConfig)
	object.Set("disable_typescript_base_config", c.DisableTypeScriptBaseConfig)
	object.Set("disable_react_base_config", c.DisableReactBaseConfig)
	object.Set("file_extensions", fileExtensionsObject(c.FileExtensions))
	return object
}

// configFromObject reads a configuration that Config.Object produced.
// Fields that are missing take their default values.
func configFromObject(object *engineapi.ConfigObject) Config {
	config := DefaultConfig()
	if object == nil {
		return config
	}
	stringField := func(key string, target *string) {
		if value, ok := object.Get(key); ok {
			if s, ok := value.(string); ok {
				*target = s
			}
		}
	}
	boolField := func(key string, target *bool) {
		if value, ok := object.Get(key); ok {
			if b, ok := value.(bool); ok {
				*target = b
			}
		}
	}
	stringField("config_root", &config.ConfigRoot)
	stringField("eslint_config_file", &config.ESLintConfigFile)
	stringField("eslint_ignore_file", &config.ESLintIgnoreFile)
	boolField("auto_discover_eslint_config", &config.AutoDiscoverESLintConfig)
	boolField("disable_javascript_base_config", &config.DisableJavaScriptBaseConfig)
	boolField("disable_lwc_base_config", &config.DisableLWCBaseConfig)
	boolField("disable_slds_base_config", &config.DisableSLDSBaseConfig)
	boolField("disable_typescript_base_config", &config.DisableTypeScriptBaseConfig)
	boolField("disable_react_base_config", &config.DisableReactBaseConfig)
	if value, ok := object.Get("file_extensions"); ok {
		if extensions, ok := value.(*engineapi.ConfigObject); ok {
			for _, language := range languages {
				if list, ok := extensions.Get(language); ok {
					*config.FileExtensions.forLanguage(language) = anyToStrings(list)
				}
			}
		}
	}
	return config
}

func fileExtensionsObject(f FileExtensions) *engineapi.ConfigObject {
	object := engineapi.NewConfigObject()
	for _, language := range languages {
		object.Set(language, stringsToAny(*f.forLanguage(language)))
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
