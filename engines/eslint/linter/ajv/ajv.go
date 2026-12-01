// Package ajv validates values against JSON schemas as ajv 6.15.0 does with
// the options ESLint 9.39.5 compiles rule option schemas with
// (lib/shared/ajv.js): useDefaults true, verbose true, missingRefs
// "ignore", allErrors false, and the draft-04 meta schema with schema
// validation turned off.
//
// It interprets the schema with the control flow of the code that ajv's
// templates (lib/dot/*.jst) generate, so that it reports the same errors
// in the same order and assigns the same defaults:
//
//   - Without allErrors, the first error outside of anyOf, oneOf, not, if
//     and propertyNames ends the validation with that error alone. Inside
//     them ("composite rules") errors accumulate.
//   - A $ref whose target has no $ref of its own is inlined; another target
//     is validated as a function of its own, which is not composite even
//     when the reference is inside a composite rule.
//   - Defaults (the "default" keyword of properties and of items in an
//     items list) are assigned before the keywords of their type group run,
//     only outside composite rules.
//
// The keywords are those that the option schemas of the rules in the
// catalog use (type, enum, const, properties, additionalProperties,
// patternProperties, required, propertyNames, items, additionalItems,
// minItems, maxItems, uniqueItems, minLength, maxLength, pattern, minimum,
// maximum, exclusiveMinimum, exclusiveMaximum, minProperties,
// maxProperties, anyOf, oneOf, allOf, not, if, then, else, $ref with JSON
// pointers into the root schema). Compile reports an error for a schema
// that uses another keyword ajv implements (format, dependencies,
// contains, multipleOf, $data).
package ajv

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// Error is a validation error, as ajv reports it with verbose set.
type Error struct {
	Keyword string
	Message string
	// Params are the error's params in ajv's order.
	Params jsvalue.Object
	// Data is the value that failed, as it is after the validation (ajv
	// keeps a reference to it, and defaults assigned later show in it).
	Data any
	// Schema is the keyword's value (false for additionalProperties and
	// additionalItems).
	Schema any
	// ParentSchema is the schema object that has the keyword.
	ParentSchema any

	data any
}

// Validator is a compiled schema.
type Validator struct {
	root     any
	patterns map[string]*jsregex.RegExp
	refs     map[string]*refTarget
}

type refTarget struct {
	schema any
	inline bool
}

// ParseJSON parses JSON with objects as jsvalue.Object, which keeps the
// order of their keys, arrays as []any and numbers as float64.
func ParseJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("unexpected data after the JSON value")
	}
	return v, nil
}

func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := jsvalue.Object{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, _ := keyTok.(string)
				value, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				obj.Set(key, value)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return obj, nil
		case '[':
			list := []any{}
			for dec.More() {
				value, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, value)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return list, nil
		}
	case json.Number:
		return t.Float64()
	}
	return tok, nil
}

// ruleKeywords are the keywords of ajv's RULES.all: those that make a
// schema non-empty.
var ruleKeywords = map[string]bool{
	"type": true, "$comment": true,
	"maximum": true, "exclusiveMaximum": true, "minimum": true, "exclusiveMinimum": true, "multipleOf": true, "format": true,
	"maxLength": true, "minLength": true, "pattern": true,
	"maxItems": true, "minItems": true, "items": true, "contains": true, "uniqueItems": true,
	"maxProperties": true, "minProperties": true, "required": true, "dependencies": true, "propertyNames": true,
	"properties": true, "additionalProperties": true, "patternProperties": true,
	"$ref": true, "const": true, "enum": true, "not": true, "anyOf": true, "oneOf": true, "allOf": true, "if": true,
}

var unsupportedKeywords = []string{"format", "multipleOf"}

// Compile compiles a schema parsed by ParseJSON (or built of the same
// types).
func Compile(schema any) (*Validator, error) {
	v := &Validator{root: schema, patterns: map[string]*jsregex.RegExp{}, refs: map[string]*refTarget{}}
	if err := v.check(schema, map[string]bool{}); err != nil {
		return nil, err
	}
	return v, nil
}

func get(s any, key string) (any, bool) {
	o, ok := s.(jsvalue.Object)
	if !ok {
		return nil, false
	}
	return o.Get(key)
}

// check walks the subschemas that validation can reach, compiles their
// patterns and resolves their references, with the compile time errors
// of ajv's templates.
func (v *Validator) check(s any, visitedRefs map[string]bool) error {
	switch s.(type) {
	case bool:
		return nil
	case jsvalue.Object:
	default:
		return fmt.Errorf("schema should be object or boolean")
	}
	obj := s.(jsvalue.Object)
	for _, k := range unsupportedKeywords {
		if _, ok := obj.Get(k); ok {
			return fmt.Errorf("keyword %q is not supported", k)
		}
	}
	for _, e := range obj {
		if m, ok := e.Value.(jsvalue.Object); ok {
			if _, isData := m.Get("$data"); isData && ruleKeywords[e.Key] {
				return fmt.Errorf("$data references are not supported")
			}
		}
	}
	if ref, ok := obj.Get("$ref"); ok {
		r, isString := ref.(string)
		if !isString {
			return fmt.Errorf("$ref should be a string")
		}
		if _, done := v.refs[r]; !done && !visitedRefs[r] {
			visitedRefs[r] = true
			target, found := v.resolve(r)
			if found {
				v.refs[r] = &refTarget{schema: target, inline: !hasRef(target)}
				if err := v.check(target, visitedRefs); err != nil {
					return err
				}
			} else {
				v.refs[r] = nil
			}
		}
		if !hasRulesExcept(s, "$ref") {
			return nil
		}
		// ajv ignores the other keywords of a schema with $ref.
		return nil
	}
	for _, k := range []string{"maxItems", "minItems", "maxLength", "minLength", "maxProperties", "minProperties"} {
		if x, ok := obj.Get(k); ok {
			if _, isNumber := x.(float64); !isNumber {
				return fmt.Errorf("%s must be number", k)
			}
		}
	}
	for _, pair := range [][2]string{{"maximum", "exclusiveMaximum"}, {"minimum", "exclusiveMinimum"}} {
		if x, ok := obj.Get(pair[0]); ok {
			if _, isNumber := x.(float64); !isNumber {
				return fmt.Errorf("%s must be number", pair[0])
			}
		}
		if x, ok := obj.Get(pair[1]); ok {
			switch x.(type) {
			case float64, bool:
			default:
				return fmt.Errorf("%s must be number or boolean", pair[1])
			}
		}
	}
	if p, ok := obj.Get("pattern"); ok {
		if err := v.compilePattern(p); err != nil {
			return err
		}
	}
	if pp, ok := obj.Get("patternProperties"); ok {
		if o, isObject := pp.(jsvalue.Object); isObject {
			for _, e := range o {
				if e.Key == "__proto__" {
					continue
				}
				if err := v.compilePattern(e.Key); err != nil {
					return err
				}
				if err := v.check(e.Value, visitedRefs); err != nil {
					return err
				}
			}
		}
	}
	if props, ok := obj.Get("properties"); ok {
		if o, isObject := props.(jsvalue.Object); isObject {
			for _, e := range o {
				if err := v.check(e.Value, visitedRefs); err != nil {
					return err
				}
			}
		}
	}
	if deps, ok := obj.Get("dependencies"); ok {
		if o, isObject := deps.(jsvalue.Object); isObject {
			for _, e := range o {
				if _, isList := e.Value.([]any); isList || e.Key == "__proto__" {
					continue
				}
				if err := v.check(e.Value, visitedRefs); err != nil {
					return err
				}
			}
		}
	}
	for _, k := range []string{"additionalProperties", "additionalItems", "not", "if", "then", "else", "propertyNames", "contains"} {
		if x, ok := obj.Get(k); ok {
			if _, isObject := x.(jsvalue.Object); isObject {
				if err := v.check(x, visitedRefs); err != nil {
					return err
				}
			}
		}
	}
	if items, ok := obj.Get("items"); ok {
		switch x := items.(type) {
		case []any:
			for _, item := range x {
				if err := v.check(item, visitedRefs); err != nil {
					return err
				}
			}
		default:
			if err := v.check(x, visitedRefs); err != nil {
				return err
			}
		}
	}
	for _, k := range []string{"anyOf", "oneOf", "allOf"} {
		if x, ok := obj.Get(k); ok {
			list, isList := x.([]any)
			if !isList {
				return fmt.Errorf("%s should be an array", k)
			}
			for _, item := range list {
				if err := v.check(item, visitedRefs); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (v *Validator) compilePattern(p any) error {
	pattern, ok := p.(string)
	if !ok {
		return fmt.Errorf("pattern should be a string")
	}
	if _, done := v.patterns[pattern]; done {
		return nil
	}
	re, err := jsregex.New(pattern, "")
	if err != nil {
		return err
	}
	v.patterns[pattern] = re
	return nil
}

// resolve resolves a reference within the root schema: "#" and JSON
// pointers ("#/items/0/$defs/name").
func (v *Validator) resolve(ref string) (any, bool) {
	if ref == "#" || ref == "#/" {
		return v.root, true
	}
	if !strings.HasPrefix(ref, "#/") {
		return nil, false
	}
	s := v.root
	for _, part := range strings.Split(ref[2:], "/") {
		if part == "" {
			continue
		}
		part = unescapeFragment(part)
		switch x := s.(type) {
		case jsvalue.Object:
			next, ok := x.Get(part)
			if !ok {
				return nil, false
			}
			s = next
		case []any:
			i, ok := arrayIndex(part)
			if !ok || i >= len(x) {
				return nil, false
			}
			s = x[i]
		default:
			return nil, false
		}
	}
	return s, true
}

func arrayIndex(s string) (int, bool) {
	n := 0
	if s == "" {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// unescapeFragment decodes a JSON pointer part of a URI fragment.
func unescapeFragment(s string) string {
	if strings.Contains(s, "%") {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '%' && i+2 < len(s) {
				var c byte
				if _, err := fmt.Sscanf(s[i+1:i+3], "%02x", &c); err == nil {
					b.WriteByte(c)
					i += 2
					continue
				}
			}
			b.WriteByte(s[i])
		}
		s = b.String()
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "~1", "/"), "~0", "~")
}

// hasRef reports whether a schema contains a $ref key at any depth
// (resolve.js checkNoRef).
func hasRef(s any) bool {
	switch x := s.(type) {
	case jsvalue.Object:
		for _, e := range x {
			if e.Key == "$ref" {
				return true
			}
			if hasRef(e.Value) {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if hasRef(item) {
				return true
			}
		}
	}
	return false
}

// hasRules is ajv's schemaHasRules with RULES.all: whether a schema is
// not empty.
func hasRules(s any) bool {
	switch x := s.(type) {
	case bool:
		return !x
	case jsvalue.Object:
		for _, e := range x {
			if ruleKeywords[e.Key] {
				return true
			}
		}
	}
	return false
}

func hasRulesExcept(s any, except string) bool {
	switch x := s.(type) {
	case bool:
		return !x && except != "not"
	case jsvalue.Object:
		for _, e := range x {
			if e.Key != except && ruleKeywords[e.Key] {
				return true
			}
		}
	}
	return false
}

func isNumber(v any) bool {
	_, ok := v.(float64)
	return ok
}

// checkDataType is ajv's checkDataType for one type name.
func checkDataType(t string, data any) bool {
	switch t {
	case "null":
		return data == nil
	case "array":
		_, ok := data.(*array)
		return ok
	case "object":
		return isObject(data)
	case "integer":
		f, ok := data.(float64)
		if !ok || math.IsNaN(f) {
			return false
		}
		m := math.Mod(f, 1)
		return m == 0 || math.IsNaN(m)
	case "number":
		return isNumber(data)
	case "string":
		_, ok := data.(string)
		return ok
	case "boolean":
		_, ok := data.(bool)
		return ok
	}
	return typeOf(data) == t
}

func isObject(data any) bool {
	switch data.(type) {
	case *object, jsvalue.RegExp:
		return true
	}
	return false
}

func typeOf(data any) string {
	switch data.(type) {
	case nil, *object, *array, jsvalue.RegExp:
		return "object"
	case jsvalue.UndefinedType:
		return "undefined"
	case float64:
		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	}
	return "object"
}
