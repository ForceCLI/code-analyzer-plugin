package reactcompiler

// This file replaces zod 4.4.3 (the version in code analyzer's
// node_modules that the bundled compiler requires as zod/v4) and
// zod-validation-error 4.0.2 for the schemas that parse the compiler's
// options. It implements the schema kinds those schemas use (boolean,
// string, enum, literal, nullable, default, array, map, any, object with a
// refinement, union), zod's English messages for the issues they raise,
// ZodError's message (the issues as indented JSON) and
// zod-validation-error's fromZodError message.

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// zodIssue is an issue of a failed parse. Path elements are strings
// (object keys) or ints (array indices), relative to the schema that
// returned the issue.
type zodIssue struct {
	code     string
	expected string
	values   []string
	path     []any
	message  string
	errors   [][]*zodIssue
	// cont is zod's "continue": the issue of a refinement, which does not
	// stop the refinements of enclosing schemas.
	cont bool
}

// ZodError is the error of a failed parse: its issues.
type ZodError struct {
	issues []*zodIssue
}

// Error is ZodError's message (and toString()): the issues as
// JSON.stringify(issues, null, 2).
func (e *ZodError) Error() string {
	var b strings.Builder
	writeIssuesJSON(&b, e.issues, 0)
	return b.String()
}

// FromZodError is the message of zod-validation-error's fromZodError with
// its default options.
func FromZodError(e *ZodError) string {
	issues := e.issues
	if len(issues) > 99 {
		issues = issues[:99]
	}
	if len(issues) == 0 {
		return e.Error()
	}
	parts := make([]string, len(issues))
	for i, iss := range issues {
		parts[i] = mapZodIssue(iss, iss.path)
	}
	return "Validation error: " + strings.Join(parts, "; ")
}

func mapZodIssue(iss *zodIssue, path []any) string {
	if iss.code == "invalid_union" && len(iss.errors) > 0 {
		var messages []string
		seen := map[string]bool{}
		for _, issues := range iss.errors {
			parts := make([]string, len(issues))
			for i, sub := range issues {
				parts[i] = mapZodIssue(sub, append(append([]any(nil), path...), sub.path...))
			}
			m := strings.Join(parts, "; ")
			if !seen[m] {
				seen[m] = true
				messages = append(messages, m)
			}
		}
		return strings.Join(messages, " or ")
	}
	s := titleCase(iss.message)
	if len(path) > 0 {
		if n, ok := path[0].(int); ok && len(path) == 1 {
			return s + " at index " + strconv.Itoa(n)
		}
		s += ` at "` + joinZodPath(path) + `"`
	}
	return s
}

// titleCase upper-cases the first UTF-16 code unit of s.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	u := utf16.Encode([]rune(s))
	first := string(utf16.Decode(u[:1]))
	return jsToUpperCase(first) + string(utf16.Decode(u[1:]))
}

// jsToUpperCase upper-cases a string of one UTF-16 code unit. The
// messages the compiler's schemas produce start with an ASCII letter.
func jsToUpperCase(s string) string {
	return strings.ToUpper(s)
}

// joinZodPath is zod-validation-error's joinPath.
func joinZodPath(path []any) string {
	if len(path) == 1 {
		s := pathKeyString(path[0])
		if s == "" {
			return `""`
		}
		return s
	}
	acc := ""
	for _, key := range path {
		if n, ok := key.(int); ok {
			acc += "[" + strconv.Itoa(n) + "]"
			continue
		}
		k := pathKeyString(key)
		if strings.Contains(k, `"`) {
			acc += `["` + strings.ReplaceAll(k, `"`, `\"`) + `"]`
			continue
		}
		if !containsIdentifierStart(k) {
			acc += `["` + k + `"]`
			continue
		}
		if acc != "" {
			acc += "."
		}
		acc += k
	}
	return acc
}

func pathKeyString(key any) string {
	switch k := key.(type) {
	case int:
		return strconv.Itoa(k)
	case string:
		return k
	}
	return ""
}

// containsIdentifierStart is zod-validation-error's
// /[$_\p{ID_Start}][$‌‍\p{ID_Continue}]*/u.test(key), which has
// no anchors and so tests whether key contains $, _ or an ID_Start
// character.
func containsIdentifierStart(key string) bool {
	for _, r := range key {
		if r == '$' || r == '_' || isIDStart(r) {
			return true
		}
	}
	return false
}

func isIDStart(r rune) bool {
	if unicode.Is(unicode.Pattern_Syntax, r) || unicode.Is(unicode.Pattern_White_Space, r) {
		return false
	}
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Other_ID_Start, r)
}

// writeIssuesJSON writes issues as JSON.stringify with an indentation of
// two spaces; each issue's keys are in the order in which zod creates
// them.
func writeIssuesJSON(b *strings.Builder, issues []*zodIssue, depth int) {
	if len(issues) == 0 {
		b.WriteString("[]")
		return
	}
	b.WriteString("[")
	for i, iss := range issues {
		if i > 0 {
			b.WriteString(",")
		}
		newline(b, depth+1)
		writeIssueJSON(b, iss, depth+1)
	}
	newline(b, depth)
	b.WriteString("]")
}

func writeIssueJSON(b *strings.Builder, iss *zodIssue, depth int) {
	b.WriteString("{")
	first := true
	field := func(name string) {
		if !first {
			b.WriteString(",")
		}
		first = false
		newline(b, depth+1)
		b.WriteString(jsonString(name))
		b.WriteString(": ")
	}
	if iss.code == "invalid_type" {
		field("expected")
		b.WriteString(jsonString(iss.expected))
	}
	field("code")
	b.WriteString(jsonString(iss.code))
	switch iss.code {
	case "invalid_value":
		field("values")
		writeStringsJSON(b, iss.values, depth+1)
	case "invalid_union":
		field("errors")
		if len(iss.errors) == 0 {
			b.WriteString("[]")
		} else {
			b.WriteString("[")
			for i, issues := range iss.errors {
				if i > 0 {
					b.WriteString(",")
				}
				newline(b, depth+2)
				writeIssuesJSON(b, issues, depth+2)
			}
			newline(b, depth+1)
			b.WriteString("]")
		}
	}
	field("path")
	if len(iss.path) == 0 {
		b.WriteString("[]")
	} else {
		b.WriteString("[")
		for i, p := range iss.path {
			if i > 0 {
				b.WriteString(",")
			}
			newline(b, depth+2)
			switch p := p.(type) {
			case int:
				b.WriteString(strconv.Itoa(p))
			case string:
				b.WriteString(jsonString(p))
			}
		}
		newline(b, depth+1)
		b.WriteString("]")
	}
	field("message")
	b.WriteString(jsonString(iss.message))
	newline(b, depth)
	b.WriteString("}")
}

func writeStringsJSON(b *strings.Builder, values []string, depth int) {
	if len(values) == 0 {
		b.WriteString("[]")
		return
	}
	b.WriteString("[")
	for i, v := range values {
		if i > 0 {
			b.WriteString(",")
		}
		newline(b, depth+1)
		b.WriteString(jsonString(v))
	}
	newline(b, depth)
	b.WriteString("]")
}

func newline(b *strings.Builder, depth int) {
	b.WriteString("\n")
	b.WriteString(strings.Repeat("  ", depth))
}

// jsonString quotes s as JSON.stringify does.
func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				b.WriteString(strconv.FormatInt(int64(r)>>4, 16))
				b.WriteString(strconv.FormatInt(int64(r)&0xf, 16))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// zodParsedType is zod's util.parsedType for the values that options hold.
func zodParsedType(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case jsvalue.UndefinedType:
		return "undefined"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if math.IsNaN(x) {
			return "nan"
		}
		return "number"
	case int, int64, int32, float32:
		return "number"
	case []any:
		return "array"
	case jsvalue.Object, map[string]any, *mergedObject:
		return "object"
	}
	if jsvalue.TypeOf(v) == "function" {
		return "function"
	}
	return "object"
}

func invalidType(expected string, input any) *zodIssue {
	received := zodParsedType(input)
	if received == "nan" {
		received = "NaN"
	}
	return &zodIssue{
		code:     "invalid_type",
		expected: expected,
		message:  "Invalid input: expected " + expected + ", received " + received,
	}
}

func invalidValue(values []string) *zodIssue {
	var message string
	if len(values) == 1 {
		message = "Invalid input: expected " + jsonQuoteForMessage(values[0])
	} else {
		quoted := make([]string, len(values))
		for i, v := range values {
			quoted[i] = jsonQuoteForMessage(v)
		}
		message = "Invalid option: expected one of " + strings.Join(quoted, "|")
	}
	return &zodIssue{code: "invalid_value", values: values, message: message}
}

// jsonQuoteForMessage is zod's stringifyPrimitive of a string: the string
// between double quotes, without escaping.
func jsonQuoteForMessage(s string) string {
	return `"` + s + `"`
}

func aborted(issues []*zodIssue) bool {
	for _, iss := range issues {
		if !iss.cont {
			return true
		}
	}
	return false
}

func prefixIssues(key any, issues []*zodIssue) []*zodIssue {
	for _, iss := range issues {
		iss.path = append([]any{key}, iss.path...)
	}
	return issues
}

// zodSchema parses an input: the output value, or the issues.
type zodSchema interface {
	parse(input any) (any, []*zodIssue)
}

type zBoolean struct{}

func (zBoolean) parse(input any) (any, []*zodIssue) {
	if _, ok := input.(bool); ok {
		return input, nil
	}
	return input, []*zodIssue{invalidType("boolean", input)}
}

type zString struct{}

func (zString) parse(input any) (any, []*zodIssue) {
	if _, ok := input.(string); ok {
		return input, nil
	}
	return input, []*zodIssue{invalidType("string", input)}
}

// zEnum is z.enum and, with one value, z.literal of a string.
type zEnum struct{ values []string }

func (s zEnum) parse(input any) (any, []*zodIssue) {
	if str, ok := input.(string); ok {
		for _, v := range s.values {
			if v == str {
				return input, nil
			}
		}
	}
	return input, []*zodIssue{invalidValue(s.values)}
}

type zNullable struct{ inner zodSchema }

func (s zNullable) parse(input any) (any, []*zodIssue) {
	if input == nil {
		return nil, nil
	}
	return s.inner.parse(input)
}

type zDefault struct {
	inner zodSchema
	value func() any
}

func (s zDefault) parse(input any) (any, []*zodIssue) {
	if input == jsvalue.Undefined {
		return s.value(), nil
	}
	return s.inner.parse(input)
}

type zArray struct{ element zodSchema }

func (s zArray) parse(input any) (any, []*zodIssue) {
	items, ok := input.([]any)
	if !ok {
		return input, []*zodIssue{invalidType("array", input)}
	}
	out := make([]any, len(items))
	var issues []*zodIssue
	for i, item := range items {
		v, iss := s.element.parse(item)
		out[i] = v
		issues = append(issues, prefixIssues(i, iss)...)
	}
	return out, issues
}

// zMap is z.map. Options read from rule options cannot hold a Map, so
// every value but a []CustomHook (a Go caller's map of hooks) fails.
type zMap struct{}

func (zMap) parse(input any) (any, []*zodIssue) {
	if hooks, ok := input.([]CustomHook); ok {
		return hooks, nil
	}
	return input, []*zodIssue{invalidType("map", input)}
}

type zAny struct{}

func (zAny) parse(input any) (any, []*zodIssue) { return input, nil }

type zField struct {
	name   string
	schema zodSchema
}

type zObject struct {
	fields []zField
	// refine, when set, runs on the output when no aborting issue was
	// found and adds a custom issue with refineMessage when it is false.
	refine        func(out jsvalue.Object) bool
	refineMessage string
}

func (s zObject) parse(input any) (any, []*zodIssue) {
	if !isZodObject(input) {
		return input, []*zodIssue{invalidType("object", input)}
	}
	out := make(jsvalue.Object, 0, len(s.fields))
	var issues []*zodIssue
	for _, f := range s.fields {
		v, iss := f.schema.parse(getProperty(input, f.name))
		issues = append(issues, prefixIssues(f.name, iss)...)
		if v != jsvalue.Undefined {
			out = append(out, jsvalue.Entry{Key: f.name, Value: v})
		}
	}
	if s.refine != nil && !aborted(issues) && !s.refine(out) {
		issues = append(issues, &zodIssue{code: "custom", message: s.refineMessage, cont: true})
	}
	return out, issues
}

type zUnion struct{ options []zodSchema }

func (s zUnion) parse(input any) (any, []*zodIssue) {
	type result struct {
		value  any
		issues []*zodIssue
	}
	results := make([]result, len(s.options))
	for i, o := range s.options {
		v, iss := o.parse(input)
		if len(iss) == 0 {
			return v, nil
		}
		results[i] = result{v, iss}
	}
	var nonaborted []result
	for _, r := range results {
		if !aborted(r.issues) {
			nonaborted = append(nonaborted, r)
		}
	}
	if len(nonaborted) == 1 {
		return nonaborted[0].value, nonaborted[0].issues
	}
	errors := make([][]*zodIssue, len(results))
	for i, r := range results {
		errors[i] = r.issues
	}
	return input, []*zodIssue{{code: "invalid_union", errors: errors, message: "Invalid input"}}
}

// safeParse parses input with schema and returns the output or a
// ZodError.
func safeParse(schema zodSchema, input any) (any, *ZodError) {
	out, issues := schema.parse(input)
	if len(issues) > 0 {
		return nil, &ZodError{issues: issues}
	}
	return out, nil
}

func isZodObject(v any) bool {
	switch v.(type) {
	case jsvalue.Object, map[string]any, *mergedObject:
		return true
	}
	return false
}

// getProperty is input[key] for an object of rule options: the own
// property, the property of the prototype that a "__proto__" key set
// (mergedObject), or undefined.
func getProperty(input any, key string) any {
	switch o := input.(type) {
	case jsvalue.Object:
		if v, ok := o.Get(key); ok {
			return v
		}
	case map[string]any:
		if v, ok := o[key]; ok {
			return v
		}
	case *mergedObject:
		if v, ok := o.own.Get(key); ok {
			return v
		}
		if o.proto != nil {
			return getProperty(o.proto, key)
		}
	}
	return jsvalue.Undefined
}

// ownEntries returns the own enumerable properties of an object of rule
// options in the order of Object.entries: integer keys ascending, then the
// others in insertion order. Go maps have no order, so the keys of a
// map[string]any are taken in sorted order.
func ownEntries(v any) jsvalue.Object {
	switch o := v.(type) {
	case jsvalue.Object:
		keys := jsvalue.OwnKeys(o.Keys())
		out := make(jsvalue.Object, 0, len(keys))
		for _, k := range keys {
			val, _ := o.Get(k)
			out = append(out, jsvalue.Entry{Key: k, Value: val})
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(o))
		for k := range o {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		keys = jsvalue.OwnKeys(keys)
		out := make(jsvalue.Object, 0, len(keys))
		for _, k := range keys {
			out = append(out, jsvalue.Entry{Key: k, Value: o[k]})
		}
		return out
	case *mergedObject:
		return ownEntries(o.own)
	}
	return nil
}

// mergedObject is an object built by Object.assign, whose prototype a
// "__proto__" key of a source may have replaced.
type mergedObject struct {
	own   jsvalue.Object
	proto any
}

// objectAssign is Object.assign(target, ...sources) for sources that are
// rule options. Sources that are not objects add only array-index keys,
// which no schema reads, so they are skipped.
func objectAssign(target *mergedObject, sources ...any) *mergedObject {
	for _, source := range sources {
		for _, e := range ownEntries(source) {
			if e.Key == "__proto__" {
				// [[Set]] of __proto__ replaces the prototype with an
				// object or null and ignores other values.
				if e.Value == nil || isZodObject(e.Value) {
					target.proto = e.Value
				}
				continue
			}
			target.own.Set(e.Key, e.Value)
		}
	}
	return target
}
