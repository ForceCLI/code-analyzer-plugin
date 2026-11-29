package vf

import (
	"strconv"
	"strings"
)

// The parser: the productions of Vf.jjt as JavaCC 5.0 and JJTree generate
// them (VfParserImpl), with PMD's changes to the generated code (each node
// takes the next token as its first token when it opens and the current
// token as its last token when it closes; a node that consumed no token
// gets an implicit token of length zero). The jj_la1 indices, the
// expected-token tables and the bookkeeping of the syntactic lookahead
// are JavaCC's, so that parse errors list the tokens PMD lists.

// ParseError is PMD's ParseException for a source that does not parse.
type ParseError struct {
	Line, Column int
	Message      string
}

func (e *ParseError) Error() string {
	return "Parse exception at line " + strconv.Itoa(e.Line) + ", column " + strconv.Itoa(e.Column) + ": " + e.Message
}

// FileMessage is the exception's message, which names the file.
func (e *ParseError) FileMessage(file string) string {
	return "Parse exception in file '" + file + "' at line " + strconv.Itoa(e.Line) + ", column " + strconv.Itoa(e.Column) + ": " + e.Message
}

// ProcessingError is the message of PMD's processing error for the file.
func (e *ParseError) ProcessingError(file string) string {
	return "ParseException: " + e.FileMessage(file)
}

// FileError is an error of a file as PMD reports it: its message, which
// names the file, and the processing error, which adds the exception's
// class.
type FileError interface {
	error
	FileMessage(file string) string
	ProcessingError(file string) string
}

// lookaheadSuccess is JavaCC's LookaheadSuccess: a lookahead matched all
// the tokens it needed.
type lookaheadSuccess struct{}

// abort carries a parse or lexical error out of the productions.
type abort struct{ err error }

type jjCalls struct {
	gen   int
	first *Token
	arg   int
	next  *jjCalls
}

type parser struct {
	lexer *Lexer
	doc   *document

	token      *Token
	jj_ntk     int
	jj_scanpos *Token
	jj_lastpos *Token
	jj_la      int
	jj_gen     int
	jj_la1     [70]int
	jj_2_rtns  [5]*jjCalls
	jj_rescan  bool
	jj_gc      int

	jj_expentries [][]int
	jj_kind       int
	jj_lasttokens [100]int
	jj_endpos     int

	// The node stack of JJTree (JjtreeBuilder).
	nodes []*Node
	marks []int
	sp    int
	mk    int

	tagRegister []*Node
}

func newParser(doc *document) *parser {
	p := &parser{lexer: newLexer(doc), doc: doc, jj_ntk: -1, jj_kind: -1}
	// The document's first token: an implicit token at offset 0 that
	// precedes the tokens of the text (JavaccTokenDocument.open).
	p.token = &Token{Kind: -1}
	for i := range p.jj_la1 {
		p.jj_la1[i] = -1
	}
	for i := range p.jj_2_rtns {
		p.jj_2_rtns[i] = &jjCalls{}
	}
	return p
}

// nextToken fetches the next token from the token manager.
func (p *parser) nextToken() *Token {
	t, err := p.lexer.Next()
	if err != nil {
		panic(abort{err})
	}
	return t
}

func (p *parser) ntk() int {
	if p.jj_ntk == -1 {
		if p.token.next == nil {
			p.token.next = p.nextToken()
		}
		p.jj_ntk = p.token.next.Kind
	}
	return p.jj_ntk
}

func (p *parser) jj_consume_token(kind int) *Token {
	oldToken := p.token
	if p.token.next != nil {
		p.token = p.token.next
	} else {
		p.token.next = p.nextToken()
		p.token = p.token.next
	}
	p.jj_ntk = -1
	if p.token.Kind == kind {
		p.jj_gen++
		p.jj_gc++
		if p.jj_gc > 100 {
			p.jj_gc = 0
			for _, c := range p.jj_2_rtns {
				for ; c != nil; c = c.next {
					if c.gen < p.jj_gen {
						c.first = nil
					}
				}
			}
		}
		return p.token
	}
	p.token = oldToken
	p.jj_kind = kind
	panic(abort{p.generateParseException()})
}

func (p *parser) jj_scan_token(kind int) bool {
	if p.jj_scanpos == p.jj_lastpos {
		p.jj_la--
		if p.jj_scanpos.next == nil {
			p.jj_scanpos.next = p.nextToken()
		}
		p.jj_scanpos = p.jj_scanpos.next
		p.jj_lastpos = p.jj_scanpos
	} else {
		p.jj_scanpos = p.jj_scanpos.next
	}
	if p.jj_rescan {
		i := 0
		tok := p.token
		for tok != nil && tok != p.jj_scanpos {
			i++
			tok = tok.next
		}
		if tok != nil {
			p.jj_add_error_token(kind, i)
		}
	}
	if p.jj_scanpos.Kind != kind {
		return true
	}
	if p.jj_la == 0 && p.jj_scanpos == p.jj_lastpos {
		panic(lookaheadSuccess{})
	}
	return false
}

// getToken is getToken(index): the token index positions after the
// current one, fetched when needed.
func (p *parser) getToken(index int) *Token {
	t := p.token
	for i := 0; i < index; i++ {
		if t.next == nil {
			t.next = p.nextToken()
		}
		t = t.next
	}
	return t
}

// jj_2 runs the syntactic lookahead jj_3 with a limit of xla tokens and
// records the call for the error message (jj_2_1 to jj_2_5).
func (p *parser) jj_2(index, xla int, jj_3 func() bool) (matched bool) {
	p.jj_la = xla
	p.jj_scanpos = p.token
	p.jj_lastpos = p.token
	defer p.jj_save(index, xla)
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(lookaheadSuccess); !ok {
				panic(r)
			}
			matched = true
		}
	}()
	return !jj_3()
}

func (p *parser) jj_2_1(xla int) bool { return p.jj_2(0, xla, p.jj_3_1) }
func (p *parser) jj_2_2(xla int) bool { return p.jj_2(1, xla, p.jj_3_2) }
func (p *parser) jj_2_3(xla int) bool { return p.jj_2(2, xla, p.jj_3_3) }
func (p *parser) jj_2_4(xla int) bool { return p.jj_2(3, xla, p.jj_3_4) }
func (p *parser) jj_2_5(xla int) bool { return p.jj_2(4, xla, p.jj_3_5) }

func (p *parser) jj_save(index, xla int) {
	c := p.jj_2_rtns[index]
	for c.gen > p.jj_gen {
		if c.next == nil {
			c.next = &jjCalls{}
			c = c.next
			break
		}
		c = c.next
	}
	c.gen = p.jj_gen + xla - p.jj_la
	c.first = p.token
	c.arg = xla
}

func (p *parser) jj_add_error_token(kind, pos int) {
	if pos >= 100 {
		return
	}
	if pos == p.jj_endpos+1 {
		p.jj_lasttokens[p.jj_endpos] = kind
		p.jj_endpos++
	} else if p.jj_endpos != 0 {
		entry := append([]int(nil), p.jj_lasttokens[:p.jj_endpos]...)
		// JavaCC 5.0 adds the sequence only when it equals one listed
		// before; PMD's message lists each sequence once.
	entries:
		for _, old := range p.jj_expentries {
			if len(old) == len(entry) {
				for i := range entry {
					if old[i] != entry[i] {
						continue entries
					}
				}
				p.jj_expentries = append(p.jj_expentries, entry)
				break
			}
		}
		if pos != 0 {
			p.jj_endpos = pos
			p.jj_lasttokens[pos-1] = kind
		}
	}
}

func (p *parser) generateParseException() *ParseError {
	p.jj_expentries = nil
	var la1tokens [119]bool
	if p.jj_kind >= 0 {
		la1tokens[p.jj_kind] = true
		p.jj_kind = -1
	}
	for i := range p.jj_la1 {
		if p.jj_la1[i] == p.jj_gen {
			for k := 0; k < 4; k++ {
				for j := 0; j < 32; j++ {
					if jj_la1_masks[k][i]&(1<<j) != 0 {
						la1tokens[32*k+j] = true
					}
				}
			}
		}
	}
	for i, ok := range la1tokens {
		if ok {
			p.jj_expentries = append(p.jj_expentries, []int{i})
		}
	}
	p.jj_endpos = 0
	p.jj_rescan_token()
	p.jj_add_error_token(0, 0)
	return p.makeParseError(p.token, p.jj_expentries)
}

func (p *parser) jj_rescan_token() {
	p.jj_rescan = true
	jj3 := [5]func() bool{p.jj_3_1, p.jj_3_2, p.jj_3_3, p.jj_3_4, p.jj_3_5}
	for i := range p.jj_2_rtns {
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, ok := r.(lookaheadSuccess); !ok {
						panic(r)
					}
				}
			}()
			for c := p.jj_2_rtns[i]; c != nil; c = c.next {
				if c.gen > p.jj_gen {
					p.jj_la = c.arg
					p.jj_scanpos = c.first
					p.jj_lastpos = c.first
					jj3[i]()
				}
			}
		}()
	}
	p.jj_rescan = false
}

// makeParseError is ParseException.makeMessage: the tokens found after the
// current token (as many as the longest expected sequence) and the
// expected sequences, each listed once.
func (p *parser) makeParseError(current *Token, expected [][]int) *ParseError {
	var branches []string
	seen := map[string]bool{}
	maxSize := 0
	for _, seq := range expected {
		maxSize = max(maxSize, len(seq))
		var b strings.Builder
		for _, k := range seq {
			b.WriteString(describeKind(k))
			b.WriteByte(' ')
		}
		if seq[len(seq)-1] != 0 {
			b.WriteString("...")
		}
		if s := b.String(); !seen[s] {
			seen[s] = true
			branches = append(branches, s)
		}
	}
	var b strings.Builder
	b.WriteString("Encountered ")
	if maxSize > 1 {
		b.WriteByte('[')
	}
	tok := current.next
	for i := 0; i < maxSize && tok != nil; i++ {
		if i != 0 {
			b.WriteByte(' ')
		}
		if tok.Kind == kindEOF {
			b.WriteString(describeKind(kindEOF))
			break
		}
		kindStr := describeKind(tok.Kind)
		image := escapeJava(p.doc.units[tok.Start:tok.End])
		b.WriteString(kindStr)
		if kindStr != `"`+image+`"` {
			s := b.String()
			b.Reset()
			b.WriteString(s[:len(s)-1])
			b.WriteString(`: "`)
			b.WriteString(image)
			b.WriteString(`">`)
		}
		tok = tok.next
	}
	if maxSize > 1 {
		b.WriteByte(']')
	}
	b.WriteString(".\n")
	if len(expected) == 1 {
		b.WriteString("Was expecting:\n    ")
	} else {
		b.WriteString("Was expecting one of:\n    ")
	}
	b.WriteString(strings.Join(branches, "\n    "))
	line, col := p.doc.lineColumn(p.doc.inputOffset(current.next.Start, true), true)
	return &ParseError{Line: line, Column: col, Message: b.String()}
}

// The JJTree node stack.

func (p *parser) openNode(kind NodeKind) *Node {
	n := &Node{Kind: kind, doc: p.doc}
	p.marks = append(p.marks, p.mk)
	p.mk = p.sp
	n.First = p.getToken(1)
	return n
}

func (p *parser) closeNode(n *Node) {
	a := p.sp - p.mk
	p.mk = p.marks[len(p.marks)-1]
	p.marks = p.marks[:len(p.marks)-1]
	n.Children = make([]*Node, a)
	for a > 0 {
		a--
		c := p.popNode()
		c.Parent = n
		c.index = a
		n.Children[a] = c
	}
	last := p.token
	if last.next == n.First {
		// The node has no token: an implicit token before the next one
		// stands for it (JavaccToken.implicitBefore).
		next := last.next
		implicit := &Token{Kind: -1, Start: next.Start, End: next.Start}
		next.Specials = append(next.Specials, implicit)
		n.First, n.Last = implicit, implicit
	} else {
		n.Last = last
	}
	p.nodes = append(p.nodes, n)
	p.sp++
}

func (p *parser) popNode() *Node {
	p.sp--
	if p.sp < p.mk {
		p.mk = p.marks[len(p.marks)-1]
		p.marks = p.marks[:len(p.marks)-1]
	}
	n := p.nodes[len(p.nodes)-1]
	p.nodes = p.nodes[:len(p.nodes)-1]
	return n
}
