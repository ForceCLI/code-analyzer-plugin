package ajv

import (
	"math"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// object and array are the mutable forms of the data during validation,
// so that assigned defaults reach every reference to a value, as they do
// in JavaScript.
type object struct {
	keys   []string
	values map[string]any
}

type array struct {
	items []any
}

func (o *object) get(key string) any {
	if v, ok := o.values[key]; ok {
		return v
	}
	return jsvalue.Undefined
}

func (o *object) set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// ownKeys are the keys in JavaScript's order.
func (o *object) ownKeys() []string {
	return jsvalue.OwnKeys(append([]string(nil), o.keys...))
}

// toData converts a value to the mutable form. Objects are
// jsvalue.Object or map[string]any; the keys of a map are taken in sorted
// order.
func toData(v any) any {
	switch x := v.(type) {
	case jsvalue.Object:
		o := &object{values: make(map[string]any, len(x))}
		for _, e := range x {
			o.set(e.Key, toData(e.Value))
		}
		return o
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := &object{values: make(map[string]any, len(x))}
		for _, k := range keys {
			o.set(k, toData(x[k]))
		}
		return o
	case []any:
		a := &array{items: make([]any, len(x))}
		for i, item := range x {
			a.items[i] = toData(item)
		}
		return a
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case int32:
		return float64(x)
	case float32:
		return float64(x)
	}
	return v
}

// fromData converts a value back: objects become jsvalue.Object with their
// keys in JavaScript's order.
func fromData(v any) any {
	switch x := v.(type) {
	case *object:
		result := make(jsvalue.Object, 0, len(x.keys))
		for _, k := range x.ownKeys() {
			result = append(result, jsvalue.Entry{Key: k, Value: fromData(x.values[k])})
		}
		return result
	case *array:
		result := make([]any, len(x.items))
		for i, item := range x.items {
			result[i] = fromData(item)
		}
		return result
	}
	return v
}

// equal is fast-deep-equal 3.1.3, which ajv uses for enum, const and
// uniqueItems.
func equal(a, b any) bool {
	switch x := a.(type) {
	case *array:
		y, ok := b.(*array)
		if !ok || len(x.items) != len(y.items) {
			return false
		}
		for i := range x.items {
			if !equal(x.items[i], y.items[i]) {
				return false
			}
		}
		return true
	case *object:
		y, ok := b.(*object)
		if !ok {
			return false
		}
		if x == y {
			return true
		}
		if len(x.keys) != len(y.keys) {
			return false
		}
		for _, k := range x.keys {
			if _, has := y.values[k]; !has {
				return false
			}
		}
		for _, k := range x.keys {
			if !equal(x.values[k], y.values[k]) {
				return false
			}
		}
		return true
	case jsvalue.RegExp:
		y, ok := b.(jsvalue.RegExp)
		return ok && x.Pattern == y.Pattern && x.Flags == y.Flags
	case float64:
		y, ok := b.(float64)
		if !ok {
			return false
		}
		return x == y || (math.IsNaN(x) && math.IsNaN(y))
	}
	return a == b
}

// Stringify is JSON.stringify of a value of the forms ParseJSON and
// Validate give (and of map[string]any, with sorted keys). It returns
// false for undefined, for which JSON.stringify returns undefined.
func Stringify(v any) (string, bool) {
	var b strings.Builder
	if !stringify(&b, toData(v)) {
		return "", false
	}
	return b.String(), true
}

func stringify(b *strings.Builder, v any) bool {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(jsvalue.NumberToString(x))
		}
	case string:
		quote(b, x)
	case *array:
		b.WriteByte('[')
		for i, item := range x.items {
			if i > 0 {
				b.WriteByte(',')
			}
			if !stringify(b, item) {
				b.WriteString("null")
			}
		}
		b.WriteByte(']')
	case *object:
		b.WriteByte('{')
		first := true
		for _, k := range x.ownKeys() {
			var value strings.Builder
			if !stringify(&value, x.values[k]) {
				continue
			}
			if !first {
				b.WriteByte(',')
			}
			first = false
			quote(b, k)
			b.WriteByte(':')
			b.WriteString(value.String())
		}
		b.WriteByte('}')
	case jsvalue.RegExp:
		b.WriteString("{}")
	case jsvalue.UndefinedType:
		return false
	default:
		b.WriteString("{}")
	}
	return true
}

// quote writes a string as JSON.stringify does: control characters other
// than \b, \t, \n, \f and \r as \u00XX, and lone surrogates as \uDXXX.
func quote(b *strings.Builder, s string) {
	const hex = "0123456789abcdef"
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20:
			b.WriteString(`\u00`)
			b.WriteByte(hex[r>>4])
			b.WriteByte(hex[r&0xF])
		case r == utf8.RuneError && size == 1:
			b.WriteString(`�`)
		case utf16.IsSurrogate(r):
			b.WriteString(`\u`)
			for shift := 12; shift >= 0; shift -= 4 {
				b.WriteByte(hex[(r>>shift)&0xF])
			}
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	b.WriteByte('"')
}
