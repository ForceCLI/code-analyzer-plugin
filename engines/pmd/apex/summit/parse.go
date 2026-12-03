package summit

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"
)

// ParseError mirrors SummitAST.ParseException.
type ParseError struct {
	Name   string
	Errors []string
	Cause  error
}

func (e *ParseError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("Failed to translate %s: %v", e.Name, e.Cause)
	}
	return fmt.Sprintf("Failed to parse %s:\n%s", e.Name, strings.Join(e.Errors, "\n"))
}

func (e *ParseError) Unwrap() error { return e.Cause }

type syntaxErrorListener struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (l *syntaxErrorListener) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	l.errors = append(l.errors, fmt.Sprintf("Syntax error at %d:%d: %s", line, column, msg))
}

// errBail unwinds an SLL parse at its first syntax error.
type errBail struct{}

type bailErrorStrategy struct {
	*antlr.DefaultErrorStrategy
}

func (b *bailErrorStrategy) ReportError(antlr.Parser, antlr.RecognitionException) { panic(errBail{}) }
func (b *bailErrorStrategy) Recover(antlr.Parser, antlr.RecognitionException)     { panic(errBail{}) }
func (b *bailErrorStrategy) RecoverInline(antlr.Parser) antlr.Token               { panic(errBail{}) }
func (b *bailErrorStrategy) Sync(antlr.Parser)                                    {}

// compilationType mirrors SummitAST.CompilationType.
type compilationType int

const (
	compilationClass compilationType = iota
	compilationTrigger
	compilationAnonymousBlock
)

// determineCompilationType mirrors SummitAST.determineCompilationType: the
// type is that of the first class, enum, interface or trigger keyword before
// the first left brace, and anonymous Apex when there is none.
func determineCompilationType(stream *antlr.CommonTokenStream) compilationType {
	for _, tok := range stream.GetAllTokens() {
		switch tok.GetTokenType() {
		case parser.ApexLexerLBRACE, antlr.TokenEOF:
			return compilationAnonymousBlock
		case parser.ApexLexerCLASS, parser.ApexLexerENUM, parser.ApexLexerINTERFACE:
			return compilationClass
		case parser.ApexLexerTRIGGER:
			return compilationTrigger
		}
	}
	return compilationAnonymousBlock
}

func entryRule(typ compilationType) func(*parser.ApexParser) antlr.ParserRuleContext {
	if typ == compilationAnonymousBlock {
		return func(p *parser.ApexParser) antlr.ParserRuleContext { return p.AnonymousUnit() }
	}
	return func(p *parser.ApexParser) antlr.ParserRuleContext { return p.CompilationUnit() }
}

func parseSLL(engine *parser.ParserEngine, stream *antlr.CommonTokenStream, entry func(*parser.ApexParser) antlr.ParserRuleContext) (tree antlr.ParserRuleContext, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, bailed := r.(errBail); !bailed {
				panic(r)
			}
			tree, ok = nil, false
		}
	}()
	p := engine.NewApexParser(stream)
	p.RemoveErrorListeners()
	p.SetErrorHandler(&bailErrorStrategy{DefaultErrorStrategy: antlr.NewDefaultErrorStrategy()})
	p.GetInterpreter().SetPredictionMode(antlr.PredictionModeSLL)
	return entry(p), true
}

// Result holds a translated compilation unit and the token stream it was
// parsed from, including the hidden whitespace and comment tokens.
type Result struct {
	CompilationUnit *CompilationUnit
	Tokens          *antlr.CommonTokenStream
}

// ParseAndTranslate mirrors SummitAST.parseAndTranslate without a
// compilation type, as PMD calls it. It parses with apexfmt's grammar, first
// with SLL prediction and then, if that fails, with full LL prediction, as
// apexfmt does. apexfmt's compilationUnit rule also accepts a trigger.
func ParseAndTranslate(name, text string) (*Result, error) {
	input := antlr.NewInputStream(text)
	lexer, release := parser.NewApexLexerWithPrivateATN(input)
	defer release()
	lexErrors := &syntaxErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(lexErrors)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()
	entry := entryRule(determineCompilationType(stream))
	stream.Seek(0)

	engine, releaseEngine := parser.AcquireParserEngine()
	defer releaseEngine()
	tree, ok := parseSLL(engine, stream, entry)
	if !ok {
		stream.Seek(0)
		p := engine.NewApexParser(stream)
		parseErrors := &syntaxErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
		p.RemoveErrorListeners()
		p.AddErrorListener(parseErrors)
		tree = entry(p)
		if len(parseErrors.errors) > 0 || len(lexErrors.errors) > 0 {
			return nil, &ParseError{Name: name, Errors: append(lexErrors.errors, parseErrors.errors...)}
		}
	}
	if len(lexErrors.errors) > 0 {
		return nil, &ParseError{Name: name, Errors: lexErrors.errors}
	}
	stream.Fill()
	if err := checkApexParserTokens(stream); err != nil {
		return nil, &ParseError{Name: name, Errors: []string{err.Error()}}
	}
	t := &translator{file: name, tokens: stream}
	cu, err := t.translate(tree)
	if err != nil {
		return nil, &ParseError{Name: name, Cause: err}
	}
	return &Result{CompilationUnit: cu, Tokens: stream}, nil
}

// checkApexParserTokens rejects tokens that apexfmt's lexer accepts and
// apex-parser 5.3.0's lexer does not, so that such files fail to parse as
// they do in PMD.
func checkApexParserTokens(stream *antlr.CommonTokenStream) error {
	for _, tok := range stream.GetAllTokens() {
		switch tok.GetTokenType() {
		case parser.ApexLexerMOD, parser.ApexLexerMOD_ASSIGN:
			return fmt.Errorf("Syntax error at %d:%d: token recognition error at: '%%'", tok.GetLine(), tok.GetColumn())
		case parser.ApexLexerTextBlockLiteral:
			if bad := InvalidMultilineEscape(tok.GetText()); bad >= 0 {
				return fmt.Errorf("Syntax error at %d:%d: token recognition error at: '%s'", tok.GetLine(), tok.GetColumn(), tok.GetText()[:bad+2])
			}
		}
	}
	return nil
}

// InvalidMultilineEscape returns the offset of the first backslash in a
// multiline string literal that does not start an escape sequence of
// apex-parser's MultilineStringLiteral rule, or -1. apexfmt's TextBlockLiteral
// accepts a backslash before any character, including a line terminator;
// apex-parser accepts \b, \t, \n, \f, \r, \", \', \\ and \u
// followed by four hexadecimal digits, in either case.
func InvalidMultilineEscape(text string) int {
	body := text[3 : len(text)-3]
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			continue
		}
		if i+1 < len(body) {
			switch body[i+1] {
			case 'b', 't', 'n', 'f', 'r', 'B', 'T', 'N', 'F', 'R', '"', '\'', '\\':
				i++
				continue
			case 'u', 'U':
				if i+5 < len(body) && isHex(body[i+2]) && isHex(body[i+3]) && isHex(body[i+4]) && isHex(body[i+5]) {
					i += 5
					continue
				}
			}
		}
		return i + 3
	}
	return -1
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
