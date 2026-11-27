package js

import (
	"math"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// jsTruthy converts an option value as JavaScript's Boolean() does.
func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

// optionProperty returns a property of an option object, or undefined.
func optionProperty(m map[string]any, key string) any {
	if v, ok := m[key]; ok {
		return v
	}
	return jsvalue.Undefined
}

// maximumOption reads the threshold of the max-* and complexity rules: a
// number, or an object with "maximum" or "max" (maximum || max).
func maximumOption(option any, def any) any {
	switch o := option.(type) {
	case map[string]any:
		_, hasMaximum := o["maximum"]
		_, hasMax := o["max"]
		if hasMaximum || hasMax {
			if v := optionProperty(o, "maximum"); jsTruthy(v) {
				return v
			}
			return optionProperty(o, "max")
		}
	case float64:
		return o
	}
	return def
}

// utf16Slice returns s[start:end] with start and end in UTF-16 code units,
// as String.prototype.slice does; end < 0 means the end of s.
func utf16Slice(s string, start, end int) string {
	units := utf16.Encode([]rune(s))
	if end < 0 || end > len(units) {
		end = len(units)
	}
	if start > end {
		return ""
	}
	return string(utf16.Decode(units[start:end]))
}
