// Package jsnodes parses JavaScript, TypeScript and JSX with skyfire, the
// public parser API of a fork of esbuild, and lists the nodes that
// source-content-verification counts under the names @babel/parser gives
// them, in the order @babel/traverse visits them.
//
// esbuild's AST is not Babel's: it has no nodes for TypeScript types,
// runs its visit pass (which strips TypeScript syntax and lowers enums and
// namespaces) before returning, and records one location per node.  The
// mapping below covers the node types the engine counts; the package
// documentation of the engine lists the known differences.
package jsnodes

import (
	"sort"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/parser"
)

// Node is a node with its Babel type.  Start is the offset in UTF-16 code
// units; Line is 1-based and Column is the 0-based column in UTF-16 code
// units, as in Babel's node.start and node.loc.start.
type Node struct {
	Type   string
	Start  int
	Line   int
	Column int
}

// Error is a parse error reported by skyfire.
type Error struct {
	Message string
}

func (e *Error) Error() string {
	return e.Message
}

// Parse parses code with TypeScript and JSX enabled, as the engine's Babel
// options do, and returns the nodes of the types Babel's traversal would
// visit that this package maps.
func Parse(code string) (nodes []Node, err error) {
	defer func() {
		if r := recover(); r != nil {
			nodes, err = nil, &Error{Message: "skyfire panicked while parsing"}
		}
	}()
	result, parseErr := parser.Parse(code, parser.Options{TypeScript: true, JSX: true, PreserveUnusedImports: true})
	if e, ok := parseErr.(*parser.Error); ok && e.Message == `The character ">" is not valid inside a JSX element` {
		// With JSX enabled, esbuild reads a generic arrow function written
		// as "<T>(x) => x" as a JSX element and fails at the "=>".  Babel
		// parses it by falling back from JSX to a TypeScript generic
		// arrow function.  Babel has no such fallback for a type assertion
		// "<T>x", so other JSX errors are not retried.
		if retry, retryErr := parser.Parse(code, parser.Options{TypeScript: true, PreserveUnusedImports: true}); retryErr == nil {
			result, parseErr = retry, nil
		}
	}
	if parseErr != nil {
		message := parseErr.Error()
		if e, ok := parseErr.(*parser.Error); ok && e.Line > 0 {
			ps := newPositions(code)
			line, column := e.Line, ps.utf16Column(e.Line, e.Column)
			message = formatError(e.Message, line, column)
		}
		return nil, &Error{Message: message}
	}
	w := &walker{ps: newPositions(code), ast: &result.AST}
	var stmts []parser.Stmt
	for _, part := range result.AST.Parts {
		stmts = append(stmts, part.Stmts...)
	}
	w.stmts(stmts)
	return w.out, nil
}

func formatError(message string, line, column int) string {
	return message + " (" + itoa(line) + ":" + itoa(column) + ")"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// positions converts the byte offsets of esbuild locations to Babel's
// UTF-16 offsets, lines and columns.
type positions struct {
	code string
	// lineStarts holds the byte offset of the start of each line, with
	// "\r\n", "\r", "\n", U+2028 and U+2029 as line breaks.
	lineStarts []int
	ascii      bool
}

func newPositions(code string) *positions {
	ps := &positions{code: code, lineStarts: []int{0}, ascii: true}
	for i := 0; i < len(code); {
		c := code[i]
		if c >= utf8.RuneSelf {
			ps.ascii = false
			r, size := utf8.DecodeRuneInString(code[i:])
			if r == 0x2028 || r == 0x2029 {
				ps.lineStarts = append(ps.lineStarts, i+size)
			}
			i += size
			continue
		}
		switch c {
		case '\r':
			if i+1 < len(code) && code[i+1] == '\n' {
				i++
			}
			ps.lineStarts = append(ps.lineStarts, i+1)
		case '\n':
			ps.lineStarts = append(ps.lineStarts, i+1)
		}
		i++
	}
	return ps
}

// utf16Len returns the UTF-16 length of code[from:to].
func (ps *positions) utf16Len(from, to int) int {
	if ps.ascii {
		return to - from
	}
	n := 0
	for i := from; i < to; {
		r, size := utf8.DecodeRuneInString(ps.code[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}

// utf16Column converts a column in bytes on a 1-based line to UTF-16 code
// units.
func (ps *positions) utf16Column(line, byteColumn int) int {
	if line < 1 || line > len(ps.lineStarts) {
		return byteColumn
	}
	start := ps.lineStarts[line-1]
	return ps.utf16Len(start, min(start+byteColumn, len(ps.code)))
}

func (ps *positions) node(typ string, offset int) Node {
	offset = max(0, min(offset, len(ps.code)))
	line := sort.Search(len(ps.lineStarts), func(i int) bool { return ps.lineStarts[i] > offset }) - 1
	column := ps.utf16Len(ps.lineStarts[line], offset)
	return Node{Type: typ, Start: ps.utf16Len(0, offset), Line: line + 1, Column: column}
}

type walker struct {
	ps  *positions
	ast *parser.AST
	out []Node
	// starts caches the Babel start of expressions, keyed by their data.
	starts map[startKey]int32
	// utf16 caches UTF-16 offsets for non-ASCII code in increasing order.
	lastByte, lastUnit int
}

func (w *walker) emit(typ string, offset int32) {
	w.out = append(w.out, w.nodeAt(typ, int(offset)))
}

// nodeAt computes the position of a node, reusing the previous offset
// when nodes come in increasing order.
func (w *walker) nodeAt(typ string, offset int) Node {
	ps := w.ps
	if ps.ascii || offset < w.lastByte {
		return ps.node(typ, offset)
	}
	offset = max(0, min(offset, len(ps.code)))
	unit := w.lastUnit + ps.utf16Len(w.lastByte, offset)
	w.lastByte, w.lastUnit = offset, unit
	line := sort.Search(len(ps.lineStarts), func(i int) bool { return ps.lineStarts[i] > offset }) - 1
	return Node{Type: typ, Start: unit, Line: line + 1, Column: ps.utf16Len(ps.lineStarts[line], offset)}
}
