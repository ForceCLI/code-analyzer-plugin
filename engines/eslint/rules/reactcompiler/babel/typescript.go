package babel

import (
	"strings"
	"unicode"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// parseTypeScript returns the AST that @babel/parser 7.29.7 produces for a
// .ts or .tsx file with {sourceFilename: filename, sourceType:
// 'unambiguous', plugins: ['typescript', 'jsx']}.
//
// skyfire parses the file as code analyzer's ESLint does (typescript-estree
// with JSX for .tsx only). Babel's options enable the jsx plugin for .ts
// files too, which differs from TypeScript without JSX only where an
// expression starts with <: Babel tries JSX first and then a generic
// arrow function, so it accepts <T>(x) => x and rejects the type assertion
// <T>x. The tree is checked for that and for the other syntax that this
// Babel configuration rejects and skyfire accepts (typescript_reject.go),
// and then converted to Babel's shapes.
func parseTypeScript(source, filename string) (*Node, error) {
	jsx := strings.HasSuffix(filename, ".tsx")
	program, err := estree.Parse(source, estree.Options{TypeScript: true, JSX: jsx, Flavor: estree.FlavorTSESTree, SourceType: "module"})
	if err != nil {
		return nil, &ParseError{Message: err.Error()}
	}
	c := newTSConverter(source, filename, program)
	if msg := c.reject(); msg != "" {
		return nil, &ParseError{Message: msg}
	}
	file := c.file()
	if c.fatal != "" {
		return nil, &ParseError{Message: c.fatal}
	}
	return file, nil
}

// tsConverter converts a typescript-estree tree to Babel's AST.
type tsConverter struct {
	program  *ast.Program
	filename string
	// units is the source in UTF-16 code units, in which skyfire's and
	// Babel's offsets count.
	units      []uint16
	lineStarts []int
	// commentEnd maps the start offset of each comment to its end, and
	// commentStart maps the end offset to the start.
	commentEnd   map[int]int
	commentStart map[int]int
	// interpreterEnd is the end of a leading #! line, or 0.
	interpreterEnd int
	// sawESM records the syntax for which @babel/parser's unambiguous mode
	// parses the file as a module (sawUnambiguousESM).
	sawESM bool
	// topLevelAwait is Babel's state.hasTopLevelAwait.
	topLevelAwait bool
	// ambiguousAwait records a top-level await that Babel reads again in a
	// script (ambiguousScriptDifferentAst).
	ambiguousAwait bool
	// fnDepth counts the functions around the node being converted.
	fnDepth int
	// scriptFallback records that Babel rejects the file as a module and
	// accepts it as a script.
	scriptFallback bool
	// fatal is an error that @babel/parser throws while reading a token
	// that skyfire accepts, found during the conversion.
	fatal string
}

func newTSConverter(source, filename string, program *ast.Program) *tsConverter {
	c := &tsConverter{
		program:      program,
		filename:     filename,
		units:        UTF16(source),
		commentEnd:   map[int]int{},
		commentStart: map[int]int{},
	}
	c.lineStarts = []int{0}
	for i := 0; i < len(c.units); i++ {
		switch c.units[i] {
		case '\r':
			if i+1 < len(c.units) && c.units[i+1] == '\n' {
				i++
			}
			c.lineStarts = append(c.lineStarts, i+1)
		case '\n', 0x2028, 0x2029:
			c.lineStarts = append(c.lineStarts, i+1)
		}
	}
	for _, cm := range program.Comments {
		c.commentEnd[cm.Range[0]] = cm.Range[1]
		c.commentStart[cm.Range[1]] = cm.Range[0]
	}
	if len(c.units) >= 2 && c.units[0] == '#' && c.units[1] == '!' {
		end := 2
		for end < len(c.units) && !tsIsLineTerminator(c.units[end]) {
			end++
		}
		c.interpreterEnd = end
		c.commentEnd[0] = end
		c.commentStart[end] = 0
	}
	return c
}

func tsIsLineTerminator(u uint16) bool {
	return u == '\n' || u == '\r' || u == 0x2028 || u == 0x2029
}

// text returns the source between two offsets.
func (c *tsConverter) text(start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(c.units) {
		end = len(c.units)
	}
	if start >= end {
		return ""
	}
	return string(appendWTF8(nil, c.units[start:end]))
}

func (c *tsConverter) position(offset int) Position {
	lo, hi := 0, len(c.lineStarts)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if c.lineStarts[mid] <= offset {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return Position{Line: lo + 1, Column: offset - c.lineStarts[lo], Index: offset, HasIndex: true}
}

func (c *tsConverter) loc(start, end int) *SourceLocation {
	return &SourceLocation{Start: c.position(start), End: c.position(end), Filename: c.filename}
}

// mk returns a node of a type with a range.
func (c *tsConverter) mk(typ string, start, end int) *Node {
	return &Node{Type: typ, Start: start, End: end, HasOffsets: true, Loc: c.loc(start, end)}
}

// at returns a node of a type with the range of an ESTree node.
func (c *tsConverter) at(typ string, n ast.Node) *Node {
	r := n.GetRange()
	return c.mk(typ, r[0], r[1])
}

func tsIsWhitespace(u uint16) bool {
	switch u {
	case ' ', '\t', '\n', '\r', '\v', '\f', 0xA0, 0xFEFF, 0x2028, 0x2029:
		return true
	}
	return u > 0x7F && unicode.Is(unicode.Zs, rune(u))
}

// prevToken returns the offset of the last code unit before pos that is
// neither white space nor in a comment, or -1.
func (c *tsConverter) prevToken(pos int) int {
	for pos > 0 {
		if start, ok := c.commentStart[pos]; ok {
			pos = start
			continue
		}
		if tsIsWhitespace(c.units[pos-1]) {
			pos--
			continue
		}
		return pos - 1
	}
	return -1
}

// nextToken returns the offset of the first code unit at or after pos that
// is neither white space nor in a comment, or len(units).
func (c *tsConverter) nextToken(pos int) int {
	for pos < len(c.units) {
		if end, ok := c.commentEnd[pos]; ok {
			pos = end
			continue
		}
		if tsIsWhitespace(c.units[pos]) {
			pos++
			continue
		}
		return pos
	}
	return len(c.units)
}

func (c *tsConverter) unit(pos int) uint16 {
	if pos < 0 || pos >= len(c.units) {
		return 0
	}
	return c.units[pos]
}

// parens returns the offsets of the opening parentheses that wrap the
// range [start, end), innermost first, stopping at a pair whose opening
// parenthesis is at grammarOpen or whose closing parenthesis is at
// grammarClose: those belong to the parent's syntax.
func (c *tsConverter) parens(start, end, grammarOpen, grammarClose int) []int {
	var opens []int
	for {
		o := c.prevToken(start)
		cl := c.nextToken(end)
		if o < 0 || c.unit(o) != '(' || c.unit(cl) != ')' {
			return opens
		}
		if o == grammarOpen || cl == grammarClose {
			return opens
		}
		opens = append(opens, o)
		start, end = o, cl+1
	}
}

// file returns the File node.
func (c *tsConverter) file() *Node {
	n := len(c.units)
	program := c.convertProgram()
	f := c.mk("File", 0, n)
	f.Set("errors", []*Node{})
	f.Set("program", program)
	comments := []*Node{}
	for _, cm := range c.program.Comments {
		typ := "CommentBlock"
		if cm.Type == "Line" {
			typ = "CommentLine"
		}
		node := c.mk(typ, cm.Range[0], cm.Range[1])
		node.Set("value", cm.Value)
		comments = append(comments, node)
	}
	f.Set("comments", comments)
	return f
}

func (c *tsConverter) convertProgram() *Node {
	p := c.mk("Program", 0, len(c.units))
	var interpreter any
	if c.interpreterEnd > 0 {
		in := c.mk("InterpreterDirective", 0, c.interpreterEnd)
		in.Set("value", c.text(2, c.interpreterEnd))
		interpreter = in
	}
	body, directives := c.statementList(c.program.Body, true)
	sourceType := "script"
	if c.sawESM && !c.scriptFallback {
		sourceType = "module"
	}
	p.Set("sourceType", sourceType)
	p.Set("interpreter", interpreter)
	p.Set("body", body)
	p.Set("directives", directives)
	// The topLevelAwait extra comes from the parse as a module; a file that
	// Babel parses again as a script has none.
	if !c.scriptFallback && (c.sawESM || !c.ambiguousAwait) {
		p.Set("extra", NewObject("topLevelAwait", c.topLevelAwait))
	}
	return p
}
