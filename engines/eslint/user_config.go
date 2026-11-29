package eslint

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/flatconfig"
)

// configError is an exception that ESLint throws while it builds or uses
// its configuration array: the JavaScript error name and the message.
type configError struct {
	name    string
	message string
}

func (e *configError) Error() string {
	return e.name + ": " + e.message
}

// userFlatConfig is a user's flat configuration file, evaluated by
// flatconfig and converted to configuration elements as ESLint 9.39.5's
// FlatConfigArray normalizes and validates them.
type userFlatConfig struct {
	file     string
	elements []configElement
	// normalizeErr is the error of FlatConfigArray.normalize, which ESLint
	// throws on the first configuration lookup.
	normalizeErr *configError
}

// userElement holds what a configuration object of the user's file sets
// beyond the fields that base elements have.
type userElement struct {
	// index is the position of the object in the user's array.
	index int
	// name is the object's name as config-array's getConfigName gives
	// it: "(unnamed)" or the quoted name.
	name string
	// patterns are the files entries; an entry with several patterns
	// matches a file that every pattern matches. hasFiles is false when
	// the object has no files key.
	patterns [][]string
	hasFiles bool
	ignores  []string
	// hasIgnores is set when the object has an ignores key; global is set
	// when that is its only key besides name, which makes the patterns
	// global ignores.
	hasIgnores bool
	global     bool
	// ruleOrder lists the rules of the object in key order.
	ruleOrder []string
	settings  *flatconfig.Object
	// globals is languageOptions.globals; unknownLanguageOption is the
	// first other key of languageOptions, which ESLint's JavaScript
	// language rejects.
	globals               *flatconfig.Object
	invalidGlobals        bool
	hasLanguageOptions    bool
	unknownLanguageOption string
	linterOptions         linterOptionsOverride
	// mergeErr is the error that ESLint's ObjectSchema throws when it
	// validates the object, on the lookup of a file that it applies to.
	mergeErr *configError
}

// linterOptionsOverride holds the linterOptions an object sets.
type linterOptionsOverride struct {
	noInlineConfig                *bool
	reportUnusedDisableDirectives *string
	reportUnusedInlineConfigs     *string
}

// unsupportedConfigError is a construct of the user's file that the port
// does not apply.
type unsupportedConfigError struct {
	construct string
}

func (e *unsupportedConfigError) Error() string {
	return e.construct
}

func eslintJSRules(config string) []string {
	var block configBlock
	switch config {
	case "all":
		block = loadCatalog().Configs.JavaScriptAll
	case "recommended":
		block = loadCatalog().Configs.LWCRecommended[1]
	}
	names := make([]string, 0, len(block.Rules))
	for name := range block.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// loadUserFlatConfig evaluates a flat configuration file. The error is a
// *flatconfig.UnsupportedError or *unsupportedConfigError for a construct
// the port does not apply, or a *flatconfig.ModuleError for an error that
// loading the file in Node.js gives too.
func loadUserFlatConfig(file string) (*userFlatConfig, error) {
	value, err := flatconfig.Evaluate(file, flatconfig.Environment{ESLintJSRules: eslintJSRules})
	if err != nil {
		return nil, err
	}
	return convertUserConfig(file, value)
}

// convertUserConfig converts the value of the file as upstream's
// loadUserConfigFile and ESLint's FlatConfigArray take it: an array is the
// list of configuration objects and any other value is one object.
func convertUserConfig(file string, value flatconfig.Value) (*userFlatConfig, error) {
	items := []flatconfig.Value{value}
	if array, ok := value.(*flatconfig.Array); ok {
		items = array.Elements
	}
	result := &userFlatConfig{file: file}
	// FlatConfigArray.normalize first flattens the array, which has no
	// array or function types enabled.
	for _, item := range items {
		switch item.(type) {
		case *flatconfig.Array:
			result.normalizeErr = &configError{"TypeError", "Unexpected array."}
			return result, nil
		case *flatconfig.Function:
			result.normalizeErr = &configError{"TypeError", "Unexpected function."}
			return result, nil
		}
	}
	for i, item := range items {
		object, ok := item.(*flatconfig.Object)
		if !ok {
			message := "Unexpected non-object config."
			switch {
			case item == nil:
				message = "Unexpected null config."
			case item == flatconfig.Undefined:
				message = "Unexpected undefined config."
			case flatconfig.IsObject(item):
				return nil, &unsupportedConfigError{fmt.Sprintf("a plugin package as the configuration object at index %d", i)}
			}
			result.normalizeErr = indexedConfigError(configName(nil), i, message)
			return result, nil
		}
		if object.Has("basePath") {
			return nil, &unsupportedConfigError{fmt.Sprintf("the basePath key of the configuration object at index %d", i)}
		}
		element := configElement{user: &userElement{index: i, name: configName(object)}}
		if err := convertFilesAndIgnores(object, element.user); err != nil {
			if ce, ok := err.(*configError); ok {
				result.normalizeErr = indexedConfigError(element.user.name, i, ce.message)
				return result, nil
			}
			return nil, err
		}
		if err := convertKeys(object, &element); err != nil {
			return nil, err
		}
		result.elements = append(result.elements, element)
	}
	return result, nil
}

// indexedConfigError is the error of FlatConfigArray.normalize for an
// object of the user's array: the ConfigError message with the index that
// wrapConfigErrorWithDetails adds.
func indexedConfigError(name string, index int, message string) *configError {
	full := "Config " + name + ": " + message
	return &configError{"TypeError", strings.TrimSuffix(full, ".") + fmt.Sprintf(" at user-defined index %d.", index)}
}

func configName(object *flatconfig.Object) string {
	if object != nil {
		if name, ok := object.Get("name"); ok {
			if s, ok := name.(string); ok && s != "" {
				return `"` + s + `"`
			}
		}
	}
	return "(unnamed)"
}

// normalizePattern removes a leading "./", as config-array's
// normalizeConfigPatterns does.
func normalizePattern(pattern string) string {
	if strings.HasPrefix(pattern, "./") {
		return pattern[2:]
	}
	if strings.HasPrefix(pattern, "!./") {
		return "!" + pattern[3:]
	}
	return pattern
}

// convertFilesAndIgnores validates files and ignores as config-array's
// assertValidBaseConfig does.
func convertFilesAndIgnores(object *flatconfig.Object, user *userElement) error {
	if files, ok := object.Get("files"); ok {
		array, isArray := files.(*flatconfig.Array)
		if !isArray || len(array.Elements) == 0 {
			return &configError{"TypeError", `Key "files": Expected value to be a non-empty array.`}
		}
		user.hasFiles = true
		for _, item := range array.Elements {
			switch v := item.(type) {
			case string:
				user.patterns = append(user.patterns, []string{normalizePattern(v)})
			case *flatconfig.Array:
				var all []string
				for _, p := range v.Elements {
					s, ok := p.(string)
					if !ok {
						if _, isFunction := p.(*flatconfig.Function); isFunction {
							return &unsupportedConfigError{"a function in files"}
						}
						return &configError{"TypeError", `Key "files": Expected array to only contain strings and functions.`}
					}
					all = append(all, normalizePattern(s))
				}
				user.patterns = append(user.patterns, all)
			case *flatconfig.Function:
				return &unsupportedConfigError{"a function in files"}
			default:
				return &configError{"TypeError", `Key "files": Items must be a string, a function, or an array of strings and functions.`}
			}
		}
	}
	if ignores, ok := object.Get("ignores"); ok {
		array, isArray := ignores.(*flatconfig.Array)
		if !isArray {
			return &configError{"TypeError", `Key "ignores": Expected value to be an array.`}
		}
		user.hasIgnores = true
		user.ignores = []string{}
		for _, item := range array.Elements {
			s, ok := item.(string)
			if !ok {
				if _, isFunction := item.(*flatconfig.Function); isFunction {
					return &unsupportedConfigError{"a function in ignores"}
				}
				return &configError{"TypeError", `Key "ignores": Expected array to only contain strings and functions.`}
			}
			user.ignores = append(user.ignores, normalizePattern(s))
		}
		nonMeta := 0
		for _, key := range object.Keys() {
			if key != "name" && key != "basePath" {
				nonMeta++
			}
		}
		user.global = nonMeta == 1
	}
	return nil
}

var eslintrcKeys = []string{"env", "extends", "globals", "ignorePatterns", "noInlineConfig", "overrides", "parser", "parserOptions", "reportUnusedDisableDirectives", "root"}

// convertKeys converts the keys of an object other than files and
// ignores. ObjectSchema's validation errors are kept for the lookup of a
// file that the object applies to; keys whose effect the port does not
// reproduce return an *unsupportedConfigError.
func convertKeys(object *flatconfig.Object, element *configElement) error {
	user := element.user
	where := fmt.Sprintf("of the configuration object at index %d", user.index)
	setMergeErr := func(message string) {
		if user.mergeErr == nil {
			user.mergeErr = &configError{"ConfigError", "Config " + user.name + ": " + message}
		}
	}
	for _, key := range object.Keys() {
		value, _ := object.Get(key)
		switch {
		case key == "files" || key == "ignores":
		case key == "name":
			if _, ok := value.(string); !ok {
				setMergeErr(`Key "name": Property must be a string.`)
			}
		case slices.Contains(eslintrcKeys, key):
			setMergeErr(fmt.Sprintf(`Key "%s": This appears to be in eslintrc format rather than flat config format.`, key))
		case key == "language" || key == "processor":
			return &unsupportedConfigError{fmt.Sprintf("the %s key %s", key, where)}
		case key == "settings":
			settings, ok := value.(*flatconfig.Object)
			if !ok {
				if flatconfig.IsObject(value) {
					return &unsupportedConfigError{"settings that are not a plain object " + where}
				}
				setMergeErr(`Key "settings": Expected an object.`)
				continue
			}
			if _, err := toOptionValue(settings); err != nil {
				return &unsupportedConfigError{fmt.Sprintf("%s in the settings %s", err, where)}
			}
			user.settings = settings
		case key == "linterOptions":
			if err := convertLinterOptions(value, user, setMergeErr); err != nil {
				return err
			}
		case key == "languageOptions":
			options, ok := value.(*flatconfig.Object)
			if !ok {
				if flatconfig.IsObject(value) {
					return &unsupportedConfigError{"languageOptions that are not a plain object " + where}
				}
				setMergeErr(`Key "languageOptions": Expected an object.`)
				continue
			}
			user.hasLanguageOptions = true
			for _, option := range options.Keys() {
				v, _ := options.Get(option)
				switch option {
				case "globals":
					switch globals := v.(type) {
					case *flatconfig.Object:
						user.globals = globals
						user.invalidGlobals = false
					case *flatconfig.Plugin, *flatconfig.Function:
						return &unsupportedConfigError{"languageOptions.globals that are not a plain object " + where}
					default:
						// deepMerge keeps the earlier globals for undefined;
						// ESLint's JavaScript language rejects any other value.
						if v != flatconfig.Undefined {
							user.globals = nil
							user.invalidGlobals = true
						}
					}
				case "ecmaVersion", "sourceType", "parser", "parserOptions", "tolerant", "customSyntax":
					return &unsupportedConfigError{fmt.Sprintf("languageOptions.%s %s", option, where)}
				default:
					if user.unknownLanguageOption == "" {
						user.unknownLanguageOption = option
					}
				}
			}
		case key == "plugins":
			if err := convertPlugins(value, element, setMergeErr, where); err != nil {
				return err
			}
		case key == "rules":
			if err := convertRules(value, element, setMergeErr, where); err != nil {
				return err
			}
		default:
			setMergeErr(fmt.Sprintf(`Unexpected key "%s" found.`, key))
		}
	}
	return nil
}

func convertLinterOptions(value flatconfig.Value, user *userElement, setMergeErr func(string)) error {
	options, ok := value.(*flatconfig.Object)
	if !ok {
		if flatconfig.IsObject(value) {
			return &unsupportedConfigError{fmt.Sprintf("linterOptions that are not a plain object of the configuration object at index %d", user.index)}
		}
		setMergeErr(`Key "linterOptions": Expected an object.`)
		return nil
	}
	for _, key := range options.Keys() {
		v, _ := options.Get(key)
		switch key {
		case "noInlineConfig":
			b, ok := v.(bool)
			if !ok {
				setMergeErr(`Key "linterOptions": Key "noInlineConfig": Expected a Boolean.`)
				continue
			}
			user.linterOptions.noInlineConfig = &b
		case "reportUnusedDisableDirectives":
			severity, ok := directiveSeverity(v, true)
			if !ok {
				setMergeErr(`Key "linterOptions": Key "reportUnusedDisableDirectives": Expected one of: "error", "warn", "off", 0, 1, 2, or a boolean.`)
				continue
			}
			user.linterOptions.reportUnusedDisableDirectives = &severity
		case "reportUnusedInlineConfigs":
			severity, ok := directiveSeverity(v, false)
			if !ok {
				setMergeErr(`Key "linterOptions": Key "reportUnusedInlineConfigs": Expected one of: "error", "warn", "off", 0, 1, or 2.`)
				continue
			}
			user.linterOptions.reportUnusedInlineConfigs = &severity
		default:
			setMergeErr(fmt.Sprintf(`Key "linterOptions": Unexpected key "%s" found.`, key))
		}
	}
	return nil
}

// directiveSeverity converts a linterOptions severity to "off", "warn" or
// "error", as disableDirectiveSeveritySchema and
// unusedInlineConfigsSeveritySchema merge it.
func directiveSeverity(v flatconfig.Value, allowBoolean bool) (string, bool) {
	switch x := v.(type) {
	case bool:
		if !allowBoolean {
			return "", false
		}
		if x {
			return "warn", true
		}
		return "off", true
	case string:
		switch x {
		case "off", "warn", "error":
			return x, true
		}
	case float64:
		switch x {
		case 0:
			return "off", true
		case 1:
			return "warn", true
		case 2:
			return "error", true
		}
	}
	return "", false
}

func convertPlugins(value flatconfig.Value, element *configElement, setMergeErr func(string), where string) error {
	switch value.(type) {
	case *flatconfig.Array:
		setMergeErr(`Key "plugins": This appears to be in eslintrc format (array of strings) rather than flat config format (object).`)
		return nil
	case *flatconfig.Object:
	default:
		if flatconfig.IsObject(value) {
			return &unsupportedConfigError{"plugins that are not a plain object " + where}
		}
		setMergeErr(`Key "plugins": Expected an object.`)
		return nil
	}
	plugins := value.(*flatconfig.Object)
	for _, key := range plugins.Keys() {
		v, _ := plugins.Get(key)
		plugin, ok := v.(*flatconfig.Plugin)
		if !ok {
			if flatconfig.IsObject(v) {
				return &unsupportedConfigError{fmt.Sprintf("the plugin '%s' %s, which is not a plugin package the port knows", key, where)}
			}
			if _, isFunction := v.(*flatconfig.Function); isFunction {
				return &unsupportedConfigError{fmt.Sprintf("the plugin '%s' %s, which is not a plugin package the port knows", key, where)}
			}
			setMergeErr(fmt.Sprintf(`Key "plugins": Key "%s": Expected an object.`, key))
			continue
		}
		if plugin.Namespace != "" && key != plugin.Namespace {
			return &unsupportedConfigError{fmt.Sprintf("the plugin '%s' registered as '%s' %s (the port supports it only as '%s')", plugin.Package, key, where, plugin.Namespace)}
		}
		element.plugins = append(element.plugins, key)
	}
	return nil
}

var ruleSeverities = map[any]int{0.0: 0, "off": 0, 1.0: 1, "warn": 1, 2.0: 2, "error": 2}

func convertRules(value flatconfig.Value, element *configElement, setMergeErr func(string), where string) error {
	rules, ok := value.(*flatconfig.Object)
	if !ok {
		if flatconfig.IsObject(value) {
			return &unsupportedConfigError{"rules that are not a plain object " + where}
		}
		setMergeErr(`Key "rules": Expected an object.`)
		return nil
	}
	element.rules = map[string]ruleEntry{}
	for _, id := range rules.Keys() {
		v, _ := rules.Get(id)
		invalid := fmt.Sprintf(`Key "rules": Key "%s": Expected severity of "off", 0, "warn", 1, "error", or 2.`, id)
		var severityValue flatconfig.Value
		var options []flatconfig.Value
		switch x := v.(type) {
		case string, float64:
			severityValue = x
		case *flatconfig.Array:
			if len(x.Elements) > 0 {
				severityValue = x.Elements[0]
				options = x.Elements[1:]
			} else {
				severityValue = flatconfig.Undefined
			}
		default:
			setMergeErr(invalid)
			continue
		}
		severity, ok := ruleSeverities[severityValue]
		if !ok {
			setMergeErr(invalid)
			continue
		}
		entry := ruleEntry{Severity: severity, fromUser: true}
		for _, option := range options {
			converted, err := toOptionValue(option)
			if err != nil {
				return &unsupportedConfigError{fmt.Sprintf("%s in the options of the rule '%s' %s", err, id, where)}
			}
			raw, err := json.Marshal(converted)
			if err != nil {
				return &unsupportedConfigError{fmt.Sprintf("the options of the rule '%s' %s", id, where)}
			}
			entry.Options = append(entry.Options, raw)
		}
		element.rules[id] = entry
		element.user.ruleOrder = append(element.user.ruleOrder, id)
	}
	return nil
}

// toOptionValue converts a value of the file to the value that
// structuredClone and the linter give rule options and settings: maps,
// slices, float64, string, bool and nil.
func toOptionValue(v flatconfig.Value) (any, error) {
	switch x := v.(type) {
	case nil, string, float64, bool:
		return x, nil
	case *flatconfig.Object:
		m := make(map[string]any, x.Len())
		for _, key := range x.Keys() {
			value, _ := x.Get(key)
			converted, err := toOptionValue(value)
			if err != nil {
				return nil, err
			}
			m[key] = converted
		}
		return m, nil
	case *flatconfig.Array:
		list := make([]any, len(x.Elements))
		for i, e := range x.Elements {
			converted, err := toOptionValue(e)
			if err != nil {
				return nil, err
			}
			list[i] = converted
		}
		return list, nil
	case *flatconfig.Plugin:
		return nil, errors.New("a plugin package")
	case *flatconfig.Function:
		return nil, errors.New("a function")
	}
	if v == flatconfig.Undefined {
		return nil, errors.New("an undefined value")
	}
	return nil, fmt.Errorf("a value of type %T", v)
}
