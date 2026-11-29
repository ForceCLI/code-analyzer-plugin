package js

import (
	"errors"
	"fmt"

	"github.com/octoberswimmer/skyfire/estree"
)

// Options configures Parse.
type Options struct {
	// RhinoQuirks reproduces the text regions and scopes of Rhino 1.7.15
	// that PORT_NOTES.md lists as upstream bugs not reproduced: the
	// regions of unary expressions, concise arrow functions, throw
	// statements, switch cases, catch blocks, do loops and tagged
	// templates, and the scopes of arrow functions, catch parameters and
	// destructured variables. It exists to compare the tree with PMD's;
	// the engine leaves it off.
	RhinoQuirks bool
}

// Tree is the result of Parse.
type Tree struct {
	Root *Node
	// Comments are all comments of the file in source order, as Rhino
	// records them (AstRoot.getComments).
	Comments []Comment
	// Module reports whether the file is an ECMAScript module: it has
	// import or export declarations.
	Module bool
}

// Comment is a comment of the file.
type Comment struct {
	// Line is the line on which the comment starts (Rhino's
	// Comment.getLineno).
	Line int
	// Text is the comment with its delimiters, as Comment.getValue
	// returns it.
	Text     string
	Pos, End int
}

// ParseError is a syntax error that skyfire reports for a file.
type ParseError struct {
	Message string
	// Line and Column are 1-based; the column counts UTF-16 code units.
	Line, Column int
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("SyntaxError at line %d, column %d: %s", e.Line, e.Column, e.Message)
}

// Parse builds PMD's tree for a JavaScript file. text is the file's text
// as PMD reads it; Parse normalizes it as PMD's TextDocument does.
//
// The file is parsed as a module, with JSX and decorators, as Code
// Analyzer's ESLint engine parses JavaScript files with
// @babel/eslint-parser. A file that is not a valid module is parsed again
// as a script, so that scripts using syntax that modules forbid (with
// statements, legacy octal literals, reserved words of strict mode) can be
// analyzed. When both fail, the error of the parse that read further into
// the file is returned.
func Parse(text string, opts Options) (*Tree, error) {
	text = NormalizeText(text)
	prog, err := estree.Parse(text, estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"})
	if err != nil {
		var scriptErr error
		prog, scriptErr = estree.Parse(text, estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "script"})
		if scriptErr != nil {
			return nil, parseError(laterError(err, scriptErr))
		}
	}
	b := newBuilder(text, prog, opts)
	root := b.build()
	return &Tree{Root: root, Comments: b.allComments(), Module: b.module}, nil
}

func laterError(moduleErr, scriptErr error) error {
	var m, s *estree.Error
	if errors.As(moduleErr, &m) && errors.As(scriptErr, &s) && s.Offset16 > m.Offset16 {
		return scriptErr
	}
	return moduleErr
}

func parseError(err error) error {
	var e *estree.Error
	if errors.As(err, &e) {
		return &ParseError{Message: e.Message, Line: e.Line, Column: e.Column16 + 1}
	}
	return &ParseError{Message: err.Error(), Line: 1, Column: 1}
}
