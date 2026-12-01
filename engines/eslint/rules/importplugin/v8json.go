package importplugin

import (
	"fmt"
	"strconv"
	"unicode/utf16"
)

// This file is a copy of engines/uibundle/internal/jsjson's parser, which
// that internal package keeps from other packages: JSON.parse of V8 with
// its error messages.

// v8jsonError is the SyntaxError JSON.parse throws.
type v8jsonError struct {
	Message string
}

func (e *v8jsonError) Error() string { return e.Message }

type v8jsonTokenKind int

const (
	v8jsonTokenEOS v8jsonTokenKind = iota
	v8jsonTokenNumber
	v8jsonTokenString
	v8jsonTokenOther
)

type v8jsonParser struct {
	source string
	s      []uint16
	pos    int
}

type v8jsonFailure struct {
	err *v8jsonError
}

// v8jsonParse parses text as JSON.parse does, with V8's messages.
func v8jsonParse(text string) (value any, err error) {
	p := &v8jsonParser{source: text, s: utf16.Encode([]rune(text))}
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(v8jsonFailure); ok {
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
		return nil, &v8jsonError{fmt.Sprintf("Unexpected non-whitespace character after JSON at position %d (line %d column %d)", p.pos, line, column)}
	}
	return value, nil
}

func (p *v8jsonParser) skipWhitespace() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *v8jsonParser) kind() v8jsonTokenKind {
	if p.pos >= len(p.s) {
		return v8jsonTokenEOS
	}
	c := p.s[p.pos]
	switch {
	case c == '"':
		return v8jsonTokenString
	case c == '-' || (c >= '0' && c <= '9'):
		return v8jsonTokenNumber
	}
	return v8jsonTokenOther
}

// fail reports message at the current position, as V8 does when it
// expected a particular token.
func (p *v8jsonParser) fail(message string) {
	line, column := p.lineAndColumn()
	panic(v8jsonFailure{&v8jsonError{fmt.Sprintf("%s in JSON at position %d (line %d column %d)", message, p.pos, line, column)}})
}

func (p *v8jsonParser) lineAndColumn() (int, int) {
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
func (p *v8jsonParser) unexpected() {
	switch p.kind() {
	case v8jsonTokenEOS:
		panic(v8jsonFailure{&v8jsonError{"Unexpected end of JSON input"}})
	case v8jsonTokenNumber:
		p.fail("Unexpected number")
	case v8jsonTokenString:
		p.fail("Unexpected string")
	}
	switch p.source {
	case "undefined", "NaN", "Infinity", "[object Object]":
		panic(v8jsonFailure{&v8jsonError{fmt.Sprintf("%q is not valid JSON", p.source)}})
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
	panic(v8jsonFailure{&v8jsonError{message}})
}

func (p *v8jsonParser) parseValue() any {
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

func (p *v8jsonParser) scanLiteral(literal string) {
	for i := 0; i < len(literal); i++ {
		if p.pos >= len(p.s) || p.s[p.pos] != uint16(literal[i]) {
			p.unexpected()
		}
		p.pos++
	}
}

func (p *v8jsonParser) parseObject() any {
	object := map[string]any{}
	p.pos++
	p.skipWhitespace()
	if p.pos < len(p.s) && p.s[p.pos] == '}' {
		p.pos++
		return object
	}
	expectation := "Expected property name or '}'"
	for {
		if p.kind() != v8jsonTokenString {
			p.fail(expectation)
		}
		key := p.parseString()
		p.skipWhitespace()
		if p.pos >= len(p.s) || p.s[p.pos] != ':' {
			p.fail("Expected ':' after property name")
		}
		p.pos++
		p.skipWhitespace()
		object[key] = p.parseValue()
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

func (p *v8jsonParser) parseArray() any {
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

func (p *v8jsonParser) isDigit() bool {
	return p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9'
}

func (p *v8jsonParser) parseNumber() any {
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

func v8jsonHexValue(c uint16) (uint16, bool) {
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

func (p *v8jsonParser) parseString() string {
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
					digit, ok := v8jsonHexValue(p.s[p.pos])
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
