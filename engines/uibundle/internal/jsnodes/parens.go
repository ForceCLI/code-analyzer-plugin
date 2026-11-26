package jsnodes

import (
	"unicode"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/parser"
)

// esbuild locates a call, member access or assignment at the location of
// its leftmost operand, and an operand in parentheses at the expression
// inside them.  Babel starts such a node at the opening parenthesis, as in
// "(function () {})()" or "(0, f.g)(x)".  esbuild's AST does not record
// parentheses, so the walker finds them in the source: an operand is in
// parentheses when "(" is the character before it and ")" the character
// after it, apart from white space and comments.  Both characters then
// belong to one pair, because the operand is balanced and the node that
// contains it continues after it.  The end of an operand includes the
// parentheses around its last operand, as in "a || (b = c)".
//
// The end of an operand is known only for some expression types; for the
// others no parentheses are found.

// startKey identifies an expression: esbuild shares the data of some
// expressions between occurrences.
type startKey struct {
	data any
	loc  int32
}

// start returns the Babel start of an expression: its own location, or for
// the node types that start with an operand, the start of that operand
// including its parentheses.
func (w *walker) start(e parser.Expr) int32 {
	key := startKey{e.Data, e.Loc.Start}
	if s, ok := w.starts[key]; ok {
		return s
	}
	s := e.Loc.Start
	switch d := e.Data.(type) {
	case *parser.ECall:
		s = w.outerStart(d.Target)
	case *parser.EDot:
		s = w.outerStartBefore(d.Target, w.memberBoundary(d.NameLoc.Start))
	case *parser.EIndex:
		s = w.outerStartBefore(d.Target, w.memberBoundary(d.Index.Loc.Start))
	case *parser.EBinary:
		s = w.outerStart(d.Left)
	case *parser.EIf:
		s = w.outerStart(d.Test)
	case *parser.ETemplate:
		if d.TagOrNil.Data != nil {
			s = w.outerStartBefore(d.TagOrNil, int(d.HeadLoc.Start))
		}
	}
	if w.starts == nil {
		w.starts = map[startKey]int32{}
	}
	w.starts[key] = s
	return s
}

// outerStart returns the start of operand including the parentheses
// around it.
func (w *walker) outerStart(operand parser.Expr) int32 {
	start, _, _ := w.outerSpan(operand)
	return int32(start)
}

// outerSpan returns the start and end of e including the parentheses
// around it, which are found from the end of e where it is known.
func (w *walker) outerSpan(e parser.Expr) (int, int, bool) {
	start := int(w.start(e))
	end, ok := w.end(e)
	if !ok {
		return start, 0, false
	}
	code := w.ps.code
	for {
		before := skipTriviaBackward(code, start)
		after := skipTrivia(code, end)
		if before == 0 || code[before-1] != '(' || after >= len(code) || code[after] != ')' {
			return start, end, true
		}
		start, end = before-1, after+1
	}
}

// outerEnd returns the end of e including the parentheses around it.
func (w *walker) outerEnd(e parser.Expr) (int, bool) {
	_, end, ok := w.outerSpan(e)
	return end, ok
}

// outerStartBefore returns the start of operand including the parentheses
// around it, for an operand followed by the token at boundary, such as
// the "." of a member access.  The end of the operand is used where it is
// known.  Otherwise, for a string or template literal, which cannot end
// with ")", each ")" before the boundary closes a pair around it; esbuild
// folds a concatenation of string literals, as in ("a" + "b").split(""),
// into one literal whose end is not in the source.
func (w *walker) outerStartBefore(operand parser.Expr, boundary int) int32 {
	start := int(w.start(operand))
	if outer := int(w.outerStart(operand)); outer != start {
		return int32(outer)
	}
	if boundary <= start {
		return int32(start)
	}
	// The end of the operand is unknown, or it is followed by text esbuild
	// does not keep, such as a TypeScript "as T" in "(x as T).y".  A ")"
	// before the boundary then closes a pair around the operand, unless
	// it closes the operand's own arguments.
	code := w.ps.code
	right := skipTriviaBackward(code, boundary) - 1
	if right <= start || code[right] != ')' || w.endsWithOwnParen(operand, right) {
		return int32(start)
	}
	left := skipTriviaBackward(code, start) - 1
	if left < 0 || code[left] != '(' {
		return int32(start)
	}
	start, right = left, skipTriviaBackward(code, right)-1
	// Further pairs are certain only for an operand that cannot end with
	// a parenthesis of its own.
	switch operand.Data.(type) {
	case *parser.EString, *parser.ETemplate, *parser.EIdentifier, *parser.EDot, *parser.EIndex:
		for right > start && code[right] == ')' {
			left := skipTriviaBackward(code, start) - 1
			if left < 0 || code[left] != '(' {
				break
			}
			start, right = left, skipTriviaBackward(code, right)-1
		}
	}
	return int32(start)
}

// endsWithOwnParen reports whether the ")" at right closes operand's own
// arguments.
func (w *walker) endsWithOwnParen(operand parser.Expr, right int) bool {
	switch d := operand.Data.(type) {
	case *parser.ECall:
		return int(d.CloseParenLoc.Start) == right
	case *parser.ENew:
		return int(d.CloseParenLoc.Start) == right
	case *parser.EImportCall:
		return int(d.CloseParenLoc.Start) == right
	case *parser.ERequireString:
		return int(d.CloseParenLoc.Start) == right
	case *parser.ERequireResolveString:
		return int(d.CloseParenLoc.Start) == right
	case *parser.EImportString:
		return int(d.CloseParenLoc.Start) == right
	}
	return false
}

// memberBoundary returns the offset of the ".", "?." or "[" before the
// property of a member access at property.
func (w *walker) memberBoundary(property int32) int {
	code := w.ps.code
	i := skipTriviaBackward(code, int(property)) - 1
	if i < 0 {
		return int(property)
	}
	if code[i] == '[' {
		j := skipTriviaBackward(code, i) - 1
		if j >= 1 && code[j] == '.' && code[j-1] == '?' {
			return j - 1
		}
		return i
	}
	if code[i] == '.' {
		if i >= 1 && code[i-1] == '?' {
			return i - 1
		}
		return i
	}
	return int(property)
}

// end returns the offset after an expression, when esbuild's AST records
// it or the source shows it.
func (w *walker) end(e parser.Expr) (int, bool) {
	code := w.ps.code
	switch d := e.Data.(type) {
	case *parser.EIdentifier, *parser.EImportIdentifier:
		return scanIdentifier(code, int(e.Loc.Start))
	case *parser.EDot:
		return scanIdentifier(code, int(d.NameLoc.Start))
	case *parser.EIndex:
		return closing(d.CloseBracketLoc, ']', code)
	case *parser.ECall:
		return closing(d.CloseParenLoc, ')', code)
	case *parser.ENew:
		if end, ok := closing(d.CloseParenLoc, ')', code); ok && end > int(e.Loc.Start) {
			return end, true
		}
		return w.end(d.Target)
	case *parser.EImportCall:
		return closing(d.CloseParenLoc, ')', code)
	case *parser.ERequireString:
		return closing(d.CloseParenLoc, ')', code)
	case *parser.EFunction:
		return closing(d.Fn.Body.Block.CloseBraceLoc, '}', code)
	case *parser.EClass:
		return closing(d.Class.CloseBraceLoc, '}', code)
	case *parser.EObject:
		return closing(d.CloseBraceLoc, '}', code)
	case *parser.EArray:
		return closing(d.CloseBracketLoc, ']', code)
	case *parser.EArrow:
		if d.PreferExpr && len(d.Body.Block.Stmts) == 1 {
			if ret, ok := d.Body.Block.Stmts[0].Data.(*parser.SReturn); ok && ret.ValueOrNil.Data != nil {
				return w.outerEnd(ret.ValueOrNil)
			}
		}
		return closing(d.Body.Block.CloseBraceLoc, '}', code)
	case *parser.EBinary:
		return w.outerEnd(d.Right)
	case *parser.EIf:
		return w.outerEnd(d.No)
	case *parser.EAwait:
		return w.outerEnd(d.Value)
	case *parser.EYield:
		if d.ValueOrNil.Data != nil {
			return w.outerEnd(d.ValueOrNil)
		}
	case *parser.EUnary:
		if d.Value.Loc.Start > e.Loc.Start {
			return w.outerEnd(d.Value)
		}
		// A postfix "++" or "--".
		if end, ok := w.outerEnd(d.Value); ok {
			i := skipTrivia(code, end)
			if i+1 < len(code) && (code[i:i+2] == "++" || code[i:i+2] == "--") {
				return i + 2, true
			}
		}
	case *parser.ENumber:
		i := int(e.Loc.Start)
		for i < len(code) && (isIdentifierByte(code[i]) || code[i] == '.') {
			i++
		}
		return i, i > int(e.Loc.Start)
	case *parser.EString:
		// esbuild folds "a" + "b" into one string, whose end is then not
		// the end of the first literal.
		end, ok := scanString(code, int(e.Loc.Start))
		if ok {
			if i := skipTrivia(code, end); i < len(code) && code[i] == '+' {
				return 0, false
			}
		}
		return end, ok
	}
	if i := int(e.Loc.Start); i < len(code) && code[i] == '/' {
		return scanRegExp(code, i)
	}
	// Keywords such as this, super, null, true and false.
	if i := int(e.Loc.Start); i < len(code) && isIdentifierByte(code[i]) {
		return scanIdentifier(code, i)
	}
	return 0, false
}

// scanString returns the end of the quoted string literal at i.
func scanString(code string, i int) (int, bool) {
	if i >= len(code) || (code[i] != '"' && code[i] != '\'') {
		return 0, false
	}
	quote := code[i]
	for i++; i < len(code); i++ {
		switch code[i] {
		case '\\':
			i++
		case quote:
			return i + 1, true
		case '\n', '\r':
			return 0, false
		}
	}
	return 0, false
}

func closing(loc parser.Loc, c byte, code string) (int, bool) {
	i := int(loc.Start)
	if i <= 0 || i >= len(code) || code[i] != c {
		return 0, false
	}
	return i + 1, true
}

func isIdentifierByte(c byte) bool {
	return c == '$' || c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// scanIdentifier returns the end of the identifier or keyword at i.
func scanIdentifier(code string, i int) (int, bool) {
	start := i
	for i < len(code) {
		c := code[i]
		if c < utf8.RuneSelf {
			if !isIdentifierByte(c) && c != '#' {
				break
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(code[i:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.In(r, unicode.Mn, unicode.Mc, unicode.Pc) && r != 0x200C && r != 0x200D {
			break
		}
		i += size
	}
	return i, i > start
}

// skipTriviaBackward returns the offset after the last character before i
// that is not white space or part of a block comment.  Line comments are
// not recognized backwards.
func skipTriviaBackward(code string, i int) int {
	for i > 0 {
		c := code[i-1]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f':
			i--
		case c == '/' && i >= 2 && code[i-2] == '*':
			open := lastIndexBefore(code, "/*", i-2)
			if open < 0 {
				return i
			}
			i = open
		default:
			return i
		}
	}
	return i
}

func lastIndexBefore(s, sub string, before int) int {
	for i := before - len(sub); i >= 0; i-- {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// scanRegExp returns the end of the regular expression literal at i,
// including its flags.
func scanRegExp(code string, i int) (int, bool) {
	inClass := false
	for i++; i < len(code); i++ {
		switch c := code[i]; {
		case c == '\\':
			i++
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			i++
			for i < len(code) && isIdentifierByte(code[i]) {
				i++
			}
			return i, true
		case c == '\n' || c == '\r':
			return 0, false
		}
	}
	return 0, false
}
