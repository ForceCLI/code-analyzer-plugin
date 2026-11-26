package engineapi

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ConfigValueExtractor reads and validates the values of a configuration
// object.  Keys are matched without regard to case, and validation errors
// name the full path of the field, such as "engines.regex.custom_rules".
type ConfigValueExtractor struct {
	object                   *ConfigObject
	fieldPathRoot            string
	configRoot               string
	keysThatBypassValidation []string
}

// NewConfigValueExtractor wraps object.  fieldPathRoot is the path of the
// object within the code analyzer configuration, and configRoot is the
// folder that relative paths in the object are resolved against; the
// current directory when empty.
func NewConfigValueExtractor(object *ConfigObject, fieldPathRoot, configRoot string) *ConfigValueExtractor {
	if object == nil {
		object = NewConfigObject()
	}
	if configRoot == "" {
		configRoot, _ = os.Getwd()
	}
	return &ConfigValueExtractor{object: object, fieldPathRoot: fieldPathRoot, configRoot: configRoot}
}

// Object returns the wrapped object.
func (e *ConfigValueExtractor) Object() *ConfigObject {
	return e.object
}

// Keys returns the keys of the wrapped object.
func (e *ConfigValueExtractor) Keys() []string {
	return e.object.Keys()
}

// FieldPath returns the path of key within the configuration, or the path
// of the object when key is empty.
func (e *ConfigValueExtractor) FieldPath(key string) string {
	if key == "" {
		return e.fieldPathRoot
	}
	if e.fieldPathRoot != "" {
		return e.fieldPathRoot + "." + key
	}
	return key
}

// ConfigRoot returns the folder relative paths are resolved against.
func (e *ConfigValueExtractor) ConfigRoot() string {
	return e.configRoot
}

// ValidateContainsOnlySpecifiedKeys fails when the object has a key, in any
// case, that is not one of keys and was not added with
// AddKeysThatBypassValidation.
func (e *ConfigValueExtractor) ValidateContainsOnlySpecifiedKeys(keys []string) error {
	lowercaseKeys := make([]string, len(keys))
	for i, k := range keys {
		lowercaseKeys[i] = strings.ToLower(k)
	}
	for _, key := range e.Keys() {
		if !contains(lowercaseKeys, strings.ToLower(key)) && !contains(e.keysThatBypassValidation, key) {
			root := e.fieldPathRoot
			if root == "" {
				root = "<TopLevel>"
			}
			sorted := append([]string(nil), keys...)
			SortStrings(sorted)
			encoded, _ := MarshalJSONNoEscape(sorted)
			return errors.New(sharedMessage("ConfigObjectContainsInvalidKey", root, key, string(encoded)))
		}
	}
	return nil
}

// AddKeysThatBypassValidation adds keys that ValidateContainsOnlySpecifiedKeys
// accepts without listing them as valid keys.
func (e *ConfigValueExtractor) AddKeysThatBypassValidation(keys []string) {
	e.keysThatBypassValidation = append(e.keysThatBypassValidation, keys...)
}

// HasValueDefinedFor reports whether key has a value other than null.
func (e *ConfigValueExtractor) HasValueDefinedFor(key string) bool {
	return ValueUsingCaseInsensitiveKey(e.object, key) != nil
}

func (e *ConfigValueExtractor) value(key string) any {
	return ValueUsingCaseInsensitiveKey(e.object, key)
}

// ExtractRequiredBoolean returns the boolean at key.
func (e *ConfigValueExtractor) ExtractRequiredBoolean(key string) (bool, error) {
	return ValidateBoolean(e.value(key), e.FieldPath(key))
}

// ExtractBoolean returns the boolean at key, or defaultValue when key has
// no value.
func (e *ConfigValueExtractor) ExtractBoolean(key string, defaultValue bool) (bool, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredBoolean(key)
}

// ExtractRequiredNumber returns the number at key.
func (e *ConfigValueExtractor) ExtractRequiredNumber(key string) (float64, error) {
	return ValidateNumber(e.value(key), e.FieldPath(key))
}

// ExtractNumber returns the number at key, or defaultValue when key has no
// value.
func (e *ConfigValueExtractor) ExtractNumber(key string, defaultValue float64) (float64, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredNumber(key)
}

// ExtractRequiredString returns the string at key.  When pattern is not
// nil the string must match it.
func (e *ConfigValueExtractor) ExtractRequiredString(key string, pattern *regexp.Regexp) (string, error) {
	return ValidateString(e.value(key), e.FieldPath(key), pattern)
}

// ExtractString returns the string at key, or defaultValue when key has no
// value.
func (e *ConfigValueExtractor) ExtractString(key, defaultValue string, pattern *regexp.Regexp) (string, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredString(key, pattern)
}

// ExtractRequiredSeverityLevel returns the severity level at key.
func (e *ConfigValueExtractor) ExtractRequiredSeverityLevel(key string) (SeverityLevel, error) {
	return ValidateSeverityLevel(e.value(key), e.FieldPath(key))
}

// ExtractSeverityLevel returns the severity level at key, or defaultValue
// when key has no value.
func (e *ConfigValueExtractor) ExtractSeverityLevel(key string, defaultValue SeverityLevel) (SeverityLevel, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredSeverityLevel(key)
}

// ExtractRequiredObject returns the object at key.
func (e *ConfigValueExtractor) ExtractRequiredObject(key string) (*ConfigObject, error) {
	return ValidateObject(e.value(key), e.FieldPath(key))
}

// ExtractRequiredObjectAsExtractor returns the object at key wrapped in an
// extractor.  As upstream, the new extractor resolves relative paths
// against the current directory, not this extractor's config root.
func (e *ConfigValueExtractor) ExtractRequiredObjectAsExtractor(key string) (*ConfigValueExtractor, error) {
	object, err := e.ExtractRequiredObject(key)
	if err != nil {
		return nil, err
	}
	return NewConfigValueExtractor(object, e.FieldPath(key), ""), nil
}

// ExtractObject returns the object at key, or defaultValue when key has no
// value.
func (e *ConfigValueExtractor) ExtractObject(key string, defaultValue *ConfigObject) (*ConfigObject, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredObject(key)
}

// ExtractObjectAsExtractor is ExtractObject with the result wrapped in an
// extractor; an empty object when there is no value and no default.
func (e *ConfigValueExtractor) ExtractObjectAsExtractor(key string, defaultValue *ConfigObject) (*ConfigValueExtractor, error) {
	object, err := e.ExtractObject(key, defaultValue)
	if err != nil {
		return nil, err
	}
	if object == nil {
		object = NewConfigObject()
	}
	return NewConfigValueExtractor(object, e.FieldPath(key), ""), nil
}

// ElementValidator validates one element of an array.  elementFieldPath is
// the path of the element, such as "engines.regex.files[2]".
type ElementValidator func(element any, elementFieldPath string) (any, error)

// ExtractRequiredArray returns the array at key, with each element passed
// through elementValidator when it is not nil.
func (e *ConfigValueExtractor) ExtractRequiredArray(key string, elementValidator ElementValidator) ([]any, error) {
	return ValidateArray(e.value(key), e.FieldPath(key), elementValidator)
}

// ExtractArray returns the array at key, or defaultValue when key has no
// value.
func (e *ConfigValueExtractor) ExtractArray(key string, elementValidator ElementValidator, defaultValue []any) ([]any, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredArray(key, elementValidator)
}

// ExtractStringArray returns the array of strings at key, or defaultValue
// when key has no value.
func (e *ConfigValueExtractor) ExtractStringArray(key string, defaultValue []string) ([]string, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	values, err := e.ExtractRequiredArray(key, func(element any, path string) (any, error) {
		return ValidateString(element, path, nil)
	})
	if err != nil {
		return nil, err
	}
	strs := make([]string, len(values))
	for i, v := range values {
		strs[i] = v.(string)
	}
	return strs, nil
}

// ExtractRequiredObjectArrayAsExtractorArray returns the array of objects
// at key, each wrapped in an extractor.
func (e *ConfigValueExtractor) ExtractRequiredObjectArrayAsExtractorArray(key string) ([]*ConfigValueExtractor, error) {
	values, err := e.ExtractRequiredArray(key, validateObjectElement)
	if err != nil {
		return nil, err
	}
	return e.objectExtractors(key, values), nil
}

// ExtractObjectArrayAsExtractorArray is
// ExtractRequiredObjectArrayAsExtractorArray with a default for a key that
// has no value.
func (e *ConfigValueExtractor) ExtractObjectArrayAsExtractorArray(key string, defaultValue []*ConfigObject) ([]*ConfigValueExtractor, error) {
	if !e.HasValueDefinedFor(key) {
		values := make([]any, len(defaultValue))
		for i, v := range defaultValue {
			values[i] = v
		}
		return e.objectExtractors(key, values), nil
	}
	return e.ExtractRequiredObjectArrayAsExtractorArray(key)
}

func (e *ConfigValueExtractor) objectExtractors(key string, values []any) []*ConfigValueExtractor {
	extractors := make([]*ConfigValueExtractor, len(values))
	for i, v := range values {
		extractors[i] = NewConfigValueExtractor(v.(*ConfigObject), e.FieldPath(key)+"["+JSString(float64(i))+"]", "")
	}
	return extractors
}

func validateObjectElement(element any, path string) (any, error) {
	return ValidateObject(element, path)
}

// ExtractRequiredFile returns the absolute path of the existing file named
// at key, which may be relative to the config root.
func (e *ConfigValueExtractor) ExtractRequiredFile(key string) (string, error) {
	return ValidateFile(e.value(key), e.FieldPath(key), []string{e.configRoot})
}

// ExtractFile returns ExtractRequiredFile, or defaultValue when key has no
// value.
func (e *ConfigValueExtractor) ExtractFile(key, defaultValue string) (string, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredFile(key)
}

// ExtractRequiredFolder returns the absolute path of the existing folder
// named at key, which may be relative to the config root.
func (e *ConfigValueExtractor) ExtractRequiredFolder(key string) (string, error) {
	return ValidateFolder(e.value(key), e.FieldPath(key), []string{e.configRoot})
}

// ExtractFolder returns ExtractRequiredFolder, or defaultValue when key has
// no value.
func (e *ConfigValueExtractor) ExtractFolder(key, defaultValue string) (string, error) {
	if !e.HasValueDefinedFor(key) {
		return defaultValue, nil
	}
	return e.ExtractRequiredFolder(key)
}

// ValidateBoolean checks that value is a boolean.
func ValidateBoolean(value any, fieldPath string) (bool, error) {
	if err := validateType("boolean", value, fieldPath); err != nil {
		return false, err
	}
	return value.(bool), nil
}

// ValidateNumber checks that value is a number.
func ValidateNumber(value any, fieldPath string) (float64, error) {
	if err := validateType("number", value, fieldPath); err != nil {
		return 0, err
	}
	f, _ := ToFloat(value)
	return f, nil
}

// ValidateString checks that value is a string that matches pattern when
// pattern is not nil.
func ValidateString(value any, fieldPath string, pattern *regexp.Regexp) (string, error) {
	if err := validateType("string", value, fieldPath); err != nil {
		return "", err
	}
	s := value.(string)
	if pattern != nil && !pattern.MatchString(s) {
		return "", errors.New(sharedMessage("ConfigValueMustMatchRegExp", fieldPath, RegExpString(pattern)))
	}
	return s, nil
}

// RegExpString writes a Go regular expression the way JavaScript writes a
// RegExp: /source/flags.  Only the i flag is translated.
func RegExpString(pattern *regexp.Regexp) string {
	source := pattern.String()
	flags := ""
	if strings.HasPrefix(source, "(?i)") {
		source = strings.TrimPrefix(source, "(?i)")
		flags = "i"
	}
	return "/" + source + "/" + flags
}

// ValidateJavaCommand checks that value is a command name with no path
// separators or an absolute path.
func ValidateJavaCommand(value any, fieldPath string) (string, error) {
	s, err := ValidateString(value, fieldPath, nil)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(s) {
		return s, nil
	}
	if !strings.ContainsAny(s, `/\:`) {
		return s, nil
	}
	return "", errors.New(sharedMessage("ConfigValueMustBeCommandNameOrAbsolutePath", fieldPath))
}

// ValidateSeverityLevel checks that value is a severity level number (1 to
// 5) or name.  A name is matched without regard to case.
func ValidateSeverityLevel(raw any, fieldPath string) (SeverityLevel, error) {
	value := raw
	if s, ok := raw.(string); ok && len(utf16.Encode([]rune(s))) > 1 {
		first, size := utf8.DecodeRuneInString(s)
		value = strings.ToUpper(string(first)) + strings.ToLower(s[size:])
	}
	switch v := value.(type) {
	case string:
		if level, ok := SeverityLevelNamed(v); ok {
			return level, nil
		}
	default:
		if f, ok := ToFloat(v); ok && f == float64(int(f)) && f >= 1 && f <= 5 {
			return SeverityLevel(int(f)), nil
		}
	}
	received := "undefined"
	if encoded, err := MarshalJSONNoEscape(raw); err == nil {
		received = string(encoded)
	}
	return 0, errors.New(sharedMessage("ConfigValueNotAValidSeverityLevel", fieldPath,
		`["Critical","High","Moderate","Low","Info",1,2,3,4,5]`, received))
}

// ValidateObject checks that value is an object.
func ValidateObject(value any, fieldPath string) (*ConfigObject, error) {
	if err := validateType("object", value, fieldPath); err != nil {
		return nil, err
	}
	return value.(*ConfigObject), nil
}

// ValidateArray checks that value is an array, passing each element
// through elementValidator when it is not nil.
func ValidateArray(value any, fieldPath string, elementValidator ElementValidator) ([]any, error) {
	array, ok := value.([]any)
	if !ok {
		return nil, errors.New(sharedMessage("ConfigValueMustBeOfType", fieldPath, "array", DataType(value)))
	}
	if elementValidator == nil {
		return array, nil
	}
	validated := make([]any, len(array))
	for i, element := range array {
		v, err := elementValidator(element, fieldPath+"["+JSString(float64(i))+"]")
		if err != nil {
			return nil, err
		}
		validated[i] = v
	}
	return validated, nil
}

// ValidateFile checks that value names an existing file, absolute or
// relative to one of possibleRoots or to the current directory, and returns
// its absolute path.
func ValidateFile(value any, fieldPath string, possibleRoots []string) (string, error) {
	file, err := ValidatePath(value, fieldPath, possibleRoots)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(file); err == nil && info.IsDir() {
		return "", errors.New(sharedMessage("ConfigFileValueMustNotBeFolder", fieldPath, file))
	}
	return file, nil
}

// ValidateFolder is ValidateFile for a folder.
func ValidateFolder(value any, fieldPath string, possibleRoots []string) (string, error) {
	folder, err := ValidatePath(value, fieldPath, possibleRoots)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(folder); err == nil && !info.IsDir() {
		return "", errors.New(sharedMessage("ConfigFolderValueMustNotBeFile", fieldPath, folder))
	}
	return folder, nil
}

// ValidatePath checks that value names an existing file or folder and
// returns its absolute path.
func ValidatePath(value any, fieldPath string, possibleRoots []string) (string, error) {
	s, err := ValidateString(value, fieldPath, nil)
	if err != nil {
		return "", err
	}
	var paths []string
	for _, root := range possibleRoots {
		paths = append(paths, toAbsolutePath(s, root))
	}
	paths = append(paths, toAbsolutePath(s, ""))
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New(sharedMessage("ConfigPathValueDoesNotExist", fieldPath, paths[0]))
}

func toAbsolutePath(value, root string) string {
	value = strings.NewReplacer(`\`, string(filepath.Separator), "/", string(filepath.Separator)).Replace(value)
	if root == "" {
		abs, err := filepath.Abs(value)
		if err != nil {
			return value
		}
		return abs
	}
	if strings.HasPrefix(value, root) {
		return value
	}
	// Node's path.join keeps a trailing separator; filepath.Join drops it.
	joined := filepath.Join(root, value)
	sep := string(filepath.Separator)
	if strings.HasSuffix(value, sep) && !strings.HasSuffix(joined, sep) {
		joined += sep
	}
	return joined
}

func validateType(expected string, value any, fieldPath string) error {
	if actual := DataType(value); actual != expected {
		return errors.New(sharedMessage("ConfigValueMustBeOfType", fieldPath, expected, actual))
	}
	return nil
}

// ValueUsingCaseInsensitiveKey returns the value at key, matching the key
// exactly first and then without regard to case.  It returns nil when no
// key matches.
func ValueUsingCaseInsensitiveKey(object *ConfigObject, key string) any {
	if v, ok := object.Get(key); ok {
		return v
	}
	lower := strings.ToLower(key)
	for _, actual := range object.Keys() {
		if strings.ToLower(actual) == lower {
			v, _ := object.Get(actual)
			return v
		}
	}
	return nil
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
