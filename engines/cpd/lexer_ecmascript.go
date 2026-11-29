package cpd

import (
	"strings"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/estree"
)

// This file and lexer_typescript.go build the token streams of CPD's
// JavaScript and TypeScript lexers from the tokens of skyfire's parser.
// skyfire reads the syntax of current JavaScript and TypeScript; the token
// boundaries of PMD's lexers differ from its tokens in punctuators,
// numbers and template literals, which are split or joined here as each
// lexer's rules give them.  Which '/' starts a regular expression is
// skyfire's decision (see PORT_NOTES.md).

// protoToken is a token of skyfire's list, or a part of one, with its
// UTF-16 range.
type protoToken struct {
	kind       string
	start, end int
}

// skyfireTokens parses the document with skyfire and returns its tokens
// and comments.  A JavaScript file is parsed as a module, and as a script
// when it is not a valid module.
func skyfireTokens(doc *document, typeScript bool) ([]estree.Token, []estree.Comment, error) {
	opts := estree.Options{TypeScript: typeScript, SourceType: "module"}
	if !typeScript {
		// Babel's options as Code Analyzer sets them read the decorators
		// of Lightning web components.
		opts.JSX, opts.Flavor = true, estree.FlavorBabel
	}
	prog, err := estree.Parse(doc.text, opts)
	if err != nil && !typeScript {
		opts.SourceType = "script"
		if p, scriptErr := estree.Parse(doc.text, opts); scriptErr == nil {
			prog, err = p, nil
		} else if tokens, comments, ok := skyfireExpressionTokens(doc, opts); ok {
			return tokens, comments, nil
		}
	}
	if err != nil {
		if e, ok := err.(*estree.Error); ok {
			return nil, nil, &lexError{line: max(e.Line, 1), column: e.Column16 + 1, message: e.Message}
		}
		return nil, nil, &lexError{line: 1, column: 1, message: err.Error()}
	}
	return prog.Tokens, prog.Comments, nil
}

// skyfireExpressionTokens parses the document as one expression, the form
// of Aura's library files (function() { ... } at the top level), which is
// not a valid program: the text is parsed in parentheses, and the tokens
// of the parentheses are left out.
func skyfireExpressionTokens(doc *document, opts estree.Options) ([]estree.Token, []estree.Comment, bool) {
	prog, err := estree.Parse("("+doc.text+"\n)", opts)
	if err != nil || len(prog.Tokens) < 2 {
		return nil, nil, false
	}
	tokens := prog.Tokens[1 : len(prog.Tokens)-1]
	for i := range tokens {
		tokens[i].Range[0]--
		tokens[i].Range[1]--
	}
	for i := range prog.Comments {
		prog.Comments[i].Range[0]--
		prog.Comments[i].Range[1]--
	}
	return tokens, prog.Comments, true
}

// slice returns the text of a UTF-16 range.
func (d *document) slice(start, end int) string {
	return d.text[d.byteFromUTF16(start):d.byteFromUTF16(end)]
}

// templatePart classifies a part of a template literal: whether it opens
// the literal (starts with a backquote) and whether it closes it (ends
// with one).
func templatePart(value string) (opens, closes bool) {
	opens = strings.HasPrefix(value, "`")
	closes = strings.HasSuffix(value, "`") && (len(value) > 1 || !opens)
	return opens, closes
}

// joinTemplates replaces the parts of each template literal and the
// tokens of its substitutions by one token from the opening to the closing
// backquote.
func joinTemplates(tokens []estree.Token) []protoToken {
	var result []protoToken
	depth := 0
	outerStart := 0
	for _, t := range tokens {
		start, end := t.Range[0], t.Range[1]
		if t.Type == "Template" {
			opens, closes := templatePart(t.Value)
			switch {
			case opens && closes:
				if depth == 0 {
					result = append(result, protoToken{kind: "Template", start: start, end: end})
				}
			case opens:
				if depth == 0 {
					outerStart = start
				}
				depth++
			case closes:
				depth--
				if depth == 0 {
					result = append(result, protoToken{kind: "Template", start: outerStart, end: end})
				}
			}
			continue
		}
		if depth == 0 {
			result = append(result, protoToken{kind: t.Type, start: start, end: end})
		}
	}
	return result
}

// splitPunctuators joins adjacent punctuators and splits each run by the
// longest match among the punctuators of a lexer.
func splitPunctuators(doc *document, tokens []protoToken, punctuators map[string]bool) []protoToken {
	var result []protoToken
	for i := 0; i < len(tokens); {
		if tokens[i].kind != "Punctuator" {
			result = append(result, tokens[i])
			i++
			continue
		}
		j := i + 1
		for j < len(tokens) && tokens[j].kind == "Punctuator" && tokens[j].start == tokens[j-1].end {
			j++
		}
		start, end := tokens[i].start, tokens[j-1].end
		text := doc.slice(start, end)
		for pos := 0; pos < len(text); {
			n := 1
			for l := min(4, len(text)-pos); l > 1; l-- {
				if punctuators[text[pos:pos+l]] {
					n = l
					break
				}
			}
			// Punctuators are ASCII, so byte and UTF-16 lengths are equal.
			result = append(result, protoToken{kind: "Punctuator", start: start + pos, end: start + pos + n})
			pos += n
		}
		i = j
	}
	return result
}

// splitNumbers splits each numeric literal into the tokens a lexer reads
// for its text: the longest number its rules match, then an identifier
// for the letters, digits and underscores that follow (a BigInt suffix,
// numeric separators, binary and octal prefixes the lexer does not know).
func splitNumbers(doc *document, tokens []protoToken, numberLength func(string) int) []protoToken {
	var result []protoToken
	for _, t := range tokens {
		if t.kind != "Numeric" {
			result = append(result, t)
			continue
		}
		text := doc.slice(t.start, t.end)
		for pos := 0; pos < len(text); {
			n := numberLength(text[pos:])
			kind := "Numeric"
			if n == 0 {
				n = identifierLength(text[pos:])
				kind = "Identifier"
			}
			if n == 0 {
				n = 1
				kind = "Punctuator"
			}
			result = append(result, protoToken{kind: kind, start: t.start + pos, end: t.start + pos + n})
			pos += n
		}
	}
	return result
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isHexDigit(b byte) bool {
	return isDigit(b) || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func isOctalDigit(b byte) bool { return b >= '0' && b <= '7' }

func countWhile(s string, from int, ok func(byte) bool) int {
	i := from
	for i < len(s) && ok(s[i]) {
		i++
	}
	return i
}

// exponentLength returns the length of an exponent part ([eE] [+-]?
// digits) at the start of s, or 0.
func exponentLength(s string) int {
	if len(s) == 0 || s[0] != 'e' && s[0] != 'E' {
		return 0
	}
	i := 1
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	j := countWhile(s, i, isDigit)
	if j == i {
		return 0
	}
	return j
}

// identifierLength returns the length of an ASCII identifier at the start
// of s, or 0.
func identifierLength(s string) int {
	isStart := func(b byte) bool { return b == '$' || b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
	if len(s) == 0 || !isStart(s[0]) {
		return 0
	}
	return countWhile(s, 1, func(b byte) bool { return isStart(b) || isDigit(b) })
}

// prefixedLength returns the length of '0', one of the prefix letters
// and at least one digit, or 0.
func prefixedLength(s string, letters string, ok func(byte) bool) int {
	if len(s) > 2 && s[0] == '0' && strings.IndexByte(letters, s[1]) >= 0 && ok(s[2]) {
		return countWhile(s, 2, ok)
	}
	return 0
}

// es5NumberLength is the longest match of Ecmascript5.jj's DECIMAL_LITERAL,
// HEX_LITERAL, OCTAL_LITERAL and FLOATING_POINT_LITERAL.
func es5NumberLength(s string) int {
	best := prefixedLength(s, "xX", isHexDigit)
	if len(s) > 0 && s[0] >= '1' && s[0] <= '9' {
		best = max(best, countWhile(s, 1, isDigit))
	}
	if len(s) > 0 && s[0] == '0' {
		best = max(best, countWhile(s, 1, isOctalDigit))
	}
	if d := countWhile(s, 0, isDigit); d > 0 {
		best = max(best, d+exponentLength(s[d:]))
		if d < len(s) && s[d] == '.' {
			f := countWhile(s, d+1, isDigit)
			best = max(best, f+exponentLength(s[f:]))
		}
	} else if len(s) > 1 && s[0] == '.' && isDigit(s[1]) {
		f := countWhile(s, 1, isDigit)
		best = max(best, f+exponentLength(s[f:]))
	}
	return best
}

// es5Punctuators are the separators, operators and '@' of Ecmascript5.jj.
var es5Punctuators = setOf("(", ")", "{", "}", "[", "]", ";", ",", ".", "=", ">", "<", "!", "~", "?", ":",
	"===", "!==", "==", "<=", ">=", "!=", "||", "&&", "++", "--", "+", "-", "*", "/", "&", "|", "^", "%",
	"<<", ">>", ">>>", "+=", "-=", "*=", "/=", "&=", "|=", "^=", "%=", "<<=", ">>=", ">>>=", "@")

func setOf(values ...string) map[string]bool {
	m := map[string]bool{}
	for _, v := range values {
		m[v] = true
	}
	return m
}

// es5NoEOLKeywords are the tokens after which Ecmascript5.jj enters its
// NOEOL state, where a line terminator is a token (NO_SKIP_EOL).
var es5NoEOLKeywords = setOf("break", "continue", "return", "throw", "let")

// ecmascriptLexer is EcmascriptCpdLexer: the tokens of PMD's JavaCC
// grammar Ecmascript5.jj, with line continuations removed from string
// literals, after BaseTokenFilter.  The rules of the grammar that the
// tokens follow:
//
//   - a template literal, with its substitutions, is one string literal;
//   - punctuators are those of ECMAScript 5 and '@' ("=>" is '=' and '>',
//     "?." is '?' and '.');
//   - a number is a decimal, hexadecimal, octal or floating point literal,
//     and the rest of it an identifier ("10n" is "10" and "n");
//   - after break, continue, return, throw and let, each line terminator
//     up to the next token is a token, unless a block comment ends that
//     state or a comment takes the line terminators that follow it;
//   - "++" and "--" directly after a line terminator start with it
//     (NL_INCR, NL_DECR).
type ecmascriptLexer struct{}

func (ecmascriptLexer) tokenize(doc *document, f *tokenFactory) error {
	tokens, comments, err := skyfireTokens(doc, false)
	if err != nil {
		return err
	}
	protos := joinTemplates(tokens)
	protos = splitPunctuators(doc, protos, es5Punctuators)
	protos = splitNumbers(doc, protos, es5NumberLength)

	filter := &suppressionFilter{}
	var pending []string
	record := func(image string, start, end int) {
		if filter.keep(pending) {
			bl, bc, el, ec := doc.location(start, end)
			f.recordToken(image, bl, bc, el, ec)
		}
		pending = pending[:0]
	}
	if quirks && strings.HasPrefix(doc.text, "#!") {
		return es5HashError(doc, comments[0].Range[0], "DEFAULT")
	}
	noEOL := false
	state := "DEFAULT"
	prevEnd := 0
	ci := 0
	for _, t := range protos {
		image := doc.slice(t.start, t.end)
		incr := t.kind == "Punctuator" && (image == "++" || image == "--")
		// The gap before the token holds white space, line terminators
		// and comments.  freeEOL is the byte offset of a line terminator
		// that ends the gap and is not taken by a comment, or -1.
		gapStart, gapEnd := doc.byteFromUTF16(prevEnd), doc.byteFromUTF16(t.start)
		freeEOL := -1
		for pos := gapStart; pos < gapEnd; {
			if ci < len(comments) && doc.byteFromUTF16(comments[ci].Range[0]) == pos {
				c := comments[ci]
				ci++
				pending = append(pending, doc.slice(c.Range[0], c.Range[1]))
				pos = doc.byteFromUTF16(c.Range[1])
				if c.Type == "Block" {
					noEOL = false
					state = "DEFAULT"
				}
				// A comment token takes the line terminators that
				// directly follow it.
				for pos < gapEnd {
					r, size := utf8.DecodeRuneInString(doc.text[pos:])
					if !isES5LineTerminator(r) {
						break
					}
					pos += size
				}
				continue
			}
			r, size := utf8.DecodeRuneInString(doc.text[pos:])
			if isES5LineTerminator(r) {
				if incr && pos+size == gapEnd {
					freeEOL = pos
				} else if noEOL {
					p := doc.utf16FromByte(pos)
					record(string(r), p, p+utf16Len(r))
				}
			}
			pos += size
		}
		for ci < len(comments) && comments[ci].Range[0] < t.end {
			// A comment in a substitution of a joined template literal.
			ci++
		}
		start := t.start
		if freeEOL >= 0 {
			start = doc.utf16FromByte(freeEOL)
			image = doc.text[freeEOL:gapEnd] + image
		}
		if quirks && t.kind == "PrivateIdentifier" {
			return es5HashError(doc, t.start, state)
		}
		switch t.kind {
		case "String", "Template":
			image = removeLineContinuations(image)
			noEOL = false
		case "RegularExpression":
			// The grammar's regular expression literal keeps the lexical
			// state.
		case "Keyword", "Identifier", "Boolean", "Null":
			noEOL = es5NoEOLKeywords[image]
		default:
			noEOL = false
		}
		state = es5StateAfter(t.kind, image, state)
		record(image, start, t.end)
		prevEnd = t.end
	}
	return nil
}

// es5Keywords are the reserved words and literals of Ecmascript5.jj,
// after which the lexer is in its DEFAULT state (or NOEOL).
var es5Keywords = setOf("break", "continue", "delete", "else", "for", "function", "if", "in", "new", "return",
	"this", "typeof", "var", "void", "while", "with", "case", "catch", "class", "const", "debugger", "default",
	"do", "enum", "export", "extends", "finally", "import", "super", "switch", "throw", "try", "instanceof",
	"true", "false", "null", "get", "set", "let")

// es5StateAfter is the lexical state of Ecmascript5.jj after a token, for
// the message of the errors that quirks reproduces.
func es5StateAfter(kind, image, state string) string {
	switch {
	case kind == "RegularExpression":
		return state
	case es5NoEOLKeywords[image] && kind != "String" && kind != "Template":
		return "NOEOL"
	case kind == "Numeric", kind == "String", kind == "Template", image == ")", image == "]":
		return "NOREGEXP"
	case kind == "Punctuator", es5Keywords[image]:
		return "DEFAULT"
	}
	return "NOREGEXP"
}

// es5HashError is the error of Ecmascript5.jj's token manager for the '#'
// of a private name or of a #! line, which it does not read.
func es5HashError(doc *document, offset int, state string) error {
	line, column := doc.lineColumn(offset, true)
	return &lexError{line: line, column: column, message: `"#" (35), after : "" (in lexical state ` + state + ")"}
}

func isES5LineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

func utf16Len(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// removeLineContinuations is EcmascriptCpdLexer.getImage for string
// literals: a backslash that is not preceded by a backslash and is
// followed by a line break is removed with the line break.
func removeLineContinuations(s string) string {
	if !strings.Contains(s, "\\\n") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '\n' && (i == 0 || s[i-1] != '\\') {
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
