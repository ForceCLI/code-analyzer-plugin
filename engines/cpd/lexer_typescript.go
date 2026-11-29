package cpd

import "unicode/utf8"

// tsPunctuators are the punctuators of PMD's TypeScriptLexer.g4.
var tsPunctuators = setOf("[", "]", "(", ")", "{", "}", ";", ",", "=", "?", ":", "...", ".", "++", "--",
	"+", "-", "~", "!", "*", "/", "%", ">>", "<<", ">>>", "<", ">", "<=", ">=", "==", "!=", "===", "!==",
	"&", "^", "|", "&&", "||", "*=", "/=", "%=", "+=", "-=", "<<=", ">>=", ">>>=", "&=", "^=", "|=", "=>", "@")

// tsNumberLength is the longest match of TypeScriptLexer's DecimalLiteral,
// HexIntegerLiteral, OctalIntegerLiteral, OctalIntegerLiteral2 and
// BinaryIntegerLiteral.  OctalIntegerLiteral applies outside strict mode,
// which the port assumes everywhere.
func tsNumberLength(s string) int {
	best := max(prefixedLength(s, "xX", isHexDigit), prefixedLength(s, "oO", isOctalDigit),
		prefixedLength(s, "bB", func(b byte) bool { return b == '0' || b == '1' }))
	if len(s) > 1 && s[0] == '0' && isOctalDigit(s[1]) {
		best = max(best, countWhile(s, 1, isOctalDigit))
	}
	integer := 0
	switch {
	case len(s) > 0 && s[0] == '0':
		integer = 1
	case len(s) > 0 && s[0] >= '1' && s[0] <= '9':
		integer = countWhile(s, 1, isDigit)
	}
	if integer > 0 {
		best = max(best, integer+exponentLength(s[integer:]))
		if integer < len(s) && s[integer] == '.' {
			f := countWhile(s, integer+1, isDigit)
			best = max(best, f+exponentLength(s[f:]))
		}
	} else if len(s) > 1 && s[0] == '.' && isDigit(s[1]) {
		f := countWhile(s, 1, isDigit)
		best = max(best, f+exponentLength(s[f:]))
	}
	return best
}

// typescriptLexer is TypeScriptCpdLexer: the tokens of the default channel
// of PMD's ANTLR TypeScriptLexer, after BaseTokenFilter.  The rules of the
// grammar that the tokens follow:
//
//   - a template literal is a backquote token, one token for each
//     character of its text (a backslash and the character after it are
//     one token), "${" and "}" around each substitution, and a closing
//     backquote token;
//   - punctuators are those of the grammar ("?." is '?' and '.', "**" is
//     two '*');
//   - a number is a decimal, hexadecimal, octal or binary literal, and
//     the rest of it an identifier ("1_000" is "1" and "_000");
//   - the '#' of a private name is not a token (UnexpectedCharacter goes
//     to the grammar's ERROR channel).
type typescriptLexer struct{}

func (typescriptLexer) tokenize(doc *document, f *tokenFactory) error {
	tokens, comments, err := skyfireTokens(doc, true)
	if err != nil {
		return err
	}
	var protos []protoToken
	for _, t := range tokens {
		start, end := t.Range[0], t.Range[1]
		switch t.Type {
		case "Template":
			protos = append(protos, templateCharacterTokens(doc, t.Value, start, end)...)
		case "PrivateIdentifier":
			protos = append(protos, protoToken{kind: "Identifier", start: start + 1, end: end})
		default:
			protos = append(protos, protoToken{kind: t.Type, start: start, end: end})
		}
	}
	protos = splitPunctuators(doc, protos, tsPunctuators)
	protos = splitNumbers(doc, protos, tsNumberLength)

	filter := &suppressionFilter{}
	var pending []string
	ci := 0
	for _, t := range protos {
		for ci < len(comments) && comments[ci].Range[1] <= t.start {
			pending = append(pending, doc.slice(comments[ci].Range[0], comments[ci].Range[1]))
			ci++
		}
		if filter.keep(pending) {
			bl, bc, el, ec := doc.antlrLocation(t.start, t.end)
			f.recordToken(doc.slice(t.start, t.end), bl, bc, el, ec)
		}
		pending = pending[:0]
	}
	return nil
}

// templateCharacterTokens splits a part of a template literal into the
// tokens of TypeScriptLexer's TEMPLATE mode: the backquote or "}" that
// starts it, one token for each character, and "${" or the backquote that
// ends it.
func templateCharacterTokens(doc *document, value string, start, end int) []protoToken {
	text := doc.slice(start, end)
	var result []protoToken
	_, closes := templatePart(value)
	head := 1
	result = append(result, protoToken{kind: "Template", start: start, end: start + 1})
	tail := 1
	if !closes {
		tail = 2
	}
	body := text[head : len(text)-tail]
	pos := start + head
	for i := 0; i < len(body); {
		r, size := utf8.DecodeRuneInString(body[i:])
		n := utf16Len(r)
		if r == '\\' && i+size < len(body) {
			r2, size2 := utf8.DecodeRuneInString(body[i+size:])
			size += size2
			n += utf16Len(r2)
		}
		result = append(result, protoToken{kind: "TemplateAtom", start: pos, end: pos + n})
		pos += n
		i += size
	}
	result = append(result, protoToken{kind: "Template", start: end - tail, end: end})
	return result
}
