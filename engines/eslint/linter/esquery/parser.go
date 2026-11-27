// Package esquery is a port of esquery 1.7.0, the CSS-like selector
// language for ESTree syntax trees that ESLint rules use to name the nodes
// they listen to. Parse implements the grammar of esquery's grammar.pegjs
// and Matches the matcher of esquery.js.
package esquery

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// Selector types, as esquery names them.
const (
	TypeWildcard     = "wildcard"
	TypeIdentifier   = "identifier"
	TypeExactNode    = "exactNode"
	TypeField        = "field"
	TypeMatches      = "matches"
	TypeCompound     = "compound"
	TypeNot          = "not"
	TypeHas          = "has"
	TypeChild        = "child"
	TypeDescendant   = "descendant"
	TypeSibling      = "sibling"
	TypeAdjacent     = "adjacent"
	TypeAttribute    = "attribute"
	TypeNthChild     = "nth-child"
	TypeNthLastChild = "nth-last-child"
	TypeClass        = "class"
)

// Selector is a node of a parsed selector.
type Selector struct {
	Type string
	// Value is the text of an identifier or wildcard selector.
	Value string
	// Name is the name of a field, attribute or class selector.
	Name string
	// Selectors are the parts of matches, compound, not and has selectors.
	Selectors []*Selector
	// Left and Right are the operands of child, descendant, sibling and
	// adjacent selectors.
	Left, Right *Selector
	// Subject is set by a leading "!".
	Subject bool
	// Operator of an attribute selector: "", "=", "!=", "<", "<=", ">" or
	// ">=".
	Operator string
	// AttrValue is the value of an attribute selector with an operator.
	AttrValue *AttrValue
	// Index of nth-child and nth-last-child selectors (1-based).
	Index int

	matcher matcher
}

// AttrValue is the value of an attribute selector.
type AttrValue struct {
	// Type is "literal", "regexp" or "type".
	Type string
	// Literal is a string or a float64.
	Literal any
	// Regexp is the regular expression of a regexp value and Source its
	// text.
	Regexp *jsregex.RegExp
	Source string
	// TypeName is the name in "type(name)".
	TypeName string
}

// SyntaxError is a selector that does not follow the grammar. Offset is
// the furthest position the parser reached, in characters.
type SyntaxError struct {
	Offset  int
	Message string
}

func (e *SyntaxError) Error() string { return e.Message }

// Parse parses a selector. It returns nil for a selector of only spaces,
// as esquery does.
func Parse(selector string) (sel *Selector, err error) {
	p := &parser{s: []rune(selector)}
	defer func() {
		if r := recover(); r != nil {
			if re, ok := r.(regexError); ok {
				sel, err = nil, re.err
				return
			}
			panic(r)
		}
	}()
	start := p.pos
	p.spaces()
	if ss, ok := p.selectors(); ok {
		p.spaces()
		if p.pos == len(p.s) {
			if len(ss) == 1 {
				return ss[0], nil
			}
			return &Selector{Type: TypeMatches, Selectors: ss}, nil
		}
	}
	p.pos = start
	p.spaces()
	if p.pos == len(p.s) {
		return nil, nil
	}
	found := "end of input"
	if p.furthest < len(p.s) {
		found = strconv.Quote(string(p.s[p.furthest]))
	}
	return nil, &SyntaxError{Offset: p.furthest, Message: fmt.Sprintf("Expected a selector but %s found.", found)}
}

type regexError struct{ err error }

type parser struct {
	s        []rune
	pos      int
	furthest int
}

func (p *parser) fail() {
	if p.pos > p.furthest {
		p.furthest = p.pos
	}
}

func (p *parser) lit(text string) bool {
	r := []rune(text)
	if p.pos+len(r) > len(p.s) {
		p.fail()
		return false
	}
	for i, c := range r {
		if p.s[p.pos+i] != c {
			p.fail()
			return false
		}
	}
	p.pos += len(r)
	return true
}

func (p *parser) peekIs(c rune) bool {
	return p.pos < len(p.s) && p.s[p.pos] == c
}

// spaces matches _ = " "*.
func (p *parser) spaces() {
	for p.peekIs(' ') {
		p.pos++
	}
}

func isIdentifierChar(c rune) bool {
	return !strings.ContainsRune(" [],():#!=><~+.", c)
}

// identifierName matches [^ [\],():#!=><~+.]+.
func (p *parser) identifierName() (string, bool) {
	start := p.pos
	for p.pos < len(p.s) && isIdentifierChar(p.s[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		p.fail()
		return "", false
	}
	return string(p.s[start:p.pos]), true
}

// binaryOp matches the combinators: " > ", " ~ ", " + " and a space.
func (p *parser) binaryOp() (string, bool) {
	start := p.pos
	for _, op := range []struct {
		text string
		name string
	}{{">", TypeChild}, {"~", TypeSibling}, {"+", TypeAdjacent}} {
		p.pos = start
		p.spaces()
		if p.lit(op.text) {
			p.spaces()
			return op.name, true
		}
	}
	p.pos = start
	if p.lit(" ") {
		p.spaces()
		return TypeDescendant, true
	}
	p.pos = start
	return "", false
}

func (p *parser) selectors() ([]*Selector, bool) {
	return p.list(p.selector)
}

func (p *parser) hasSelectors() ([]*Selector, bool) {
	return p.list(p.hasSelector)
}

// list matches item (_ "," _ item)*.
func (p *parser) list(item func() (*Selector, bool)) ([]*Selector, bool) {
	first, ok := item()
	if !ok {
		return nil, false
	}
	result := []*Selector{first}
	for {
		start := p.pos
		p.spaces()
		if !p.lit(",") {
			p.pos = start
			break
		}
		p.spaces()
		next, ok := item()
		if !ok {
			p.pos = start
			break
		}
		result = append(result, next)
	}
	return result, true
}

func (p *parser) hasSelector() (*Selector, bool) {
	start := p.pos
	op, hasOp := p.binaryOp()
	s, ok := p.selector()
	if !ok {
		p.pos = start
		return nil, false
	}
	if !hasOp {
		return s, true
	}
	return &Selector{Type: op, Left: &Selector{Type: TypeExactNode}, Right: s}, true
}

func (p *parser) selector() (*Selector, bool) {
	result, ok := p.sequence()
	if !ok {
		return nil, false
	}
	for {
		start := p.pos
		op, ok := p.binaryOp()
		if !ok {
			break
		}
		right, ok := p.sequence()
		if !ok {
			p.pos = start
			break
		}
		result = &Selector{Type: op, Left: result, Right: right}
	}
	return result, true
}

func (p *parser) sequence() (*Selector, bool) {
	start := p.pos
	subject := p.lit("!")
	var atoms []*Selector
	for {
		a, ok := p.atom()
		if !ok {
			break
		}
		atoms = append(atoms, a)
	}
	if len(atoms) == 0 {
		p.pos = start
		return nil, false
	}
	b := atoms[0]
	if len(atoms) > 1 {
		b = &Selector{Type: TypeCompound, Selectors: atoms}
	}
	if subject {
		b.Subject = true
	}
	return b, true
}

func (p *parser) atom() (*Selector, bool) {
	for _, alt := range []func() (*Selector, bool){
		p.wildcard, p.identifier, p.attr, p.field, p.negation, p.matches, p.is,
		p.has, p.firstChild, p.lastChild, p.nthChild, p.nthLastChild, p.class,
	} {
		start := p.pos
		if s, ok := alt(); ok {
			return s, true
		}
		p.pos = start
	}
	return nil, false
}

func (p *parser) wildcard() (*Selector, bool) {
	if p.lit("*") {
		return &Selector{Type: TypeWildcard, Value: "*"}, true
	}
	return nil, false
}

func (p *parser) identifier() (*Selector, bool) {
	p.lit("#")
	name, ok := p.identifierName()
	if !ok {
		return nil, false
	}
	return &Selector{Type: TypeIdentifier, Value: name}, true
}

func (p *parser) attr() (*Selector, bool) {
	if !p.lit("[") {
		return nil, false
	}
	p.spaces()
	v, ok := p.attrValue()
	if !ok {
		return nil, false
	}
	p.spaces()
	if !p.lit("]") {
		return nil, false
	}
	return v, true
}

func (p *parser) attrName() (string, bool) {
	name, ok := p.identifierName()
	if !ok {
		return "", false
	}
	for {
		start := p.pos
		if !p.lit(".") {
			break
		}
		part, ok := p.identifierName()
		if !ok {
			p.pos = start
			break
		}
		name += "." + part
	}
	return name, true
}

// attrEqOps matches "!"? "=".
func (p *parser) attrEqOps() (string, bool) {
	start := p.pos
	op := ""
	if p.lit("!") {
		op = "!"
	}
	if !p.lit("=") {
		p.pos = start
		return "", false
	}
	return op + "=", true
}

// attrOps matches [><!]? "=" / [><].
func (p *parser) attrOps() (string, bool) {
	start := p.pos
	prefix := ""
	if p.pos < len(p.s) && strings.ContainsRune("><!", p.s[p.pos]) {
		prefix = string(p.s[p.pos])
		p.pos++
	}
	if p.lit("=") {
		return prefix + "=", true
	}
	p.pos = start
	if p.pos < len(p.s) && strings.ContainsRune("><", p.s[p.pos]) {
		p.pos++
		return string(p.s[p.pos-1]), true
	}
	p.fail()
	return "", false
}

func (p *parser) attrValue() (*Selector, bool) {
	start := p.pos
	if name, ok := p.attrName(); ok {
		p.spaces()
		if op, ok := p.attrEqOps(); ok {
			p.spaces()
			if v, ok := p.typeValue(); ok {
				return &Selector{Type: TypeAttribute, Name: name, Operator: op, AttrValue: v}, true
			}
			if v, ok := p.regex(); ok {
				return &Selector{Type: TypeAttribute, Name: name, Operator: op, AttrValue: v}, true
			}
		}
	}
	p.pos = start
	if name, ok := p.attrName(); ok {
		p.spaces()
		if op, ok := p.attrOps(); ok {
			p.spaces()
			for _, alt := range []func() (*AttrValue, bool){p.str, p.number, p.path} {
				valueStart := p.pos
				if v, ok := alt(); ok {
					return &Selector{Type: TypeAttribute, Name: name, Operator: op, AttrValue: v}, true
				}
				p.pos = valueStart
			}
		}
	}
	p.pos = start
	if name, ok := p.attrName(); ok {
		return &Selector{Type: TypeAttribute, Name: name}, true
	}
	return nil, false
}

func (p *parser) str() (*AttrValue, bool) {
	for _, quote := range []rune{'"', '\''} {
		start := p.pos
		if !p.peekIs(quote) {
			p.fail()
			continue
		}
		p.pos++
		var b strings.Builder
		closed := false
		for p.pos < len(p.s) {
			c := p.s[p.pos]
			if c == quote {
				p.pos++
				closed = true
				break
			}
			if c == '\\' {
				if p.pos+1 >= len(p.s) {
					break
				}
				b.WriteRune(c)
				b.WriteRune(p.s[p.pos+1])
				p.pos += 2
				continue
			}
			b.WriteRune(c)
			p.pos++
		}
		if closed {
			return &AttrValue{Type: "literal", Literal: strUnescape(b.String())}, true
		}
		p.fail()
		p.pos = start
	}
	return nil, false
}

func strUnescape(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] != '\\' || i+1 >= len(r) || r[i+1] == '\n' || r[i+1] == '\r' || r[i+1] == 0x2028 || r[i+1] == 0x2029 {
			// JavaScript's "." does not match line terminators, so a
			// backslash before one is kept.
			b.WriteRune(r[i])
			continue
		}
		i++
		switch r[i] {
		case 'b':
			b.WriteRune('\b')
		case 'f':
			b.WriteRune('\f')
		case 'n':
			b.WriteRune('\n')
		case 'r':
			b.WriteRune('\r')
		case 't':
			b.WriteRune('\t')
		case 'v':
			b.WriteRune('\v')
		default:
			b.WriteRune(r[i])
		}
	}
	return b.String()
}

func isDigit(c rune) bool { return c >= '0' && c <= '9' }

// number matches ([0-9]* ".")? [0-9]+.
func (p *parser) number() (*AttrValue, bool) {
	start := p.pos
	leading := ""
	for p.pos < len(p.s) && isDigit(p.s[p.pos]) {
		p.pos++
	}
	if p.peekIs('.') {
		p.pos++
		leading = string(p.s[start:p.pos])
	} else {
		p.pos = start
	}
	digitsStart := p.pos
	for p.pos < len(p.s) && isDigit(p.s[p.pos]) {
		p.pos++
	}
	if p.pos == digitsStart {
		p.fail()
		p.pos = start
		return nil, false
	}
	f, _ := strconv.ParseFloat(leading+string(p.s[digitsStart:p.pos]), 64)
	return &AttrValue{Type: "literal", Literal: f}, true
}

func (p *parser) path() (*AttrValue, bool) {
	name, ok := p.identifierName()
	if !ok {
		return nil, false
	}
	return &AttrValue{Type: "literal", Literal: name}, true
}

// typeValue matches "type(" _ [^ )]+ _ ")".
func (p *parser) typeValue() (*AttrValue, bool) {
	start := p.pos
	if !p.lit("type(") {
		return nil, false
	}
	p.spaces()
	nameStart := p.pos
	for p.pos < len(p.s) && p.s[p.pos] != ' ' && p.s[p.pos] != ')' {
		p.pos++
	}
	if p.pos == nameStart {
		p.fail()
		p.pos = start
		return nil, false
	}
	name := string(p.s[nameStart:p.pos])
	p.spaces()
	if !p.lit(")") {
		p.pos = start
		return nil, false
	}
	return &AttrValue{Type: "type", TypeName: name}, true
}

// regex matches "/" (re_character_class / re_escape / re_chars)+ "/" flags?.
func (p *parser) regex() (*AttrValue, bool) {
	start := p.pos
	if !p.lit("/") {
		return nil, false
	}
	var pattern strings.Builder
	parts := 0
	for {
		if s, ok := p.reCharacterClass(); ok {
			pattern.WriteString(s)
		} else if s, ok := p.reEscape(); ok {
			pattern.WriteString(s)
		} else if s, ok := p.reChars(); ok {
			pattern.WriteString(s)
		} else {
			break
		}
		parts++
	}
	if parts == 0 || !p.lit("/") {
		p.pos = start
		return nil, false
	}
	flagsStart := p.pos
	for p.pos < len(p.s) && strings.ContainsRune("imsu", p.s[p.pos]) {
		p.pos++
	}
	flags := string(p.s[flagsStart:p.pos])
	re, err := jsregex.New(pattern.String(), flags)
	if err != nil {
		// new RegExp throws from inside the grammar's action.
		panic(regexError{fmt.Errorf("Invalid regular expression: /%s/%s: %v", pattern.String(), flags, err)})
	}
	return &AttrValue{Type: "regexp", Regexp: re, Source: pattern.String()}, true
}

func (p *parser) reCharacterClass() (string, bool) {
	start := p.pos
	if !p.lit("[") {
		return "", false
	}
	var b strings.Builder
	b.WriteRune('[')
	n := 0
	for p.pos < len(p.s) {
		if s, ok := p.reEscape(); ok {
			b.WriteString(s)
			n++
			continue
		}
		c := p.s[p.pos]
		if c == ']' || c == '\\' {
			break
		}
		b.WriteRune(c)
		p.pos++
		n++
	}
	if n == 0 || !p.lit("]") {
		p.pos = start
		return "", false
	}
	b.WriteRune(']')
	return b.String(), true
}

func (p *parser) reEscape() (string, bool) {
	if !p.peekIs('\\') || p.pos+1 >= len(p.s) {
		p.fail()
		return "", false
	}
	p.pos += 2
	return string(p.s[p.pos-2 : p.pos]), true
}

func (p *parser) reChars() (string, bool) {
	start := p.pos
	for p.pos < len(p.s) && !strings.ContainsRune("/\\[", p.s[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		p.fail()
		return "", false
	}
	return string(p.s[start:p.pos]), true
}

// field matches "." identifierName ("." identifierName)*.
func (p *parser) field() (*Selector, bool) {
	if !p.lit(".") {
		return nil, false
	}
	name, ok := p.attrName()
	if !ok {
		return nil, false
	}
	return &Selector{Type: TypeField, Name: name}, true
}

func (p *parser) pseudoList(prefix, typ string, list func() ([]*Selector, bool)) (*Selector, bool) {
	if !p.lit(prefix) {
		return nil, false
	}
	p.spaces()
	ss, ok := list()
	if !ok {
		return nil, false
	}
	p.spaces()
	if !p.lit(")") {
		return nil, false
	}
	return &Selector{Type: typ, Selectors: ss}, true
}

func (p *parser) negation() (*Selector, bool) {
	return p.pseudoList(":not(", TypeNot, p.selectors)
}

func (p *parser) matches() (*Selector, bool) {
	return p.pseudoList(":matches(", TypeMatches, p.selectors)
}

func (p *parser) is() (*Selector, bool) {
	return p.pseudoList(":is(", TypeMatches, p.selectors)
}

func (p *parser) has() (*Selector, bool) {
	return p.pseudoList(":has(", TypeHas, p.hasSelectors)
}

func (p *parser) firstChild() (*Selector, bool) {
	if p.lit(":first-child") {
		return &Selector{Type: TypeNthChild, Index: 1}, true
	}
	return nil, false
}

func (p *parser) lastChild() (*Selector, bool) {
	if p.lit(":last-child") {
		return &Selector{Type: TypeNthLastChild, Index: 1}, true
	}
	return nil, false
}

func (p *parser) nth(prefix, typ string) (*Selector, bool) {
	if !p.lit(prefix) {
		return nil, false
	}
	p.spaces()
	start := p.pos
	for p.pos < len(p.s) && isDigit(p.s[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		p.fail()
		return nil, false
	}
	n, _ := strconv.Atoi(string(p.s[start:p.pos]))
	p.spaces()
	if !p.lit(")") {
		return nil, false
	}
	return &Selector{Type: typ, Index: n}, true
}

func (p *parser) nthChild() (*Selector, bool) {
	return p.nth(":nth-child(", TypeNthChild)
}

func (p *parser) nthLastChild() (*Selector, bool) {
	return p.nth(":nth-last-child(", TypeNthLastChild)
}

func (p *parser) class() (*Selector, bool) {
	if !p.lit(":") {
		return nil, false
	}
	name, ok := p.identifierName()
	if !ok {
		return nil, false
	}
	return &Selector{Type: TypeClass, Name: name}, true
}
