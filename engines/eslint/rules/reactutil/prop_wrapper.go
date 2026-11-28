package reactutil

import (
	"reflect"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// PropWrapperFunctions returns settings.propWrapperFunctions without
// duplicates (a Set in upstream: strings by value, objects by identity).
func PropWrapperFunctions(ctx *linter.RuleContext) []any {
	list, _ := ctx.Settings["propWrapperFunctions"].([]any)
	var out []any
	for _, item := range list {
		duplicate := false
		for _, seen := range out {
			if s, ok := item.(string); ok && seen == s {
				duplicate = true
			}
			if reflect.ValueOf(item).Kind() == reflect.Map && reflect.ValueOf(seen).Kind() == reflect.Map &&
				reflect.ValueOf(item).Pointer() == reflect.ValueOf(seen).Pointer() {
				duplicate = true
			}
		}
		if !duplicate {
			out = append(out, item)
		}
	}
	return out
}

// field returns a property of a prop wrapper setting entry, or undefined.
func field(entry any, name string) any {
	if m, ok := entry.(map[string]any); ok {
		if v, ok := m[name]; ok {
			return v
		}
	}
	return jsvalue.Undefined
}

func searchPropWrapperFunctions(name string, functions []any) bool {
	split := strings.Split(name, ".")
	for _, f := range functions {
		if len(split) == 2 && field(f, "object") == any(split[0]) && field(f, "property") == any(split[1]) {
			return true
		}
		if s, ok := f.(string); ok && s == name {
			return true
		}
		if p, ok := field(f, "property").(string); ok && p == name {
			return true
		}
	}
	return false
}

// IsPropWrapperFunction reports whether name is one of the prop wrapper
// functions of the settings.
func IsPropWrapperFunction(ctx *linter.RuleContext, name string) bool {
	return searchPropWrapperFunctions(name, PropWrapperFunctions(ctx))
}

// ExactPropWrapperFunctions returns the prop wrapper functions with
// exact: true.
func ExactPropWrapperFunctions(ctx *linter.RuleContext) []any {
	var out []any
	for _, f := range PropWrapperFunctions(ctx) {
		if field(f, "exact") == true {
			out = append(out, f)
		}
	}
	return out
}

// IsExactPropWrapperFunction reports whether name is one of the exact
// prop wrapper functions.
func IsExactPropWrapperFunction(ctx *linter.RuleContext, name string) bool {
	return searchPropWrapperFunctions(name, ExactPropWrapperFunctions(ctx))
}

// FormatPropWrapperFunctions formats prop wrapper functions for a message:
// 'object.property', 'property' or the string, comma separated.
func FormatPropWrapperFunctions(functions []any) string {
	parts := make([]string, len(functions))
	for i, f := range functions {
		object, property := field(f, "object"), field(f, "property")
		switch {
		case truthy(object) && truthy(property):
			parts[i] = "'" + jsvalue.ToString(object) + "." + jsvalue.ToString(property) + "'"
		case truthy(property):
			parts[i] = "'" + jsvalue.ToString(property) + "'"
		default:
			if _, ok := f.(map[string]any); ok {
				parts[i] = "'[object Object]'"
			} else {
				parts[i] = "'" + jsvalue.ToString(f) + "'"
			}
		}
	}
	return strings.Join(parts, ", ")
}
