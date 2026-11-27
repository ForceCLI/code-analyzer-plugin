package linter

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// DeepMergeArrays merges rule options with default options as ESLint's
// deepMergeArrays does: each element of second is merged into the element
// of first at the same index (objects key by key, other values replaced),
// and the elements of second beyond first are appended.
func DeepMergeArrays(first, second []any) []any {
	if first == nil || second == nil {
		if second != nil {
			return second
		}
		if first != nil {
			return first
		}
		return []any{}
	}
	result := make([]any, 0, max(len(first), len(second)))
	for i, value := range first {
		if i < len(second) {
			result = append(result, deepMergeObjects(value, second[i], true))
		} else {
			result = append(result, value)
		}
	}
	if len(second) > len(first) {
		result = append(result, second[len(first):]...)
	}
	return result
}

func deepMergeObjects(first, second any, secondDefined bool) any {
	if !secondDefined {
		return first
	}
	a, aObject := first.(map[string]any)
	b, bObject := second.(map[string]any)
	if !aObject || !bObject {
		return second
	}
	result := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		result[k] = v
	}
	for k, v := range b {
		if av, ok := a[k]; ok {
			result[k] = deepMergeObjects(av, v, true)
		} else {
			result[k] = v
		}
	}
	return result
}

// toOptionValues converts the values of an inline configuration to the
// form of rule options: objects become map[string]any.
func toOptionValues(values []any) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = toOptionValue(v)
	}
	return result
}

func toOptionValue(v any) any {
	switch x := v.(type) {
	case OrderedObject:
		m := make(map[string]any, len(x))
		for _, e := range x {
			m[e.Key] = toOptionValue(e.Value)
		}
		return m
	case []any:
		return toOptionValues(x)
	}
	return v
}

// containsDifferentProperty reports whether two option values differ, as
// ESLint's containsDifferentProperty of shared/option-utils.js does.
func containsDifferentProperty(input, original any) bool {
	if isPrimitive(input) && isPrimitive(original) && input == original {
		return false
	}
	_, inputList := input.([]any)
	_, originalList := original.([]any)
	if typeOf(input) != typeOf(original) || inputList != originalList {
		return true
	}
	switch a := input.(type) {
	case []any:
		b := original.([]any)
		if len(a) != len(b) {
			return true
		}
		for i := range a {
			if containsDifferentProperty(a[i], b[i]) {
				return true
			}
		}
		return false
	case map[string]any:
		b, ok := original.(map[string]any)
		if !ok || a == nil || b == nil || len(a) != len(b) {
			return true
		}
		for k, v := range a {
			bv, ok := b[k]
			if !ok || containsDifferentProperty(v, bv) {
				return true
			}
		}
		return false
	}
	return true
}

func isPrimitive(v any) bool {
	switch v.(type) {
	case nil, string, float64, int, bool:
		return true
	}
	return false
}

func typeOf(v any) string {
	if v == nil {
		return "object"
	}
	return jsvalue.TypeOf(v)
}
