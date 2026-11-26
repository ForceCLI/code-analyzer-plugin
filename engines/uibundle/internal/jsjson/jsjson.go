// Package jsjson parses JSON as JavaScript's JSON.parse does in Node.js:
// the same accepted grammar, the same order of object keys, and the error
// messages of V8.
//
// Values are nil, bool, float64, string, []any and *Object.  A lone
// surrogate written as a \u escape becomes U+FFFD, where JavaScript would
// keep it in the string.
package jsjson

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Object is a JSON object whose keys are ordered as in a JavaScript object:
// keys that are array indexes first, in ascending order, then the other
// keys in insertion order.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject creates an empty object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Get returns the value of key.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.values[key]
	return v, ok
}

// Set sets the value of key, keeping the position of an existing key.
func (o *Object) Set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Keys returns the keys in the order of Object.keys.
func (o *Object) Keys() []string {
	var indexes, others []string
	for _, k := range o.keys {
		if isArrayIndex(k) {
			indexes = append(indexes, k)
		} else {
			others = append(others, k)
		}
	}
	sort.SliceStable(indexes, func(i, j int) bool {
		a, _ := strconv.ParseUint(indexes[i], 10, 64)
		b, _ := strconv.ParseUint(indexes[j], 10, 64)
		return a < b
	})
	return append(indexes, others...)
}

func isArrayIndex(k string) bool {
	if k == "" || len(k) > 10 || (len(k) > 1 && k[0] == '0') {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 4294967295
}

// SyntaxError is the error JSON.parse throws.
type SyntaxError struct {
	Message string
}

func (e *SyntaxError) Error() string {
	return e.Message
}

type tokenKind int

const (
	tokenEOS tokenKind = iota
	tokenNumber
	tokenString
	tokenOther
)

type parser struct {
	source string
	s      []uint16
	pos    int
}

type parseFailure struct {
	err *SyntaxError
}

// Parse parses text as JSON.parse does.
func Parse(text string) (value any, err error) {
	p := &parser{source: text, s: utf16.Encode([]rune(text))}
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(parseFailure); ok {
				value, err = nil, f.err
				return
			}
			panic(r)
		}
	}()
	p.skipWhitespace()
	value = p.parseValue()
	p.skipWhitespace()
	if p.pos < len(p.s) {
		line, column := p.lineAndColumn()
		return nil, &SyntaxError{fmt.Sprintf("Unexpected non-whitespace character after JSON at position %d (line %d column %d)", p.pos, line, column)}
	}
	return value, nil
}

func (p *parser) skipWhitespace() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) kind() tokenKind {
	if p.pos >= len(p.s) {
		return tokenEOS
	}
	c := p.s[p.pos]
	switch {
	case c == '"':
		return tokenString
	case c == '-' || (c >= '0' && c <= '9'):
		return tokenNumber
	}
	return tokenOther
}

// fail reports message at the current position, as V8 does when it
// expected a particular token.
func (p *parser) fail(message string) {
	line, column := p.lineAndColumn()
	panic(parseFailure{&SyntaxError{fmt.Sprintf("%s in JSON at position %d (line %d column %d)", message, p.pos, line, column)}})
}

func (p *parser) lineAndColumn() (int, int) {
	line, lineStart := 1, 0
	for i := 0; i < p.pos && i < len(p.s); i++ {
		switch p.s[i] {
		case '\n':
			line++
			lineStart = i + 1
		case '\r':
			if i+1 < len(p.s) && p.s[i+1] == '\n' {
				i++
			}
			line++
			lineStart = i + 1
		}
	}
	return line, p.pos - lineStart + 1
}

// unexpected reports the token at the current position without a
// specific expectation.
func (p *parser) unexpected() {
	switch p.kind() {
	case tokenEOS:
		panic(parseFailure{&SyntaxError{"Unexpected end of JSON input"}})
	case tokenNumber:
		p.fail("Unexpected number")
	case tokenString:
		p.fail("Unexpected string")
	}
	switch p.source {
	case "undefined", "NaN", "Infinity", "[object Object]":
		panic(parseFailure{&SyntaxError{fmt.Sprintf("%q is not valid JSON", p.source)}})
	}
	token := string(utf16.Decode(p.s[p.pos : p.pos+1]))
	const maxContext = 10
	length := len(p.s)
	var message string
	if length < 21 {
		message = fmt.Sprintf("Unexpected token '%s', \"%s\" is not valid JSON", token, p.source)
	} else {
		start, end := 0, length
		var format string
		switch {
		case p.pos < maxContext:
			format = "Unexpected token '%s', \"%s\"... is not valid JSON"
			end = p.pos + maxContext
		case p.pos < length-maxContext:
			format = "Unexpected token '%s', ...\"%s\"... is not valid JSON"
			start, end = p.pos-maxContext, p.pos+maxContext
		default:
			format = "Unexpected token '%s', ...\"%s\" is not valid JSON"
			start = p.pos - maxContext
		}
		message = fmt.Sprintf(format, token, string(utf16.Decode(p.s[start:end])))
	}
	panic(parseFailure{&SyntaxError{message}})
}

func (p *parser) parseValue() any {
	if p.pos >= len(p.s) {
		p.unexpected()
	}
	switch c := p.s[p.pos]; {
	case c == '"':
		return p.parseString()
	case c == '-' || (c >= '0' && c <= '9'):
		return p.parseNumber()
	case c == '{':
		return p.parseObject()
	case c == '[':
		return p.parseArray()
	case c == 't':
		p.scanLiteral("true")
		return true
	case c == 'f':
		p.scanLiteral("false")
		return false
	case c == 'n':
		p.scanLiteral("null")
		return nil
	}
	p.unexpected()
	return nil
}

func (p *parser) scanLiteral(literal string) {
	for i := 0; i < len(literal); i++ {
		if p.pos >= len(p.s) || p.s[p.pos] != uint16(literal[i]) {
			p.unexpected()
		}
		p.pos++
	}
}

func (p *parser) parseObject() any {
	object := NewObject()
	p.pos++
	p.skipWhitespace()
	if p.pos < len(p.s) && p.s[p.pos] == '}' {
		p.pos++
		return object
	}
	expectation := "Expected property name or '}'"
	for {
		if p.kind() != tokenString {
			p.fail(expectation)
		}
		key := p.parseString()
		p.skipWhitespace()
		if p.pos >= len(p.s) || p.s[p.pos] != ':' {
			p.fail("Expected ':' after property name")
		}
		p.pos++
		p.skipWhitespace()
		object.Set(key, p.parseValue())
		p.skipWhitespace()
		if p.pos < len(p.s) && p.s[p.pos] == ',' {
			p.pos++
			p.skipWhitespace()
			expectation = "Expected double-quoted property name"
			continue
		}
		if p.pos < len(p.s) && p.s[p.pos] == '}' {
			p.pos++
			return object
		}
		p.fail("Expected ',' or '}' after property value")
	}
}

func (p *parser) parseArray() any {
	array := []any{}
	p.pos++
	p.skipWhitespace()
	if p.pos < len(p.s) && p.s[p.pos] == ']' {
		p.pos++
		return array
	}
	for {
		array = append(array, p.parseValue())
		p.skipWhitespace()
		if p.pos < len(p.s) && p.s[p.pos] == ',' {
			p.pos++
			p.skipWhitespace()
			continue
		}
		if p.pos < len(p.s) && p.s[p.pos] == ']' {
			p.pos++
			return array
		}
		p.fail("Expected ',' or ']' after array element")
	}
}

func (p *parser) isDigit() bool {
	return p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9'
}

func (p *parser) parseNumber() any {
	start := p.pos
	if p.s[p.pos] == '-' {
		p.pos++
	}
	switch {
	case p.pos < len(p.s) && p.s[p.pos] == '0':
		p.pos++
		if p.isDigit() {
			p.fail("Unexpected number")
		}
	case p.isDigit():
		for p.isDigit() {
			p.pos++
		}
	default:
		p.fail("No number after minus sign")
	}
	if p.pos < len(p.s) && p.s[p.pos] == '.' {
		p.pos++
		if !p.isDigit() {
			p.fail("Unterminated fractional number")
		}
		for p.isDigit() {
			p.pos++
		}
	}
	if p.pos < len(p.s) && (p.s[p.pos] == 'e' || p.s[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
			p.pos++
		}
		if !p.isDigit() {
			p.fail("Exponent part is missing a number")
		}
		for p.isDigit() {
			p.pos++
		}
	}
	text := string(utf16.Decode(p.s[start:p.pos]))
	// ParseFloat reports overflow as an error and returns ±Inf, which is
	// the value JavaScript produces.
	f, _ := strconv.ParseFloat(text, 64)
	return f
}

func hexValue(c uint16) (uint16, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func (p *parser) parseString() string {
	p.pos++
	var units []uint16
	for {
		if p.pos >= len(p.s) {
			p.fail("Unterminated string")
		}
		c := p.s[p.pos]
		switch {
		case c == '"':
			p.pos++
			return string(utf16.Decode(units))
		case c < 0x20:
			p.fail("Bad control character in string literal")
		case c == '\\':
			p.pos++
			if p.pos >= len(p.s) {
				p.fail("Bad escaped character")
			}
			switch p.s[p.pos] {
			case '"', '\\', '/':
				units = append(units, p.s[p.pos])
			case 'b':
				units = append(units, '\b')
			case 'f':
				units = append(units, '\f')
			case 'n':
				units = append(units, '\n')
			case 'r':
				units = append(units, '\r')
			case 't':
				units = append(units, '\t')
			case 'u':
				var value uint16
				for i := 0; i < 4; i++ {
					p.pos++
					if p.pos >= len(p.s) {
						p.fail("Bad Unicode escape")
					}
					digit, ok := hexValue(p.s[p.pos])
					if !ok {
						p.fail("Bad Unicode escape")
					}
					value = value<<4 | digit
				}
				units = append(units, value)
			default:
				p.fail("Bad escaped character")
			}
			p.pos++
		default:
			units = append(units, c)
			p.pos++
		}
	}
}

// Stringify writes value as JSON.stringify does.
func Stringify(value any) string {
	var b strings.Builder
	writeValue(&b, value)
	return b.String()
}

func writeValue(b *strings.Builder, value any) {
	switch v := value.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if v {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case float64:
		b.WriteString(engineapi.JSONNumber(v))
	case string:
		writeString(b, v)
	case []any:
		b.WriteByte('[')
		for i, e := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeValue(b, e)
		}
		b.WriteByte(']')
	case *Object:
		b.WriteByte('{')
		for i, k := range v.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, k)
			b.WriteByte(':')
			writeValue(b, v.values[k])
		}
		b.WriteByte('}')
	}
}

func writeString(b *strings.Builder, s string) {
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
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// TypeOf returns the result of the typeof operator for a parsed value.
func TypeOf(value any) string {
	switch value.(type) {
	case nil, []any, *Object:
		return "object"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	}
	return "undefined"
}

// ToString converts a parsed value as String(value) does.
func ToString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		if math.IsInf(v, 1) {
			return "Infinity"
		}
		if math.IsInf(v, -1) {
			return "-Infinity"
		}
		return engineapi.JSONNumber(v)
	case string:
		return v
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			if e != nil {
				parts[i] = ToString(e)
			}
		}
		return strings.Join(parts, ",")
	case *Object:
		return "[object Object]"
	}
	return "undefined"
}
