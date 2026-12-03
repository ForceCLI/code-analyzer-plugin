package cpd

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// apexLexer is ApexCpdLexer: the tokens of the default channel of
// apex-parser 5.3.0's ApexLexer, read through a case-insensitive input
// stream, with lower case images, after BaseTokenFilter.
//
// apexfmt's lexer (github.com/octoberswimmer/apexfmt/parser) is generated
// from a grammar derived from apex-parser's.  It produces the same tokens
// except in four places, which the lexer corrects:
//
//   - apexfmt has '%' and '%=' tokens; ApexLexer has no rule for '%' and
//     fails with "token recognition error at: '%'".
//   - apexfmt's text block accepts a backslash before any character;
//     ApexLexer's multiline string accepts only its escape sequences, and
//     for a multiline string with another escape it reads an empty string
//     literal and then a string literal.
//   - apexfmt accepts the escape \s in string literals; ApexLexer fails.
//   - apexfmt reads the NUL character as white space; ApexLexer fails.
//
// ANTLR's Java runtime gives token offsets in code points, which PMD uses
// as offsets in UTF-16 code units; the port converts them, so that the
// locations after a character outside the Basic Multilingual Plane are
// those of the source (see PORT_NOTES.md).
type apexLexer struct{}

// apexErrorListener keeps the first error of the lexer: the rune offset
// of the start of the token and the end of the text it reports.
type apexErrorListener struct {
	*antlr.DefaultErrorListener
	failed      bool
	start, stop int
}

func (l *apexErrorListener) SyntaxError(recognizer antlr.Recognizer, _ any, _, _ int, _ string, _ antlr.RecognitionException) {
	if l.failed {
		return
	}
	// The runtime reports lexer errors with its BaseLexer.
	lexer, ok := recognizer.(*antlr.BaseLexer)
	if !ok {
		return
	}
	l.failed = true
	l.start = lexer.TokenStartCharIndex
	l.stop = lexer.GetInputStream().Index()
}

func (apexLexer) tokenize(doc *document, f *tokenFactory) error {
	runes := []rune(doc.text)
	filter := &suppressionFilter{}
	var comments []string
	// lexError gives the error of ApexLexer for the text from start to
	// stop (rune offsets, stop inclusive).
	lexErr := func(start, stop int) error {
		line, column := 1, 1
		for i := 0; i < start; i++ {
			if runes[i] == '\n' {
				line, column = line+1, 1
			} else {
				column++
			}
		}
		stop = min(stop, len(runes)-1)
		text := ""
		if stop >= start {
			text = string(runes[start : stop+1])
		}
		return &lexError{line: line, column: column, message: "token recognition error at: '" + errorDisplay(text) + "'"}
	}
	record := func(image string, start, stop int) {
		if filter.keep(comments) {
			bl, bc, el, ec := doc.antlrLocation(doc.utf16FromRune(start), doc.utf16FromRune(stop+1))
			f.recordToken(javaLowerCase(image), bl, bc, el, ec)
		}
		comments = comments[:0]
	}

	base := 0
	for {
		input := antlr.NewInputStream(string(runes[base:]))
		lexer, release := parser.NewApexLexerWithPrivateATN(input)
		listener := &apexErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
		lexer.RemoveErrorListeners()
		lexer.AddErrorListener(listener)
		restart := -1
		var err error
		for {
			token := lexer.NextToken()
			if listener.failed {
				err = lexErr(base+listener.start, base+listener.stop)
				break
			}
			if token.GetTokenType() == antlr.TokenEOF {
				break
			}
			start, stop := base+token.GetStart(), base+token.GetStop()
			text := string(runes[start : stop+1])
			switch token.GetTokenType() {
			case parser.ApexLexerMOD, parser.ApexLexerMOD_ASSIGN:
				err = lexErr(start, start)
			case parser.ApexLexerTextBlockLiteral:
				if summit.InvalidMultilineEscape(text) >= 0 {
					record("''", start, start+1)
					restart = start + 2
				}
			case parser.ApexLexerStringLiteral:
				if i := invalidApexEscape(text); i >= 0 {
					err = lexErr(start, start+i)
				}
			case parser.ApexLexerWS:
				if i := strings.IndexRune(text, 0); i >= 0 {
					nul := start + len([]rune(text[:i]))
					err = lexErr(nul, nul)
				}
			}
			if err != nil || restart >= 0 {
				break
			}
			if token.GetChannel() != antlr.TokenDefaultChannel {
				if token.GetChannel() == parser.ApexLexerCOMMENT_CHANNEL {
					comments = append(comments, text)
				}
				continue
			}
			record(text, start, stop)
		}
		release()
		if err != nil {
			return err
		}
		if restart < 0 {
			return nil
		}
		base = restart
	}
}

// invalidApexEscape returns the rune index of the character after the
// first backslash of a string literal that ApexLexer's EscapeSequence does
// not accept (\s, which apexfmt accepts), or -1.
func invalidApexEscape(literal string) int {
	runes := []rune(literal)
	for i := 0; i < len(runes)-1; i++ {
		if runes[i] != '\\' {
			continue
		}
		switch runes[i+1] {
		case 's', 'S':
			return i + 1
		}
		i++
	}
	return -1
}
