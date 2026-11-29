package html

// This file and tokenizer.go port the parts of the tokenizer of jsoup
// 1.22.2 that its XML parser uses: org/jsoup/parser/TokeniserState.java
// (the states from Data to CdataSection that the XML parser reaches),
// Tokeniser.java (consumeCharacterReference, the emitting of tokens),
// CharacterReader.java (the consume methods) and Token.java (Token.Tag:
// attributes, finaliseTag), and the base entity names of
// org/jsoup/nodes/EntitiesData.java. This file reads one start tag, end
// tag, XML declaration, comment, bogus comment, CDATA section or document
// type; tokenizer.go reads the text between them.
//
// The MIT License
//
// Copyright (c) 2009-2026 Jonathan Hedley <https://jsoup.org/>
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

import (
	"html"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
)

const (
	eof             = -1
	nullChar        = 0
	replacementChar = 0xFFFD
	// maxAttributes is Token.Tag.MaxAttributes: further attributes are
	// dropped.
	maxAttributes = 512
)

// reader is the part of CharacterReader the scanners use, over the UTF-16
// code units of the normalized text.
type reader struct {
	src []uint16
	pos int
}

func (r *reader) current() int {
	if r.pos >= len(r.src) {
		return eof
	}
	return int(r.src[r.pos])
}

func (r *reader) consume() int {
	c := r.current()
	r.pos++
	return c
}

func (r *reader) unconsume() { r.pos-- }

func (r *reader) isEmpty() bool { return r.pos >= len(r.src) }

func (r *reader) matches(s string) bool {
	if r.pos+len(s) > len(r.src) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if r.src[r.pos+i] != uint16(s[i]) {
			return false
		}
	}
	return true
}

func (r *reader) matchConsume(s string) bool {
	if r.matches(s) {
		r.pos += len(s)
		return true
	}
	return false
}

func (r *reader) matchesIgnoreCase(s string) bool {
	if r.pos+len(s) > len(r.src) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if upperASCII(r.src[r.pos+i]) != upperASCII(uint16(s[i])) {
			return false
		}
	}
	return true
}

func (r *reader) matchConsumeIgnoreCase(s string) bool {
	if r.matchesIgnoreCase(s) {
		r.pos += len(s)
		return true
	}
	return false
}

func (r *reader) matchesASCIIAlpha() bool {
	c := r.current()
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (r *reader) matchesDigit() bool {
	c := r.current()
	return c >= '0' && c <= '9'
}

// consumeWhile consumes the code units for which keep is true.
func (r *reader) consumeWhile(keep func(c uint16) bool) []uint16 {
	start := r.pos
	for r.pos < len(r.src) && keep(r.src[r.pos]) {
		r.pos++
	}
	return r.src[start:r.pos]
}

// consumeTo consumes up to the next occurrence of s, or to the end.
func (r *reader) consumeTo(s string) []uint16 {
	start := r.pos
	for r.pos < len(r.src) && !r.matches(s) {
		r.pos++
	}
	return r.src[start:r.pos]
}

func upperASCII(c uint16) uint16 {
	if c >= 'a' && c <= 'z' {
		return c - 32
	}
	return c
}

func isTagWhitespace(c int) bool {
	return c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == ' '
}

func str(units []uint16) string { return string(utf16.Decode(units)) }

// javaTrim is String.trim: the code units up to U+0020 are removed from
// both ends.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// tagKind is the token a tag scan builds: a start tag, an end tag, or an
// XML declaration (<?name ...> or <!NAME ...>).
type tagKind int

const (
	startTag tagKind = iota
	endTag
	xmlDecl
)

// tagToken is a start tag, end tag or XML declaration as jsoup emits it.
type tagToken struct {
	name        string
	attrs       []Attr
	selfClosing bool
	// end is the offset after the tag's ">".
	end int
	// complete is false when the text ends inside the tag; jsoup then
	// emits nothing.
	complete bool
}

// tagScanner is the pending tag of jsoup's Tokeniser and the states that
// fill it.
type tagScanner struct {
	r    *reader
	kind tagKind
	tok  tagToken

	attrName    []uint16
	attrNameSet bool
	attrValue   []uint16
}

// scanTag reads a tag from pos, the first character of its name (after
// "<", "</", "<?" or "<!"), as TagName and the attribute states read it.
func scanTag(src []uint16, pos int, kind tagKind) tagToken {
	s := &tagScanner{r: &reader{src: src, pos: pos}, kind: kind}
	s.tagName()
	return s.tok
}

func (s *tagScanner) newAttribute() {
	if s.attrNameSet && len(s.tok.attrs) < maxAttributes {
		name := javaTrim(str(s.attrName))
		if name != "" {
			s.tok.attrs = append(s.tok.attrs, Attr{Name: name, Value: str(s.attrValue)})
		}
	}
	s.attrName, s.attrNameSet, s.attrValue = nil, false, nil
}

func (s *tagScanner) appendAttributeName(c ...uint16) {
	for _, u := range c {
		if u == nullChar {
			u = replacementChar
		}
		s.attrName = append(s.attrName, u)
	}
	s.attrNameSet = s.attrNameSet || len(c) > 0
}

func (s *tagScanner) appendAttributeValue(c ...uint16) {
	s.attrValue = append(s.attrValue, c...)
}

func (s *tagScanner) emit() {
	if s.attrNameSet {
		s.newAttribute()
	}
	s.tok.end = min(s.r.pos, len(s.r.src))
	s.tok.complete = true
}

func (s *tagScanner) tagName() {
	r := s.r
	var name []uint16
	for {
		name = append(name, r.consumeWhile(func(c uint16) bool {
			return !isTagWhitespace(int(c)) && c != '/' && c != '>'
		})...)
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			s.setName(name)
			s.beforeAttributeName()
			return
		case c == '/':
			s.setName(name)
			s.selfClosingStartTag()
			return
		case c == '>':
			s.setName(name)
			s.emit()
			return
		case c == eof:
			return
		}
	}
}

func (s *tagScanner) setName(name []uint16) {
	n := make([]uint16, len(name))
	for i, c := range name {
		if c == nullChar {
			c = replacementChar
		}
		n[i] = c
	}
	s.tok.name = str(n)
}

// The attribute states call each other in tail position; each returns
// when the tag is emitted or the text ends.

func (s *tagScanner) beforeAttributeName() {
	r := s.r
	for {
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			continue
		case c == '/':
			s.selfClosingStartTag()
		case c == '>':
			s.emit()
		case c == nullChar:
			r.unconsume()
			s.newAttribute()
			s.attributeName()
		case c == eof:
		case c == '"' || c == '\'' || c == '=':
			s.newAttribute()
			s.appendAttributeName(uint16(c))
			s.attributeName()
		case c == '?' && s.kind == xmlDecl:
			continue
		default:
			s.newAttribute()
			r.unconsume()
			s.attributeName()
		}
		return
	}
}

func isAttributeNameStop(c uint16) bool {
	switch c {
	case '\t', '\n', '\f', '\r', ' ', '"', '\'', '/', '<', '=', '>', '?':
		return true
	}
	return false
}

func (s *tagScanner) attributeName() {
	r := s.r
	for {
		s.appendAttributeName(r.consumeWhile(func(c uint16) bool { return !isAttributeNameStop(c) })...)
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			s.afterAttributeName()
		case c == '/':
			s.selfClosingStartTag()
		case c == '=':
			s.beforeAttributeValue()
		case c == '>':
			s.emit()
		case c == eof:
		case c == '"' || c == '\'' || c == '<':
			s.appendAttributeName(uint16(c))
			continue
		case c == '?' && s.kind == xmlDecl:
			s.afterAttributeName()
		default:
			s.appendAttributeName(uint16(c))
			continue
		}
		return
	}
}

func (s *tagScanner) afterAttributeName() {
	r := s.r
	for {
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			continue
		case c == '/':
			s.selfClosingStartTag()
		case c == '=':
			s.beforeAttributeValue()
		case c == '>':
			s.emit()
		case c == nullChar:
			s.appendAttributeName(replacementChar)
			s.attributeName()
		case c == eof:
		case c == '"' || c == '\'' || c == '<':
			s.newAttribute()
			s.appendAttributeName(uint16(c))
			s.attributeName()
		default:
			s.newAttribute()
			r.unconsume()
			s.attributeName()
		}
		return
	}
}

func (s *tagScanner) beforeAttributeValue() {
	r := s.r
	for {
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			continue
		case c == '"':
			s.attributeValueQuoted('"')
		case c == '&':
			r.unconsume()
			s.attributeValueUnquoted()
		case c == '\'':
			s.attributeValueQuoted('\'')
		case c == nullChar:
			s.appendAttributeValue(replacementChar)
			s.attributeValueUnquoted()
		case c == eof:
			s.emit()
		case c == '>':
			s.emit()
		case c == '<' || c == '=' || c == '`':
			s.appendAttributeValue(uint16(c))
			s.attributeValueUnquoted()
		default:
			r.unconsume()
			s.attributeValueUnquoted()
		}
		return
	}
}

func (s *tagScanner) attributeValueQuoted(quote uint16) {
	r := s.r
	for {
		s.appendAttributeValue(r.consumeWhile(func(c uint16) bool { return c != nullChar && c != '&' && c != quote })...)
		c := r.consume()
		switch {
		case c == int(quote):
			s.afterAttributeValueQuoted()
		case c == '&':
			if ref, ok := consumeCharacterReference(r, int(quote), true); ok {
				s.appendAttributeValue(ref...)
			} else {
				s.appendAttributeValue('&')
			}
			continue
		case c == nullChar:
			s.appendAttributeValue(replacementChar)
			continue
		case c == eof:
		}
		return
	}
}

func isUnquotedValueStop(c uint16) bool {
	switch c {
	case nullChar, '\t', '\n', '\f', '\r', ' ', '"', '&', '\'', '<', '=', '>', '`':
		return true
	}
	return false
}

func (s *tagScanner) attributeValueUnquoted() {
	r := s.r
	for {
		s.appendAttributeValue(r.consumeWhile(func(c uint16) bool { return !isUnquotedValueStop(c) })...)
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			s.beforeAttributeName()
		case c == '&':
			if ref, ok := consumeCharacterReference(r, '>', true); ok {
				s.appendAttributeValue(ref...)
			} else {
				s.appendAttributeValue('&')
			}
			continue
		case c == '>':
			s.emit()
		case c == nullChar:
			s.appendAttributeValue(replacementChar)
			continue
		case c == eof:
		default:
			s.appendAttributeValue(uint16(c))
			continue
		}
		return
	}
}

func (s *tagScanner) afterAttributeValueQuoted() {
	r := s.r
	for {
		c := r.consume()
		switch {
		case isTagWhitespace(c):
			s.beforeAttributeName()
		case c == '/':
			s.selfClosingStartTag()
		case c == '>':
			s.emit()
		case c == eof:
		case c == '?' && s.kind == xmlDecl:
			continue
		default:
			r.unconsume()
			s.beforeAttributeName()
		}
		return
	}
}

func (s *tagScanner) selfClosingStartTag() {
	r := s.r
	c := r.consume()
	switch {
	case c == '>':
		s.tok.selfClosing = true
		s.emit()
	case c == eof:
	default:
		r.unconsume()
		s.beforeAttributeName()
	}
}

// commentToken is a comment as jsoup emits it.
type commentToken struct {
	data string
	end  int
}

// scanComment reads a comment from pos, the character after "<!--", as
// the states CommentStart to CommentEndBang read it. A comment that the
// text ends in is emitted with what was read.
func scanComment(src []uint16, pos int) commentToken {
	r := &reader{src: src, pos: pos}
	var data []uint16
	add := func(c ...uint16) { data = append(data, c...) }
	done := func() commentToken { return commentToken{data: str(data), end: min(r.pos, len(src))} }
	const (
		stStart = iota
		stStartDash
		stComment
		stEndDash
		stEnd
		stEndBang
	)
	state := stStart
	for {
		switch state {
		case stStart:
			c := r.consume()
			switch c {
			case '-':
				state = stStartDash
			case nullChar:
				add(replacementChar)
				state = stComment
			case '>', eof:
				return done()
			default:
				r.unconsume()
				state = stComment
			}
		case stStartDash:
			c := r.consume()
			switch c {
			case '-':
				state = stEnd
			case nullChar:
				add(replacementChar)
				state = stComment
			case '>', eof:
				return done()
			default:
				add(uint16(c))
				state = stComment
			}
		case stComment:
			c := r.current()
			switch c {
			case '-':
				r.pos++
				state = stEndDash
			case nullChar:
				r.pos++
				add(replacementChar)
			case eof:
				return done()
			default:
				add(r.consumeWhile(func(c uint16) bool { return c != '-' && c != nullChar })...)
			}
		case stEndDash:
			c := r.consume()
			switch c {
			case '-':
				state = stEnd
			case nullChar:
				add('-', replacementChar)
				state = stComment
			case eof:
				return done()
			default:
				add('-', uint16(c))
				state = stComment
			}
		case stEnd:
			c := r.consume()
			switch c {
			case '>', eof:
				return done()
			case nullChar:
				add('-', '-', replacementChar)
				state = stComment
			case '!':
				state = stEndBang
			case '-':
				add('-')
			default:
				add('-', '-', uint16(c))
				state = stComment
			}
		case stEndBang:
			c := r.consume()
			switch c {
			case '-':
				add('-', '-', '!')
				state = stEndDash
			case '>', eof:
				return done()
			case nullChar:
				add('-', '-', '!', replacementChar)
				state = stComment
			default:
				add('-', '-', '!', uint16(c))
				state = stComment
			}
		}
	}
}

// scanBogusComment reads a bogus comment from pos to the next ">", as
// BogusComment reads it; prefix is what jsoup puts before the text ("/"
// after "</", "?" after "<?").
func scanBogusComment(src []uint16, pos int, prefix string) commentToken {
	r := &reader{src: src, pos: pos}
	data := prefix + str(r.consumeWhile(func(c uint16) bool { return c != '>' }))
	if !r.isEmpty() {
		r.pos++
	}
	return commentToken{data: data, end: r.pos}
}

// scanCData reads a CDATA section from pos, the character after
// "<![CDATA[", to "]]>" or the end of the text.
func scanCData(src []uint16, pos int) (text string, end int) {
	r := &reader{src: src, pos: pos}
	data := r.consumeTo("]]>")
	r.matchConsume("]]>")
	return str(data), r.pos
}

// doctypeToken is a document type as jsoup emits it.
type doctypeToken struct {
	name, publicID, systemID string
	end                      int
}

// scanDoctype reads a document type from pos, the character after
// "<!DOCTYPE", as the states Doctype to DoctypeInternalSubset read it with
// jsoup's XML syntax.
func scanDoctype(src []uint16, pos int) doctypeToken {
	r := &reader{src: src, pos: pos}
	var name, pub, sys []uint16
	const (
		stDoctype = iota
		stBeforeName
		stName
		stAfterName
		stAfterPublicKeyword
		stBeforePublicID
		stPublicID
		stAfterPublicID
		stBetweenIDs
		stAfterSystemKeyword
		stBeforeSystemID
		stSystemID
		stAfterSystemID
		stBogus
		stInternalSubset
	)
	state := stDoctype
	var quote int
	for {
		switch state {
		case stDoctype:
			c := r.consume()
			switch {
			case isTagWhitespace(c):
				state = stBeforeName
			case c == eof, c == '>':
				return doctypeEnd(r, name, pub, sys)
			default:
				r.unconsume()
				state = stBeforeName
			}
		case stBeforeName:
			if r.matchesASCIIAlpha() {
				state = stName
				continue
			}
			c := r.consume()
			switch {
			case isTagWhitespace(c):
			case c == nullChar:
				name = append(name, replacementChar)
				state = stName
			case c == eof:
				return doctypeEnd(r, name, pub, sys)
			default:
				name = append(name, uint16(c))
				state = stName
			}
		case stName:
			if r.matchesASCIIAlpha() {
				name = append(name, r.consumeWhile(isLetterUnit)...)
				continue
			}
			c := r.consume()
			switch {
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			case isTagWhitespace(c):
				state = stAfterName
			case c == nullChar:
				name = append(name, replacementChar)
			default:
				name = append(name, uint16(c))
			}
		case stAfterName:
			switch {
			case r.isEmpty():
				return doctypeEnd(r, name, pub, sys)
			case isTagWhitespace(r.current()):
				r.pos++
			case r.current() == '>':
				r.pos++
				return doctypeEnd(r, name, pub, sys)
			case r.current() == '[':
				r.pos++
				state = stInternalSubset
			case r.matchConsumeIgnoreCase("PUBLIC"):
				state = stAfterPublicKeyword
			case r.matchConsumeIgnoreCase("SYSTEM"):
				state = stAfterSystemKeyword
			default:
				r.pos++
				state = stBogus
			}
		case stAfterPublicKeyword, stBeforePublicID:
			c := r.consume()
			switch {
			case isTagWhitespace(c):
				state = stBeforePublicID
			case c == '"', c == '\'':
				quote = c
				state = stPublicID
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			default:
				state = stBogus
			}
		case stPublicID, stSystemID:
			id := &pub
			if state == stSystemID {
				id = &sys
			}
			c := r.consume()
			switch {
			case c == quote:
				if state == stPublicID {
					state = stAfterPublicID
				} else {
					state = stAfterSystemID
				}
			case c == nullChar:
				*id = append(*id, replacementChar)
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			default:
				*id = append(*id, uint16(c))
			}
		case stAfterPublicID:
			c := r.consume()
			switch {
			case isTagWhitespace(c):
				state = stBetweenIDs
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			case c == '"', c == '\'':
				quote = c
				state = stSystemID
			default:
				state = stBogus
			}
		case stBetweenIDs:
			c := r.consume()
			switch {
			case isTagWhitespace(c):
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			case c == '[':
				state = stInternalSubset
			case c == '"', c == '\'':
				quote = c
				state = stSystemID
			default:
				state = stBogus
			}
		case stAfterSystemKeyword, stBeforeSystemID:
			c := r.consume()
			switch {
			case isTagWhitespace(c):
				state = stBeforeSystemID
			case c == '"', c == '\'':
				quote = c
				state = stSystemID
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			case state == stAfterSystemKeyword:
				// jsoup emits the document type here and stays in this
				// state; the port ends it as a bogus document type.
				state = stBogus
			default:
				state = stBogus
			}
		case stAfterSystemID:
			c := r.consume()
			switch {
			case isTagWhitespace(c):
			case c == '>', c == eof:
				return doctypeEnd(r, name, pub, sys)
			case c == '[':
				state = stInternalSubset
			default:
				state = stBogus
			}
		case stBogus:
			c := r.consume()
			if c == '>' || c == eof {
				return doctypeEnd(r, name, pub, sys)
			}
		case stInternalSubset:
			doctypeInternalSubset(r)
			return doctypeEnd(r, name, pub, sys)
		}
	}
}

func doctypeEnd(r *reader, name, pub, sys []uint16) doctypeToken {
	return doctypeToken{name: str(name), publicID: str(pub), systemID: str(sys), end: min(r.pos, len(r.src))}
}

// doctypeInternalSubset is readDoctypeInternalSubset: it reads to the "]"
// that is followed by ">" outside quotes, comments and processing
// instructions, and past the ">".
func doctypeInternalSubset(r *reader) {
	const (
		none = iota
		singleQuote
		doubleQuote
		comment
		processingInstruction
	)
	context := none
	for {
		c := r.consume()
		switch c {
		case '\'':
			if context == none {
				context = singleQuote
			} else if context == singleQuote {
				context = none
			}
		case '"':
			if context == none {
				context = doubleQuote
			} else if context == doubleQuote {
				context = none
			}
		case '<':
			if context == none {
				if r.matchConsume("!--") {
					context = comment
				} else if r.matchConsume("?") {
					context = processingInstruction
				}
			}
		case '-':
			if context == comment && r.matchConsume("->") {
				context = none
			}
		case '?':
			if context == processingInstruction && r.current() == '>' {
				r.pos++
				context = none
			}
		case ']':
			if context == none {
				r.consumeWhile(func(c uint16) bool { return isJavaWhitespaceUnit(c) })
				if r.current() == '>' {
					r.pos++
					return
				}
			}
		case eof:
			return
		}
	}
}

// isJavaWhitespaceUnit is StringUtil.isWhitespace.
func isJavaWhitespaceUnit(c uint16) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

func isLetterUnit(c uint16) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || !utf16.IsSurrogate(rune(c)) && unicode.IsLetter(rune(c))
}

// win1252Extensions is Tokeniser.win1252Extensions: the characters of
// numeric references from 0x80 to 0x9F.
var win1252Extensions = [...]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// baseEntities are the names of jsoup's base entities (EntitiesData
// .basePoints), which are decoded without a semicolon; they are the
// legacy names of HTML5's named character references.
var baseEntities = strings.Fields(`AElig AMP Aacute Acirc Agrave Aring Atilde Auml COPY Ccedil ETH Eacute
	Ecirc Egrave Euml GT Iacute Icirc Igrave Iuml LT Ntilde Oacute Ocirc Ograve Oslash Otilde Ouml QUOT
	REG THORN Uacute Ucirc Ugrave Uuml Yacute aacute acirc acute aelig agrave amp aring atilde auml
	brvbar ccedil cedil cent copy curren deg divide eacute ecirc egrave eth euml frac12 frac14 frac34 gt
	iacute icirc iexcl igrave iquest iuml laquo lt macr micro middot nbsp not ntilde oacute ocirc ograve
	ordf ordm oslash otilde ouml para plusmn pound quot raquo reg sect shy sup1 sup2 sup3 szlig thorn
	times uacute ucirc ugrave uml uuml yacute yen yuml`)

var (
	baseOnce   sync.Once
	baseSet    map[string]bool
	baseSorted []string // longest first, as Entities.baseSorted
)

func initBase() {
	baseOnce.Do(func() {
		baseSet = map[string]bool{}
		for _, n := range baseEntities {
			baseSet[n] = true
			baseSorted = append(baseSorted, n)
		}
		// A stable sort by length, longest first.
		for i := 1; i < len(baseSorted); i++ {
			for j := i; j > 0 && len(baseSorted[j]) > len(baseSorted[j-1]); j-- {
				baseSorted[j], baseSorted[j-1] = baseSorted[j-1], baseSorted[j]
			}
		}
	})
}

// namedEntity returns the characters of the named character reference
// "&name;" of HTML5's table, which jsoup's extended entities hold, using
// the table of Go's html package.
func namedEntity(name string) (string, bool) {
	in := "&" + name + ";"
	out := html.UnescapeString(in)
	if out == in {
		return "", false
	}
	// Without an entry for name, UnescapeString decodes a legacy prefix
	// of the name and keeps the rest with the semicolon.
	if strings.HasSuffix(out, ";") && name != "semi" {
		return "", false
	}
	return out, true
}

func utf16Of(s string) []uint16 { return utf16.Encode([]rune(s)) }

// consumeCharacterReference is Tokeniser.consumeCharacterReference with
// the reader after "&": the decoded characters, or false when the "&" is
// a literal ampersand (the reader is then where it was).
// additionalAllowed is the character that ends a reference without being
// part of it (the quote of a quoted value, ">" of an unquoted one), or eof.
func consumeCharacterReference(r *reader, additionalAllowed int, inAttribute bool) ([]uint16, bool) {
	if r.isEmpty() {
		return nil, false
	}
	c := r.current()
	if additionalAllowed != eof && c == additionalAllowed {
		return nil, false
	}
	switch c {
	case '\t', '\n', '\r', '\f', ' ', '<', '&':
		return nil, false
	}
	mark := r.pos
	if r.matchConsume("#") {
		hex := r.matchConsumeIgnoreCase("X")
		var digits []uint16
		if hex {
			digits = r.consumeWhile(func(c uint16) bool {
				return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
			})
		} else {
			digits = r.consumeWhile(func(c uint16) bool { return c >= '0' && c <= '9' })
		}
		if len(digits) == 0 {
			r.pos = mark
			return nil, false
		}
		r.matchConsume(";")
		base := 10
		if hex {
			base = 16
		}
		// Integer.valueOf: a value above 2^31-1 is -1 here.
		v := 0
		for _, d := range digits {
			n := int(d - '0')
			switch {
			case d >= 'a':
				n = int(d-'a') + 10
			case d >= 'A':
				n = int(d-'A') + 10
			}
			v = v*base + n
			if v > 0x7FFFFFFF {
				v = -1
				break
			}
		}
		switch {
		case v == -1 || v > 0x10FFFF:
			return []uint16{replacementChar}, true
		case v >= 0x80 && v < 0x80+len(win1252Extensions):
			v = int(win1252Extensions[v-0x80])
		}
		if v >= 0x10000 {
			return utf16.Encode([]rune{rune(v)}), true
		}
		return []uint16{uint16(v)}, true
	}
	initBase()
	nameUnits := r.consumeWhile(isLetterUnit)
	nameUnits = append(nameUnits, r.consumeWhile(func(c uint16) bool { return c >= '0' && c <= '9' })...)
	name := str(nameUnits)
	looksLegit := r.current() == ';'
	value, named := namedEntity(name)
	found := baseSet[name] || named && looksLegit
	if !found {
		r.pos = mark
		if inAttribute {
			return nil, false
		}
		prefix := ""
		for _, n := range baseSorted {
			if strings.HasPrefix(name, n) {
				prefix = n
				break
			}
		}
		if prefix == "" {
			return nil, false
		}
		r.pos += len(prefix)
		name = prefix
		value, _ = namedEntity(name)
	}
	if inAttribute && (r.matchesASCIIAlpha() || r.matchesDigit() || r.current() == '=' || r.current() == '-' || r.current() == '_') {
		r.pos = mark
		return nil, false
	}
	r.matchConsume(";")
	return utf16Of(value), true
}

// decodeText decodes the character references of character data as the
// Data state does.
func decodeText(units []uint16) string {
	if !containsUnit(units, '&') {
		return str(units)
	}
	r := &reader{src: units}
	var out []uint16
	for !r.isEmpty() {
		c := r.consume()
		if c != '&' {
			out = append(out, uint16(c))
			continue
		}
		if ref, ok := consumeCharacterReference(r, eof, false); ok {
			out = append(out, ref...)
		} else {
			out = append(out, '&')
		}
	}
	return str(out)
}

func containsUnit(units []uint16, u uint16) bool {
	for _, c := range units {
		if c == u {
			return true
		}
	}
	return false
}
