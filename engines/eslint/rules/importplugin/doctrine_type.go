package importplugin

import "strings"

// This file ports the type expression parser of doctrine 2.1.0
// (lib/typed.js, parseType and parseParamType) as a check: it returns the
// node type of the expression and, for a NameExpression, its name, and
// throws (panics with doctrineThrow) where doctrine throws.

type doctrineToken int

const (
	doctrineTokenIllegal doctrineToken = iota
	doctrineTokenDotLT
	doctrineTokenRest
	doctrineTokenLT
	doctrineTokenGT
	doctrineTokenLParen
	doctrineTokenRParen
	doctrineTokenLBrace
	doctrineTokenRBrace
	doctrineTokenLBrack
	doctrineTokenRBrack
	doctrineTokenComma
	doctrineTokenColon
	doctrineTokenStar
	doctrineTokenPipe
	doctrineTokenQuestion
	doctrineTokenBang
	doctrineTokenEqual
	doctrineTokenName
	doctrineTokenString
	doctrineTokenNumber
	doctrineTokenEOF
)

type doctrineTypeParser struct {
	source   []rune
	index    int
	previous int
	token    doctrineToken
	// value is the text of a NAME token.
	value string
}

func doctrineTypeError(message string) {
	panic(doctrineThrow{message})
}

func (p *doctrineTypeParser) at(i int) rune {
	if i < 0 || i >= len(p.source) {
		return -1
	}
	return p.source[i]
}

func (p *doctrineTypeParser) advance() string {
	ch := p.at(p.index)
	p.index++
	if ch < 0 {
		return ""
	}
	return string(ch)
}

func doctrineIsTypeName(ch rune) bool {
	return !strings.ContainsRune("><(){}[],:*|?!=", ch) && !doctrineIsWhiteSpace(ch) && !doctrineIsLineTerminator(ch)
}

func (p *doctrineTypeParser) scanHexEscape(prefix string) bool {
	n := 2
	if prefix == "u" {
		n = 4
	}
	for i := 0; i < n; i++ {
		if p.index < len(p.source) && doctrineIsHexDigit(p.source[p.index]) {
			p.advance()
		} else {
			return false
		}
	}
	return true
}

func (p *doctrineTypeParser) scanString() doctrineToken {
	quote := p.source[p.index]
	p.index++
	closed := false
	for p.index < len(p.source) {
		ch := p.at(p.index)
		p.advance()
		if ch == quote {
			closed = true
			break
		} else if ch == '\\' {
			ch = p.at(p.index)
			p.advance()
			if !doctrineIsLineTerminator(ch) {
				switch {
				case ch == 'u' || ch == 'x':
					restore := p.index
					if !p.scanHexEscape(string(ch)) {
						p.index = restore
					}
				case ch >= 0 && doctrineIsOctalDigit(ch):
					if p.index < len(p.source) && doctrineIsOctalDigit(p.source[p.index]) {
						p.advance()
						if strings.ContainsRune("0123", ch) && p.index < len(p.source) && doctrineIsOctalDigit(p.source[p.index]) {
							p.advance()
						}
					}
				}
			} else if ch == '\r' && p.at(p.index) == '\n' {
				p.index++
			}
		} else if doctrineIsLineTerminator(ch) {
			break
		}
	}
	if !closed {
		doctrineTypeError("unexpected quote")
	}
	return doctrineTokenString
}

func (p *doctrineTypeParser) scanNumber() doctrineToken {
	ch := p.at(p.index)
	if ch != '.' {
		number := p.advance()
		ch = p.at(p.index)
		if number == "0" {
			if ch == 'x' || ch == 'X' {
				number += p.advance()
				for p.index < len(p.source) {
					ch = p.at(p.index)
					if !doctrineIsHexDigit(ch) {
						break
					}
					number += p.advance()
				}
				if len(number) <= 2 {
					doctrineTypeError("unexpected token")
				}
				if p.index < len(p.source) && doctrineIsIdentifierStartES5(p.at(p.index)) {
					doctrineTypeError("unexpected token")
				}
				return doctrineTokenNumber
			}
			if ch >= 0 && doctrineIsOctalDigit(ch) {
				p.advance()
				for p.index < len(p.source) {
					ch = p.at(p.index)
					if !doctrineIsOctalDigit(ch) {
						break
					}
					p.advance()
				}
				if p.index < len(p.source) {
					ch = p.at(p.index)
					if doctrineIsIdentifierStartES5(ch) || doctrineIsDecimalDigit(ch) {
						doctrineTypeError("unexpected token")
					}
				}
				return doctrineTokenNumber
			}
			if doctrineIsDecimalDigit(ch) {
				doctrineTypeError("unexpected token")
			}
		}
		for p.index < len(p.source) {
			ch = p.at(p.index)
			if !doctrineIsDecimalDigit(ch) {
				break
			}
			p.advance()
		}
	}
	if ch == '.' {
		p.advance()
		for p.index < len(p.source) {
			ch = p.at(p.index)
			if !doctrineIsDecimalDigit(ch) {
				break
			}
			p.advance()
		}
	}
	if ch == 'e' || ch == 'E' {
		p.advance()
		ch = p.at(p.index)
		if ch == '+' || ch == '-' {
			p.advance()
		}
		ch = p.at(p.index)
		if doctrineIsDecimalDigit(ch) {
			p.advance()
			for p.index < len(p.source) {
				ch = p.at(p.index)
				if !doctrineIsDecimalDigit(ch) {
					break
				}
				p.advance()
			}
		} else {
			doctrineTypeError("unexpected token")
		}
	}
	if p.index < len(p.source) && doctrineIsIdentifierStartES5(p.at(p.index)) {
		doctrineTypeError("unexpected token")
	}
	return doctrineTokenNumber
}

func (p *doctrineTypeParser) scanTypeName() doctrineToken {
	p.value = p.advance()
	for p.index < len(p.source) && doctrineIsTypeName(p.source[p.index]) {
		if p.source[p.index] == '.' {
			if p.index+1 >= len(p.source) {
				return doctrineTokenIllegal
			}
			if p.source[p.index+1] == '<' {
				break
			}
		}
		p.value += p.advance()
	}
	return doctrineTokenName
}

// doctrineSingleTokens are the tokens of one character.
var doctrineSingleTokens = map[rune]doctrineToken{
	':': doctrineTokenColon, ',': doctrineTokenComma, '(': doctrineTokenLParen, ')': doctrineTokenRParen,
	'[': doctrineTokenLBrack, ']': doctrineTokenRBrack, '{': doctrineTokenLBrace, '}': doctrineTokenRBrace,
	'<': doctrineTokenLT, '>': doctrineTokenGT, '*': doctrineTokenStar, '|': doctrineTokenPipe,
	'?': doctrineTokenQuestion, '!': doctrineTokenBang, '=': doctrineTokenEqual,
}

func (p *doctrineTypeParser) next() doctrineToken {
	p.previous = p.index
	for p.index < len(p.source) && doctrineIsWhiteSpace(p.source[p.index]) {
		p.advance()
	}
	if p.index >= len(p.source) {
		p.token = doctrineTokenEOF
		return p.token
	}
	ch := p.source[p.index]
	if t, ok := doctrineSingleTokens[ch]; ok {
		p.advance()
		p.token = t
		return p.token
	}
	switch ch {
	case '\'', '"':
		p.token = p.scanString()
		return p.token
	case '.':
		if p.index+1 < len(p.source) {
			next := p.source[p.index+1]
			if next == '<' {
				p.advance()
				p.advance()
				p.token = doctrineTokenDotLT
				return p.token
			}
			if next == '.' && p.index+2 < len(p.source) && p.source[p.index+2] == '.' {
				p.advance()
				p.advance()
				p.advance()
				p.token = doctrineTokenRest
				return p.token
			}
			if doctrineIsDecimalDigit(next) {
				p.token = p.scanNumber()
				return p.token
			}
		}
		p.token = doctrineTokenIllegal
		return p.token
	case '-':
		p.token = p.scanNumber()
		return p.token
	}
	if doctrineIsDecimalDigit(ch) {
		p.token = p.scanNumber()
		return p.token
	}
	if !doctrineIsTypeName(ch) {
		doctrineTypeError("assertion failed")
	}
	p.token = p.scanTypeName()
	return p.token
}

// expect ports both expect and consume, which throw when the token is not
// the target.
func (p *doctrineTypeParser) expect(target doctrineToken) {
	if p.token != target {
		doctrineTypeError("unexpected token")
	}
	p.next()
}

func (p *doctrineTypeParser) parseUnionType() *doctrineType {
	p.expect(doctrineTokenLParen)
	if p.token != doctrineTokenRParen {
		for {
			p.parseTypeExpression()
			if p.token == doctrineTokenRParen {
				break
			}
			p.expect(doctrineTokenPipe)
		}
	}
	p.expect(doctrineTokenRParen)
	return &doctrineType{kind: "UnionType"}
}

func (p *doctrineTypeParser) parseArrayType() *doctrineType {
	p.expect(doctrineTokenLBrack)
	for p.token != doctrineTokenRBrack {
		if p.token == doctrineTokenRest {
			p.expect(doctrineTokenRest)
			p.parseTypeExpression()
			break
		}
		p.parseTypeExpression()
		if p.token != doctrineTokenRBrack {
			p.expect(doctrineTokenComma)
		}
	}
	p.expect(doctrineTokenRBrack)
	return &doctrineType{kind: "ArrayType"}
}

func (p *doctrineTypeParser) parseFieldName() {
	switch p.token {
	case doctrineTokenName, doctrineTokenString, doctrineTokenNumber:
		p.next()
		return
	}
	doctrineTypeError("unexpected token")
}

func (p *doctrineTypeParser) parseFieldType() {
	p.parseFieldName()
	if p.token == doctrineTokenColon {
		p.expect(doctrineTokenColon)
		p.parseTypeExpression()
	}
}

func (p *doctrineTypeParser) parseRecordType() *doctrineType {
	p.expect(doctrineTokenLBrace)
	if p.token == doctrineTokenComma {
		p.expect(doctrineTokenComma)
	} else {
		for p.token != doctrineTokenRBrace {
			p.parseFieldType()
			if p.token != doctrineTokenRBrace {
				p.expect(doctrineTokenComma)
			}
		}
	}
	p.expect(doctrineTokenRBrace)
	return &doctrineType{kind: "RecordType"}
}

func (p *doctrineTypeParser) parseNameExpression() *doctrineType {
	name := p.value
	p.expect(doctrineTokenName)
	if p.token == doctrineTokenColon && (name == "module" || name == "external" || name == "event") {
		p.expect(doctrineTokenColon)
		name += ":" + p.value
		p.expect(doctrineTokenName)
	}
	return &doctrineType{kind: "NameExpression", name: name}
}

func (p *doctrineTypeParser) parseTypeExpressionList() {
	p.parseTop()
	for p.token == doctrineTokenComma {
		p.expect(doctrineTokenComma)
		p.parseTop()
	}
}

func (p *doctrineTypeParser) parseTypeName() *doctrineType {
	expr := p.parseNameExpression()
	if p.token == doctrineTokenDotLT || p.token == doctrineTokenLT {
		p.next()
		p.parseTypeExpressionList()
		p.expect(doctrineTokenGT)
		return &doctrineType{kind: "TypeApplication"}
	}
	return expr
}

func (p *doctrineTypeParser) parseResultType() {
	p.expect(doctrineTokenColon)
	if p.token == doctrineTokenName && p.value == "void" {
		p.expect(doctrineTokenName)
		return
	}
	p.parseTypeExpression()
}

func (p *doctrineTypeParser) parseParametersType() {
	optionalSequence := false
	for p.token != doctrineTokenRParen {
		if p.token == doctrineTokenRest {
			p.expect(doctrineTokenRest)
		}
		expr := p.parseTypeExpression()
		if expr.kind == "NameExpression" && p.token == doctrineTokenColon {
			p.expect(doctrineTokenColon)
			p.parseTypeExpression()
		}
		if p.token == doctrineTokenEqual {
			p.expect(doctrineTokenEqual)
			optionalSequence = true
		} else if optionalSequence {
			doctrineTypeError("unexpected token")
		}
		if p.token != doctrineTokenRParen {
			p.expect(doctrineTokenComma)
		}
	}
}

func (p *doctrineTypeParser) parseFunctionType() *doctrineType {
	p.expect(doctrineTokenName)
	p.expect(doctrineTokenLParen)
	if p.token != doctrineTokenRParen {
		if p.token == doctrineTokenName && (p.value == "this" || p.value == "new") {
			p.expect(doctrineTokenName)
			p.expect(doctrineTokenColon)
			p.parseTypeName()
			if p.token == doctrineTokenComma {
				p.expect(doctrineTokenComma)
				p.parseParametersType()
			}
		} else {
			p.parseParametersType()
		}
	}
	p.expect(doctrineTokenRParen)
	if p.token == doctrineTokenColon {
		p.parseResultType()
	}
	return &doctrineType{kind: "FunctionType"}
}

func (p *doctrineTypeParser) parseBasicTypeExpression() *doctrineType {
	switch p.token {
	case doctrineTokenStar:
		p.expect(doctrineTokenStar)
		return &doctrineType{kind: "AllLiteral"}
	case doctrineTokenLParen:
		return p.parseUnionType()
	case doctrineTokenLBrack:
		return p.parseArrayType()
	case doctrineTokenLBrace:
		return p.parseRecordType()
	case doctrineTokenName:
		switch p.value {
		case "null":
			p.expect(doctrineTokenName)
			return &doctrineType{kind: "NullLiteral"}
		case "undefined":
			p.expect(doctrineTokenName)
			return &doctrineType{kind: "UndefinedLiteral"}
		case "true", "false":
			p.expect(doctrineTokenName)
			return &doctrineType{kind: "BooleanLiteralType"}
		case "function":
			saved := *p
			if t, ok := p.tryFunctionType(); ok {
				return t
			}
			*p = saved
		}
		return p.parseTypeName()
	case doctrineTokenString:
		p.next()
		return &doctrineType{kind: "StringLiteralType"}
	case doctrineTokenNumber:
		p.next()
		return &doctrineType{kind: "NumericLiteralType"}
	}
	doctrineTypeError("unexpected token")
	return nil
}

func (p *doctrineTypeParser) tryFunctionType() (t *doctrineType, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isThrow := r.(doctrineThrow); !isThrow {
				panic(r)
			}
			t, ok = nil, false
		}
	}()
	return p.parseFunctionType(), true
}

func (p *doctrineTypeParser) parseTypeExpression() *doctrineType {
	if p.token == doctrineTokenQuestion {
		p.expect(doctrineTokenQuestion)
		switch p.token {
		case doctrineTokenComma, doctrineTokenEqual, doctrineTokenRBrace, doctrineTokenRParen,
			doctrineTokenPipe, doctrineTokenEOF, doctrineTokenRBrack, doctrineTokenGT:
			return &doctrineType{kind: "NullableLiteral"}
		}
		p.parseBasicTypeExpression()
		return &doctrineType{kind: "NullableType"}
	}
	if p.token == doctrineTokenBang {
		p.expect(doctrineTokenBang)
		p.parseBasicTypeExpression()
		return &doctrineType{kind: "NonNullableType"}
	}
	expr := p.parseBasicTypeExpression()
	switch p.token {
	case doctrineTokenBang:
		p.expect(doctrineTokenBang)
		return &doctrineType{kind: "NonNullableType"}
	case doctrineTokenQuestion:
		p.expect(doctrineTokenQuestion)
		return &doctrineType{kind: "NullableType"}
	case doctrineTokenLBrack:
		p.expect(doctrineTokenLBrack)
		p.expect(doctrineTokenRBrack)
		return &doctrineType{kind: "TypeApplication"}
	}
	return expr
}

func (p *doctrineTypeParser) parseTop() *doctrineType {
	expr := p.parseTypeExpression()
	if p.token != doctrineTokenPipe {
		return expr
	}
	p.expect(doctrineTokenPipe)
	for {
		p.parseTypeExpression()
		if p.token != doctrineTokenPipe {
			break
		}
		p.expect(doctrineTokenPipe)
	}
	return &doctrineType{kind: "UnionType"}
}

func (p *doctrineTypeParser) parseTopParamType() *doctrineType {
	if p.token == doctrineTokenRest {
		p.expect(doctrineTokenRest)
		p.parseTop()
		return &doctrineType{kind: "RestType"}
	}
	expr := p.parseTop()
	if p.token == doctrineTokenEqual {
		p.expect(doctrineTokenEqual)
		return &doctrineType{kind: "OptionalType"}
	}
	return expr
}

// doctrineParseTypeExpression ports typed.parseType, or with param
// typed.parseParamType, which also takes a rest or optional type.
func doctrineParseTypeExpression(source string, param bool) *doctrineType {
	p := &doctrineTypeParser{source: []rune(source)}
	p.next()
	var expr *doctrineType
	if param {
		expr = p.parseTopParamType()
	} else {
		expr = p.parseTop()
	}
	if p.token != doctrineTokenEOF {
		doctrineTypeError("not reach to EOF")
	}
	return expr
}
