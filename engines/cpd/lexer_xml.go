package cpd

import (
	"strings"
	"unicode/utf8"
)

// xmlLexer is XmlCpdLexer: the tokens of PMD's ANTLR lexer XMLLexer.g4
// (pmd-xml 7.29.0, from the XML lexer of the ANTLR 4 reference; the
// grammar's BSD license is in licenses/LICENSE-xmllexer), all of which are
// on the default channel, read as AntlrCpdLexer reads them.
//
// The grammar has three modes.  The default mode reads the text outside
// tags:
//
//	COMMENT      '<!--' .*? '-->'
//	CDATA        '<![CDATA[' .*? ']]>'
//	DTD          '<!' .*? '>'                skipped
//	EntityRef    '&' Name ';'
//	CharRef      '&#' DIGIT+ ';' | '&#x' HEXDIGIT+ ';'
//	SEA_WS       (' ' | '\t' | '\r'? '\n')+
//	OPEN         '<'                         enters INSIDE
//	XMLDeclOpen  '<?xml' S                   enters INSIDE
//	SPECIAL_OPEN '<?' Name                   continues in PROC_INSTR
//	TEXT         ~[<&]+
//
// INSIDE reads the inside of a tag:
//
//	CLOSE        '>'                         returns to the default mode
//	SPECIAL_CLOSE '?>'                       returns to the default mode
//	SLASH_CLOSE  '/>'                        returns to the default mode
//	SLASH        '/'
//	EQUALS       '='
//	STRING       '"' ~[<"]* '"' | '\'' ~[<']* '\''
//	Name         NameStartChar NameChar*
//	S            [ \t\r\n]                   skipped
//
// PROC_INSTR reads a processing instruction to its end: PI ('?>', returns
// to the default mode) or IGNORE (any character), both of which add to the
// token that SPECIAL_OPEN started.
//
// ANTLR's lexer takes the longest match of the rules of the current mode,
// and of matches of equal length the rule that comes first; a rule with
// ".*?" ends at the first text that completes it.  When no rule matches,
// the error listener of PMD's AntlrTokenManager ends the file with a
// LexException: "token recognition error at: '<text>'", where the text
// runs from the start of the token to the character at which the last
// rule that could still match failed (or to the end of the file), at the
// line and column (in code points) of the token's start.  A processing
// instruction that is not closed before the end of the file becomes the
// EOF token, which CPD does not record.
//
// The text is the document's text, without a byte order mark and with
// line breaks normalized to "\n", as AntlrCpdLexer reads it.
type xmlLexer struct{}

func (xmlLexer) tokenize(doc *document, f *tokenFactory) error {
	text := doc.text
	emit := func(start, end int) {
		bl, bc, el, ec := doc.antlrLocation(doc.utf16FromByte(start), doc.utf16FromByte(end))
		f.recordToken(text[start:end], bl, bc, el, ec)
	}
	inside := false
	for p := 0; p < len(text); {
		if inside {
			n, skip, closes, live := xmlInsideToken(text, p)
			if n == 0 {
				return xmlRecognitionError(doc, p, live)
			}
			if !skip {
				emit(p, p+n)
			}
			if closes {
				inside = false
			}
			p += n
			continue
		}
		switch text[p] {
		case '<':
			n, rule := xmlMarkupToken(text, p)
			switch rule {
			case xmlDTD:
			case xmlOpen, xmlDeclOpen:
				emit(p, p+n)
				inside = true
			case xmlSpecialOpen:
				end := strings.Index(text[p+n:], "?>")
				if end < 0 {
					return nil
				}
				n += end + 2
				emit(p, p+n)
			default:
				emit(p, p+n)
			}
			p += n
		case '&':
			n, live := xmlReference(text, p)
			if n == 0 {
				return xmlRecognitionError(doc, p, live)
			}
			emit(p, p+n)
			p += n
		default:
			// SEA_WS and TEXT: TEXT takes the whole run of characters
			// other than '<' and '&', and SEA_WS, which comes first, takes
			// a run of the same length when the run is white space.
			// Either way the token is the run.
			n := strings.IndexAny(text[p:], "<&")
			if n < 0 {
				n = len(text) - p
			}
			emit(p, p+n)
			p += n
		}
	}
	return nil
}

// The rules of the default mode that start with '<', in the order of the
// grammar.
const (
	xmlComment = iota
	xmlCDATA
	xmlDTD
	xmlOpen
	xmlDeclOpen
	xmlSpecialOpen
)

// xmlMarkupToken returns the length and rule of the token at text[p] ==
// '<' in the default mode: the longest match, and of matches of equal
// length the rule that comes first.  OPEN always matches.
func xmlMarkupToken(text string, p int) (n, rule int) {
	rest := text[p:]
	n, rule = 1, xmlOpen
	consider := func(length, r int) {
		if length > n || length == n && r < rule {
			n, rule = length, r
		}
	}
	// lazy is the length of a rule '<prefix' .*? 'suffix'.
	lazy := func(prefix, suffix string) int {
		if !strings.HasPrefix(rest, prefix) {
			return 0
		}
		i := strings.Index(rest[len(prefix):], suffix)
		if i < 0 {
			return 0
		}
		return len(prefix) + i + len(suffix)
	}
	consider(lazy("<!--", "-->"), xmlComment)
	consider(lazy("<![CDATA[", "]]>"), xmlCDATA)
	consider(lazy("<!", ">"), xmlDTD)
	if strings.HasPrefix(rest, "<?") {
		if len(rest) > 5 && rest[:5] == "<?xml" && isXMLSpace(rest[5]) {
			consider(6, xmlDeclOpen)
		}
		if name := xmlNameLength(rest, 2); name > 0 {
			consider(2+name, xmlSpecialOpen)
		}
	}
	return n, rule
}

// xmlInsideToken reads the token at p in the mode INSIDE: its length, and
// whether it is skipped (S) and whether it returns to the default mode.
// When no rule matches, n is 0 and live is the number of bytes that the
// rules matched before the character at which they failed.
func xmlInsideToken(text string, p int) (n int, skip, closes bool, live int) {
	next := byte(0)
	if p+1 < len(text) {
		next = text[p+1]
	}
	switch c := text[p]; c {
	case '>':
		return 1, false, true, 0
	case '?':
		if next == '>' {
			return 2, false, true, 0
		}
		return 0, false, false, 1
	case '/':
		if next == '>' {
			return 2, false, true, 0
		}
		return 1, false, false, 0
	case '=':
		return 1, false, false, 0
	case '"', '\'':
		for j := p + 1; j < len(text); j++ {
			switch text[j] {
			case c:
				return j + 1 - p, false, false, 0
			case '<':
				return 0, false, false, j - p
			}
		}
		return 0, false, false, len(text) - p
	case ' ', '\t', '\r', '\n':
		return 1, true, false, 0
	}
	if name := xmlNameLength(text, p); name > 0 {
		return name, false, false, 0
	}
	return 0, false, false, 0
}

// xmlReference returns the length of the EntityRef or CharRef at
// text[p] == '&', or 0 and the number of bytes that the two rules matched
// before the character at which they failed.
func xmlReference(text string, p int) (n, live int) {
	live = 1
	// EntityRef: '&' Name ';'
	if name := xmlNameLength(text, p+1); name > 0 {
		j := p + 1 + name
		if j < len(text) && text[j] == ';' {
			return j + 1 - p, 0
		}
		live = j - p
	}
	// CharRef: '&#' DIGIT+ ';' | '&#x' HEXDIGIT+ ';'
	if p+1 < len(text) && text[p+1] == '#' {
		live = max(live, 2)
		for _, alt := range []struct {
			prefix int
			digit  func(byte) bool
		}{{2, isDigit}, {3, isHexDigit}} {
			if alt.prefix == 3 && (p+2 >= len(text) || text[p+2] != 'x') {
				continue
			}
			j := p + alt.prefix
			for j < len(text) && alt.digit(text[j]) {
				j++
			}
			if j > p+alt.prefix && j < len(text) && text[j] == ';' {
				return j + 1 - p, 0
			}
			live = max(live, j-p)
		}
	}
	return 0, live
}

// xmlNameLength returns the length in bytes of the Name at text[p], or 0.
func xmlNameLength(text string, p int) int {
	if p >= len(text) {
		return 0
	}
	r, size := utf8.DecodeRuneInString(text[p:])
	if !isXMLNameStartChar(r) {
		return 0
	}
	j := p + size
	for j < len(text) {
		r, size := utf8.DecodeRuneInString(text[j:])
		if !isXMLNameChar(r) {
			break
		}
		j += size
	}
	return j - p
}

// xmlRecognitionError is the LexException of a token at the byte offset
// start that no rule matches: the text from start to the character after
// the live bytes that the rules matched, at the line and column (in code
// points, as ANTLR counts them) of start.
func xmlRecognitionError(doc *document, start, live int) error {
	end := start + live
	if end < len(doc.text) {
		_, size := utf8.DecodeRuneInString(doc.text[end:])
		end += size
	}
	line := 1 + strings.Count(doc.text[:start], "\n")
	lineStart := strings.LastIndexByte(doc.text[:start], '\n') + 1
	column := 1 + utf8.RuneCountInString(doc.text[lineStart:start])
	return &lexError{line: line, column: column,
		message: "token recognition error at: '" + errorDisplay(doc.text[start:end]) + "'"}
}

func isXMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

// isXMLNameStartChar is XMLLexer's NameStartChar.
func isXMLNameStartChar(r rune) bool {
	switch {
	case r == ':' || r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
		return true
	case r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6, r >= 0xF8 && r <= 0x2FF,
		r >= 0x370 && r <= 0x37D, r >= 0x37F && r <= 0x1FFF, r >= 0x200C && r <= 0x200D,
		r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF, r >= 0x3001 && r <= 0xD7FF,
		r >= 0xF900 && r <= 0xFDCF, r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000 && r <= 0xEFFFF:
		return true
	}
	return false
}

// isXMLNameChar is XMLLexer's NameChar.
func isXMLNameChar(r rune) bool {
	return isXMLNameStartChar(r) || r == '-' || r == '.' || r >= '0' && r <= '9' || r == 0xB7 ||
		r >= 0x300 && r <= 0x36F || r >= 0x203F && r <= 0x2040
}
