package engineapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ConfigObject is a map whose keys keep the order they were added in, the
// order a JavaScript object keeps its string keys in.  Configuration
// values, insights and other free-form data are ConfigObjects.
//
// A value is one of nil, string, float64, bool, []any or *ConfigObject.
// Numbers are float64 as in JavaScript; other Go numeric types are accepted
// by Set and written as numbers.
type ConfigObject struct {
	keys   []string
	values map[string]any
}

// ConfigValue is a value held in a ConfigObject.
type ConfigValue = any

// NewConfigObject returns an empty object.
func NewConfigObject() *ConfigObject {
	return &ConfigObject{values: map[string]any{}}
}

// ObjectOf builds an object from alternating keys and values.
func ObjectOf(keysAndValues ...any) *ConfigObject {
	object := NewConfigObject()
	for i := 0; i+1 < len(keysAndValues); i += 2 {
		object.Set(keysAndValues[i].(string), keysAndValues[i+1])
	}
	return object
}

// Keys returns the keys in insertion order.
func (o *ConfigObject) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

// Len returns the number of keys.
func (o *ConfigObject) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Get returns the value stored at key and whether the key is present.
func (o *ConfigObject) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	value, ok := o.values[key]
	return value, ok
}

// Has reports whether key is present.
func (o *ConfigObject) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Set stores value at key.  A new key goes after the existing keys; an
// existing key keeps its position.  As in a JavaScript object, keys that
// are array indexes ("0", "1", ... up to 4294967294) come before all other
// keys, in numeric order.
func (o *ConfigObject) Set(key string, value any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	if _, ok := o.values[key]; !ok {
		if index, ok := arrayIndex(key); ok {
			position := 0
			for position < len(o.keys) {
				existing, isIndex := arrayIndex(o.keys[position])
				if !isIndex || existing > index {
					break
				}
				position++
			}
			o.keys = append(o.keys, "")
			copy(o.keys[position+1:], o.keys[position:])
			o.keys[position] = key
		} else {
			o.keys = append(o.keys, key)
		}
	}
	o.values[key] = value
}

// arrayIndex reports whether key is a canonical array index, a key that
// JavaScript orders before the other keys of an object.
func arrayIndex(key string) (uint64, bool) {
	if key == "" || len(key) > 10 || (key[0] == '0' && len(key) > 1) {
		return 0, false
	}
	var n uint64
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	if n > 4294967294 {
		return 0, false
	}
	return n, true
}

// Delete removes key.
func (o *ConfigObject) Delete(key string) {
	if o == nil {
		return
	}
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

// Clone returns a deep copy.
func (o *ConfigObject) Clone() *ConfigObject {
	if o == nil {
		return nil
	}
	clone := NewConfigObject()
	for _, key := range o.keys {
		clone.Set(key, CloneValue(o.values[key]))
	}
	return clone
}

// CloneValue returns a deep copy of a configuration value.
func CloneValue(value any) any {
	switch v := value.(type) {
	case *ConfigObject:
		return v.Clone()
	case []any:
		clone := make([]any, len(v))
		for i, element := range v {
			clone[i] = CloneValue(element)
		}
		return clone
	}
	return value
}

// MarshalJSON writes the object with its keys in insertion order and
// without escaping HTML characters, as JSON.stringify does.
func (o *ConfigObject) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			buffer.WriteByte(',')
		}
		encodedKey, err := MarshalJSONNoEscape(key)
		if err != nil {
			return nil, err
		}
		buffer.Write(encodedKey)
		buffer.WriteByte(':')
		encodedValue, err := MarshalJSONNoEscape(o.values[key])
		if err != nil {
			return nil, err
		}
		buffer.Write(encodedValue)
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

// UnmarshalJSON reads an object, keeping the order of its keys.
func (o *ConfigObject) UnmarshalJSON(data []byte) error {
	value, err := ParseJSON(data)
	if err != nil {
		return err
	}
	object, ok := value.(*ConfigObject)
	if !ok {
		return fmt.Errorf("expected a JSON object")
	}
	*o = *object
	return nil
}

// MarshalJSONNoEscape encodes value as JSON.stringify does: no HTML
// escaping, U+2028 and U+2029 written as they are, numbers formatted as in
// JavaScript, and ConfigObject keys in their order.  Values other than
// configuration values are encoded with encoding/json without HTML
// escaping.
func MarshalJSONNoEscape(value any) ([]byte, error) {
	return appendJSON(nil, value)
}

func appendJSON(buffer []byte, value any) ([]byte, error) {
	switch v := value.(type) {
	case nil:
		return append(buffer, "null"...), nil
	case string:
		return AppendJSONString(buffer, v), nil
	case bool:
		if v {
			return append(buffer, "true"...), nil
		}
		return append(buffer, "false"...), nil
	case float64:
		return append(buffer, JSONNumber(v)...), nil
	case float32:
		return append(buffer, JSONNumber(float64(v))...), nil
	case int:
		return append(buffer, JSONNumber(float64(v))...), nil
	case int64:
		return append(buffer, JSONNumber(float64(v))...), nil
	case []any:
		buffer = append(buffer, '[')
		for i, element := range v {
			if i > 0 {
				buffer = append(buffer, ',')
			}
			var err error
			if buffer, err = appendJSON(buffer, element); err != nil {
				return nil, err
			}
		}
		return append(buffer, ']'), nil
	case []string:
		buffer = append(buffer, '[')
		for i, element := range v {
			if i > 0 {
				buffer = append(buffer, ',')
			}
			buffer = AppendJSONString(buffer, element)
		}
		return append(buffer, ']'), nil
	case *ConfigObject:
		encoded, err := v.MarshalJSON()
		if err != nil {
			return nil, err
		}
		return append(buffer, encoded...), nil
	}
	encoded, err := marshalWithEncoder(value)
	if err != nil {
		return nil, err
	}
	return append(buffer, encoded...), nil
}

const hexDigits = "0123456789abcdef"

// AppendJSONString appends s as a JSON string literal, escaped as
// JSON.stringify escapes it: quotation mark, backslash and control
// characters only.
func AppendJSONString(buffer []byte, s string) []byte {
	buffer = append(buffer, '"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if c >= 0x20 && c != '"' && c != '\\' {
				i++
				continue
			}
			buffer = append(buffer, s[start:i]...)
			switch c {
			case '"':
				buffer = append(buffer, '\\', '"')
			case '\\':
				buffer = append(buffer, '\\', '\\')
			case '\b':
				buffer = append(buffer, '\\', 'b')
			case '\f':
				buffer = append(buffer, '\\', 'f')
			case '\n':
				buffer = append(buffer, '\\', 'n')
			case '\r':
				buffer = append(buffer, '\\', 'r')
			case '\t':
				buffer = append(buffer, '\\', 't')
			default:
				buffer = append(buffer, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xF])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			buffer = append(buffer, s[start:i]...)
			buffer = append(buffer, "\ufffd"...)
			i++
			start = i
			continue
		}
		i += size
	}
	buffer = append(buffer, s[start:]...)
	return append(buffer, '"')
}

func marshalWithEncoder(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buffer.Bytes(), "\n"), nil
}

// ParseJSON decodes JSON into configuration values, with objects as
// ConfigObjects in the order of their keys and numbers as float64.
func ParseJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := parseJSONValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after the JSON value")
	}
	return value, nil
}

func parseJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		switch t {
		case '{':
			object := NewConfigObject()
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				value, err := parseJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				object.Set(keyToken.(string), value)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, err
			}
			return object, nil
		case '[':
			array := []any{}
			for decoder.More() {
				value, err := parseJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				array = append(array, value)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, err
			}
			return array, nil
		}
		return nil, fmt.Errorf("unexpected delimiter %v", t)
	case json.Number:
		return t.Float64()
	}
	return token, nil
}

// ParseYAML decodes a YAML document into configuration values as js-yaml
// does: mappings become ConfigObjects in document order, numbers become
// float64.  An empty document is nil.
func ParseYAML(data []byte) (any, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	if document.Kind == 0 || len(document.Content) == 0 {
		return nil, nil
	}
	return fromYAMLNode(document.Content[0])
}

func fromYAMLNode(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) == 0 {
			return nil, nil
		}
		return fromYAMLNode(node.Content[0])
	case yaml.AliasNode:
		return fromYAMLNode(node.Alias)
	case yaml.MappingNode:
		object := NewConfigObject()
		explicitKeys := map[string]bool{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode, valueNode := node.Content[i], node.Content[i+1]
			if keyNode.Tag != "!!merge" {
				// js-yaml rejects a key that appears twice in a mapping.
				if explicitKeys[keyNode.Value] {
					return nil, fmt.Errorf("duplicated mapping key (%d:%d)", keyNode.Line, keyNode.Column)
				}
				explicitKeys[keyNode.Value] = true
			}
			if keyNode.Tag == "!!merge" {
				merged, err := fromYAMLNode(valueNode)
				if err != nil {
					return nil, err
				}
				if source, ok := merged.(*ConfigObject); ok {
					for _, key := range source.Keys() {
						if !object.Has(key) {
							v, _ := source.Get(key)
							object.Set(key, v)
						}
					}
				}
				continue
			}
			value, err := fromYAMLNode(valueNode)
			if err != nil {
				return nil, err
			}
			object.Set(keyNode.Value, value)
		}
		return object, nil
	case yaml.SequenceNode:
		array := []any{}
		for _, element := range node.Content {
			value, err := fromYAMLNode(element)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		return array, nil
	case yaml.ScalarNode:
		switch node.ShortTag() {
		case "!!null":
			return nil, nil
		case "!!bool":
			var b bool
			if err := node.Decode(&b); err != nil {
				return nil, err
			}
			return b, nil
		case "!!int":
			var i int64
			if err := node.Decode(&i); err == nil {
				return float64(i), nil
			}
			var f float64
			if err := node.Decode(&f); err != nil {
				return nil, err
			}
			return f, nil
		case "!!float":
			var f float64
			if err := node.Decode(&f); err != nil {
				return nil, err
			}
			return f, nil
		}
		return node.Value, nil
	}
	return nil, fmt.Errorf("unsupported YAML node at line %d", node.Line)
}

// JSONNumber formats a number the way JavaScript's JSON.stringify and
// String() do.
func JSONNumber(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "null"
	}
	if f == 0 {
		return "0"
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	abs := math.Abs(f)
	if abs >= 1e-6 && abs < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	// Go writes 1e-07 and 1e+21; JavaScript writes 1e-7 and 1e+21.
	mantissa, exponent, _ := strings.Cut(s, "e")
	sign := exponent[0]
	digits := strings.TrimLeft(exponent[1:], "0")
	if digits == "" {
		digits = "0"
	}
	return mantissa + "e" + string(sign) + digits
}

// JSString converts a value to a string as JavaScript's String() does for
// the types configuration values can have.
func JSString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return JSONNumber(v)
	case float32:
		return JSONNumber(float64(v))
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case []any:
		parts := make([]string, len(v))
		for i, element := range v {
			if element == nil {
				continue
			}
			parts[i] = JSString(element)
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(v, ",")
	case *ConfigObject:
		return "[object Object]"
	case fmt.Stringer:
		return v.String()
	}
	return fmt.Sprint(value)
}

// DataType returns the name of a value's type as code analyzer reports it
// in validation messages: null, array, or the result of typeof.
func DataType(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case []any, []string:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64, float32, int, int64:
		return "number"
	case *ConfigObject:
		return "object"
	}
	return "object"
}

// ToFloat returns a numeric value as a float64.
func ToFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}
	return 0, false
}
