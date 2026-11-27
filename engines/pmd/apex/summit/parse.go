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

func parseSLL(engine *parser.ParserEngine, stream *antlr.CommonTokenStream) (tree parser.ICompilationUnitContext, ok bool) {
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
	return p.CompilationUnit(), true
}

// Result holds a translated compilation unit and the token stream it was
// parsed from, including the hidden whitespace and comment tokens.
type Result struct {
	CompilationUnit *CompilationUnit
	Tokens          *antlr.CommonTokenStream
}

// ParseAndTranslate mirrors SummitAST.parseAndTranslate. It parses with
// apexfmt's grammar, first with SLL prediction and then, if that fails, with
// full LL prediction, as apexfmt does.
func ParseAndTranslate(name, text string) (*Result, error) {
	input := antlr.NewInputStream(text)
	lexer, release := parser.NewApexLexerWithPrivateATN(input)
	defer release()
	lexErrors := &syntaxErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(lexErrors)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	engine, releaseEngine := parser.AcquireParserEngine()
	defer releaseEngine()
	tree, ok := parseSLL(engine, stream)
	if !ok {
		stream.Seek(0)
		p := engine.NewApexParser(stream)
		parseErrors := &syntaxErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
		p.RemoveErrorListeners()
		p.AddErrorListener(parseErrors)
		tree = p.CompilationUnit()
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
// apex-parser 5.0.0's lexer does not, so that such files fail to parse as
// they do in PMD.
func checkApexParserTokens(stream *antlr.CommonTokenStream) error {
	for _, tok := range stream.GetAllTokens() {
		switch tok.GetTokenType() {
		case parser.ApexLexerMOD, parser.ApexLexerMOD_ASSIGN:
			return fmt.Errorf("Syntax error at %d:%d: token recognition error at: '%%'", tok.GetLine(), tok.GetColumn())
		case parser.ApexLexerTextBlockLiteral:
			return fmt.Errorf("Syntax error at %d:%d: token recognition error at: '''", tok.GetLine(), tok.GetColumn())
		}
	}
	return nil
}
