package flatconfig

import (
	"fmt"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// This file ports defineConfig and globalIgnores of @eslint/config-helpers
// 0.4.2 (dist/cjs/index.cjs), which eslint/config of ESLint 9.39.5
// exports. Their TypeErrors become ModuleErrors with the same messages.

var eslintrcKeys = []string{"env", "extends", "globals", "ignorePatterns", "noInlineConfig", "overrides", "parser", "parserOptions", "reportUnusedDisableDirectives", "root"}

var allowedGlobalIgnoreKeys = map[string]bool{"basePath": true, "ignores": true, "name": true}

func typeError(message string) error {
	return &ModuleError{Message: message}
}

type indexedValue struct {
	indexPath string
	value     Value
}

func flatTraverse(list []Value, indexPath string) []indexedValue {
	var result []indexedValue
	for i, v := range list {
		path := fmt.Sprintf("[%d]", i)
		if indexPath != "" {
			path = indexPath + path
		}
		if array, ok := v.(*Array); ok {
			result = append(result, flatTraverse(array.Elements, path)...)
			continue
		}
		result = append(result, indexedValue{path, v})
	}
	return result
}

// truthy reports whether a value is truthy in JavaScript.
func truthy(v Value) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case string:
		return x != ""
	}
	return v != Undefined
}

func getProperty(v Value, key string) Value {
	if o, ok := v.(*Object); ok {
		if value, ok := o.Get(key); ok {
			return value
		}
	}
	return Undefined
}

func hasProperty(v Value, key string) bool {
	o, ok := v.(*Object)
	return ok && o.Has(key)
}

func toJSString(v Value) string {
	switch x := v.(type) {
	case *Function:
		return "function " + x.Name + "() { [native code] }"
	case *Array:
		parts := make([]string, len(x.Elements))
		for i, e := range x.Elements {
			if !jsvalue.IsNullish(e) {
				parts[i] = toJSString(e)
			}
		}
		return strings.Join(parts, ",")
	case *Object, *Plugin:
		return "[object Object]"
	}
	return jsvalue.ToString(v)
}

func defineConfig(e *evaluator, args []Value, at position) (Value, error) {
	if len(args) == 0 {
		return nil, typeError("Expected one or more arguments.")
	}
	names := map[*Object]string{}
	var configs []*Object
	for _, item := range flatTraverse(args, "") {
		config, ok := item.value.(*Object)
		if !ok {
			if IsObject(item.value) {
				return nil, e.unsupportedAt(at, "a configuration object that is a plugin package")
			}
			if _, ok := item.value.(*Function); ok {
				return nil, e.unsupportedAt(at, "a function as a configuration object")
			}
			return nil, typeError(fmt.Sprintf("Expected an object but received %s.", toJSString(item.value)))
		}
		if name := getProperty(config, "name"); truthy(name) {
			names[config] = toJSString(name)
		} else {
			names[config] = "UserConfig" + item.indexPath
		}
		configs = append(configs, config)
	}
	result := &Array{Elements: []Value{}}
	for _, config := range configs {
		processed, err := processExtends(e, config, names, at)
		if err != nil {
			return nil, err
		}
		for _, c := range processed {
			result.Elements = append(result.Elements, c)
		}
	}
	return result, nil
}

func isLegacyConfig(config *Object) bool {
	if _, ok := getProperty(config, "plugins").(*Array); ok {
		return true
	}
	for _, key := range eslintrcKeys {
		if config.Has(key) {
			return true
		}
	}
	return false
}

func isGlobalIgnores(config *Object) bool {
	for _, key := range config.Keys() {
		if !allowedGlobalIgnoreKeys[key] {
			return false
		}
	}
	return true
}

func getPluginMember(id string) (string, string) {
	first := strings.Index(id, "/")
	if first == -1 {
		return "", id
	}
	namespace := id[:first]
	if namespace != "" && namespace[0] == '@' && namespace != "@" {
		if second := strings.Index(id[first+1:], "/"); second != -1 {
			second += first + 1
			return id[:second], id[second+1:]
		}
	}
	return namespace, id[first+1:]
}

// findPluginConfig resolves a string in extends. Only the configs of
// @eslint/js are known; its meta has no namespace, so its configs are
// used as they are.
func findPluginConfig(e *evaluator, config *Object, pluginConfigName string, at position) (Value, error) {
	namespace, configName := getPluginMember(pluginConfigName)
	plugin := getProperty(getProperty(config, "plugins"), namespace)
	if plugin == Undefined || plugin == nil {
		return nil, typeError(fmt.Sprintf("Plugin \"%s\" not found.", namespace))
	}
	p, ok := plugin.(*Plugin)
	if !ok || p.Configs == nil {
		return nil, e.unsupportedAt(at, fmt.Sprintf("the extends entry '%s', whose plugin configurations the port does not have", pluginConfigName))
	}
	isUsable := func(v Value) bool {
		if _, ok := v.(*Array); ok {
			return true
		}
		o, ok := v.(*Object)
		return ok && !isLegacyConfig(o)
	}
	direct := getProperty(p.Configs, configName)
	if truthy(direct) && isUsable(direct) {
		return direct, nil
	}
	flat := getProperty(p.Configs, "flat/"+configName)
	if truthy(flat) && isUsable(flat) {
		return flat, nil
	}
	if truthy(direct) || truthy(flat) {
		return nil, typeError(fmt.Sprintf("Plugin config \"%s\" in plugin \"%s\" is an eslintrc config and cannot be used in this context.", configName, namespace))
	}
	return nil, typeError(fmt.Sprintf("Plugin config \"%s\" not found in plugin \"%s\".", configName, namespace))
}

func extendConfigFiles(baseFiles, extensionFiles Value) Value {
	base, _ := baseFiles.(*Array)
	ext, _ := extensionFiles.(*Array)
	if ext == nil || len(ext.Elements) == 0 {
		if base == nil {
			return &Array{Elements: []Value{}}
		}
		return &Array{Elements: append([]Value{}, base.Elements...)}
	}
	if base == nil || len(base.Elements) == 0 {
		return &Array{Elements: append([]Value{}, ext.Elements...)}
	}
	result := &Array{Elements: []Value{}}
	for _, b := range base.Elements {
		for _, x := range ext.Elements {
			entry := &Array{Elements: []Value{}}
			if a, ok := b.(*Array); ok {
				entry.Elements = append(entry.Elements, a.Elements...)
			} else {
				entry.Elements = append(entry.Elements, b)
			}
			if a, ok := x.(*Array); ok {
				entry.Elements = append(entry.Elements, a.Elements...)
			} else {
				entry.Elements = append(entry.Elements, x)
			}
			result.Elements = append(result.Elements, entry)
		}
	}
	return result
}

func concatValues(base Value, extension Value) Value {
	result := &Array{Elements: []Value{}}
	if a, ok := base.(*Array); ok {
		result.Elements = append(result.Elements, a.Elements...)
	}
	if a, ok := extension.(*Array); ok {
		result.Elements = append(result.Elements, a.Elements...)
	} else {
		result.Elements = append(result.Elements, extension)
	}
	return result
}

func extendConfig(base *Object, baseName string, extension *Object, extensionName string) *Object {
	result := extension.Clone()
	if !isGlobalIgnores(extension) {
		if truthy(getProperty(base, "files")) {
			result.Set("files", extendConfigFiles(getProperty(base, "files"), getProperty(extension, "files")))
		}
		if truthy(getProperty(base, "ignores")) {
			extIgnores := getProperty(extension, "ignores")
			if jsvalue.IsNullish(extIgnores) {
				extIgnores = &Array{Elements: []Value{}}
			}
			result.Set("ignores", concatValues(getProperty(base, "ignores"), extIgnores))
		}
	}
	result.Set("name", baseName+" > "+extensionName)
	if basePath := getProperty(base, "basePath"); truthy(basePath) {
		result.Set("basePath", basePath)
	}
	return result
}

func processExtends(e *evaluator, config *Object, names map[*Object]string, at position) ([]*Object, error) {
	extends := getProperty(config, "extends")
	if !truthy(extends) {
		return []*Object{config}, nil
	}
	list, ok := extends.(*Array)
	if !ok {
		return nil, typeError("The `extends` property must be an array.")
	}
	configObject := config.Clone()
	configObject.Delete("extends")

	extensionNames := map[*Object]string{}
	objectExtends := make([]Value, len(list.Elements))
	for i, element := range list.Elements {
		name, ok := element.(string)
		if !ok {
			objectExtends[i] = element
			continue
		}
		pluginConfig, err := findPluginConfig(e, config, name, at)
		if err != nil {
			return nil, err
		}
		if array, ok := pluginConfig.(*Array); ok {
			for j, c := range array.Elements {
				if o, ok := c.(*Object); ok {
					extensionNames[o] = fmt.Sprintf("%s[%d]", name, j)
				}
			}
		} else if o, ok := pluginConfig.(*Object); ok {
			extensionNames[o] = name
		}
		objectExtends[i] = pluginConfig
	}

	var result []*Object
	for _, item := range flatTraverse(objectExtends, "") {
		extension, ok := item.value.(*Object)
		if !ok {
			return nil, e.unsupportedAt(at, "an extends entry that is not a configuration object or a string")
		}
		if extension.Has("basePath") {
			return nil, typeError("'basePath' in `extends` is not allowed.")
		}
		if extension.Has("extends") {
			return nil, typeError("Nested 'extends' is not allowed.")
		}
		extensionName, ok := extensionNames[extension]
		if !ok {
			if name := getProperty(extension, "name"); truthy(name) {
				extensionName = toJSString(name)
			} else {
				extensionName = "ExtendedConfig" + item.indexPath
			}
		}
		result = append(result, extendConfig(configObject, names[config], extension, extensionName))
	}
	if !isGlobalIgnores(configObject) {
		result = append(result, configObject)
	}
	return result, nil
}

func globalIgnores(e *evaluator, args []Value, at position) (Value, error) {
	var patterns Value = Undefined
	if len(args) > 0 {
		patterns = args[0]
	}
	array, ok := patterns.(*Array)
	if !ok {
		return nil, typeError("ignorePatterns must be an array")
	}
	if len(array.Elements) == 0 {
		return nil, typeError("ignorePatterns must contain at least one pattern")
	}
	id := e.globalIgnoreCount
	e.globalIgnoreCount++
	result := NewObject()
	if len(args) > 1 && truthy(args[1]) {
		result.Set("name", args[1])
	} else {
		result.Set("name", fmt.Sprintf("globalIgnores %d", id))
	}
	result.Set("ignores", array)
	return result, nil
}
