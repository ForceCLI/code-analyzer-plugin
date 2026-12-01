package css

// The lexer of CSSTree 3.6.9 (lib/lexer/Lexer.js, error.js and
// lib/utils/names.js, MIT license) with the syntax definitions of
// @eslint/css-tree's data (lexer_data.json, written by
// generate/extract-css-data.js): the default lexer of @eslint/css, which
// sourceCode.lexer is when no customSyntax is configured.

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"

	"github.com/octoberswimmer/skyfire/csstree"
)

//go:embed lexer_data.json
var lexerDataJSON []byte

type descriptor struct {
	kind    string
	name    string
	source  string
	generic genericFunc

	once     sync.Once
	syntax   *syntaxNode
	match    *graphNode
	refOnce  sync.Once
	matchRef *graphNode
}

func (d *descriptor) getSyntax() *syntaxNode {
	d.once.Do(func() {
		if d.generic != nil {
			d.match = genericMatchGraph(d.generic)
			return
		}
		d.syntax = mustParseSyntax(d.source)
		d.match = buildMatchGraph(d.syntax)
	})
	return d.syntax
}

func (d *descriptor) getMatch() *graphNode {
	d.getSyntax()
	return d.match
}

// getMatchRef is the graph a property's syntax is matched with when
// another syntax refers to it as <'property'>: for a syntax that is a
// comma separated list at its top level, the graph of one item.
func (d *descriptor) getMatchRef() *graphNode {
	if d.kind != "Property" {
		return nil
	}
	d.refOnce.Do(func() {
		syntax := d.getSyntax()
		if syntax != nil && syntax.Type == "Group" && !syntax.Explicit && len(syntax.Terms) == 1 &&
			syntax.Terms[0].Type == "Multiplier" && syntax.Terms[0].Comma {
			single := *syntax
			single.Terms = []*syntaxNode{syntax.Terms[0].Term}
			d.matchRef = buildMatchGraph(&single)
		}
	})
	return d.matchRef
}

type atrule struct {
	prelude     *descriptor
	descriptors map[string]*descriptor
}

type lexer struct {
	types                 map[string]*descriptor
	properties            map[string]*descriptor
	atrules               map[string]*atrule
	cssWideKeywordsSyntax *graphNode
}

var defaultLexer = sync.OnceValue(func() *lexer {
	var data struct {
		Types      map[string]string `json:"types"`
		Properties map[string]string `json:"properties"`
		Atrules    map[string]struct {
			Prelude     *string           `json:"prelude"`
			Descriptors map[string]string `json:"descriptors"`
		} `json:"atrules"`
	}
	if err := json.Unmarshal(lexerDataJSON, &data); err != nil {
		panic(err)
	}
	l := &lexer{types: map[string]*descriptor{}, properties: map[string]*descriptor{}, atrules: map[string]*atrule{}}
	for name, syntax := range data.Types {
		l.types[name] = &descriptor{kind: "Type", name: name, source: syntax}
	}
	for name, fn := range genericTypes {
		l.types[name] = &descriptor{kind: "Type", name: name, generic: fn}
	}
	for name, a := range data.Atrules {
		entry := &atrule{}
		if a.Prelude != nil && *a.Prelude != "" {
			entry.prelude = &descriptor{kind: "AtrulePrelude", name: name, source: *a.Prelude}
		}
		if a.Descriptors != nil {
			entry.descriptors = map[string]*descriptor{}
			for d, syntax := range a.Descriptors {
				entry.descriptors[d] = &descriptor{kind: "AtruleDescriptor", name: d, source: syntax}
			}
		}
		l.atrules[name] = entry
	}
	for name, syntax := range data.Properties {
		l.properties[name] = &descriptor{kind: "Property", name: name, source: syntax}
	}
	l.cssWideKeywordsSyntax = buildMatchGraph(mustParseSyntax(strings.Join(cssWideKeywords, " |  ")))
	return l
})

// lexError is the error of a match. A syntax match error has Syntax set;
// the others are CSSTree's reference errors and JavaScript errors with
// their messages.
type lexError struct {
	Message string
	// Syntax match errors
	IsSyntaxMatch  bool
	Syntax         string
	CSS            string
	MismatchOffset int
	MismatchLength int
	Start, End     csstree.Position
}

func referenceError(kind, name string) *lexError {
	if name != "" {
		kind += " `" + name + "`"
	}
	return &lexError{Message: kind}
}

type nameDescriptor struct {
	basename, name, vendor string
	custom                 bool
}

func isCustomProperty(s u16, offset int) bool {
	return len(s)-offset >= 2 && s.at(offset) == '-' && s.at(offset+1) == '-'
}

func vendorPrefix(s u16, offset int) u16 {
	if len(s)-offset >= 3 && s.at(offset) == '-' && s.at(offset+1) != '-' {
		for i := offset + 2; i < len(s); i++ {
			if s[i] == '-' {
				return s[offset : i+1]
			}
		}
	}
	return nil
}

// keyword is names.keyword: the descriptor of an at-rule or descriptor
// name.
func keyword(k string) nameDescriptor {
	name := toU16(strings.ToLower(k))
	custom := isCustomProperty(name, 0)
	var vendor u16
	if !custom {
		vendor = vendorPrefix(name, 0)
	}
	return nameDescriptor{basename: name[len(vendor):].String(), name: name.String(), vendor: vendor.String(), custom: custom}
}

// property is names.property: the descriptor of a property name, without
// its hack prefix.
func property(p string) nameDescriptor {
	s := toU16(p)
	hack := 0
	switch s.at(0) {
	case '/':
		hack = 1
		if s.at(1) == '/' {
			hack = 2
		}
	case '_', '*', '$', '#', '+', '&':
		hack = 1
	}
	custom := isCustomProperty(s, hack)
	if !custom {
		s = toU16(strings.ToLower(p))
	}
	var vendor u16
	if !custom {
		vendor = vendorPrefix(s, hack)
	}
	prefix := hack + len(vendor)
	if prefix > len(s) {
		prefix = len(s)
	}
	name := s
	if hack <= len(s) {
		name = s[hack:]
	}
	return nameDescriptor{basename: s[prefix:].String(), name: name.String(), vendor: vendor.String(), custom: custom}
}

func (l *lexer) getAtrule(name string) *atrule {
	k := keyword(name)
	if a, ok := l.atrules[k.name]; ok {
		return a
	}
	if k.vendor != "" {
		return l.atrules[k.basename]
	}
	return nil
}

func (l *lexer) getProperty(name string) *descriptor {
	p := property(name)
	if d, ok := l.properties[p.name]; ok {
		return d
	}
	if p.vendor != "" {
		return l.properties[p.basename]
	}
	return nil
}

// matchValue is a value to match: a node, or text when node is nil.
type matchValue struct {
	node csstree.Node
	text string
}

func (l *lexer) matchSyntax(d *descriptor, value matchValue, useCSSWideKeywords bool) (err *lexError) {
	defer func() {
		if r := recover(); r != nil {
			p, ok := r.(*lexerPanic)
			if !ok {
				panic(r)
			}
			err = &lexError{Message: p.message}
		}
	}()
	var tokens []token
	if value.node != nil {
		tokens = nodeToTokens(value.node)
	} else {
		tokens = stringToTokens(value.text)
	}
	for _, t := range tokens {
		if strings.ToLower(t.value) == "var(" {
			return &lexError{Message: "Matching for a tree with var() is not supported"}
		}
	}
	for _, t := range tokens {
		if strings.ToLower(t.value) == "env(" {
			return &lexError{Message: "Matching for a tree with env() is not supported"}
		}
	}
	var result matchResult
	if useCSSWideKeywords {
		result = l.internalMatch(tokens, l.cssWideKeywordsSyntax)
	}
	if !useCSSWideKeywords || !result.matched {
		result = l.internalMatch(tokens, d.getMatch())
		if !result.matched {
			return newSyntaxMatchError(result.reason, d, value, result)
		}
	}
	return nil
}

func (l *lexer) matchProperty(name string, value matchValue) *lexError {
	if l.getProperty(name) == nil && property(name).custom {
		return &lexError{Message: "Lexer matching doesn't applicable for custom properties"}
	}
	d := l.getProperty(name)
	if d == nil {
		return referenceError("Unknown property", name)
	}
	return l.matchSyntax(d, value, true)
}

// matchAtrulePrelude matches the prelude of an at-rule, nil when it has
// none.
func (l *lexer) matchAtrulePrelude(name string, prelude csstree.Node) *lexError {
	a := l.getAtrule(name)
	if a == nil {
		return referenceError("Unknown at-rule", "@"+name)
	}
	if a.prelude == nil && prelude != nil {
		return &lexError{Message: "At-rule `@" + name + "` should not contain a prelude"}
	}
	if a.prelude != nil && prelude == nil {
		if l.matchSyntax(a.prelude, matchValue{}, false) != nil {
			return &lexError{Message: "At-rule `@" + name + "` should contain a prelude"}
		}
	}
	if a.prelude == nil {
		return nil
	}
	return l.matchSyntax(a.prelude, matchValue{node: prelude}, false)
}

func (l *lexer) matchAtruleDescriptor(atruleName, descriptorName string, value csstree.Node) *lexError {
	a := l.getAtrule(atruleName)
	if a == nil {
		return referenceError("Unknown at-rule", "@"+atruleName)
	}
	if a.descriptors == nil {
		return &lexError{Message: "At-rule `@" + atruleName + "` has no known descriptors"}
	}
	k := keyword(descriptorName)
	d := a.descriptors[k.name]
	if d == nil {
		d = a.descriptors[k.basename]
	}
	if d == nil {
		return referenceError("Unknown at-rule descriptor", descriptorName)
	}
	return l.matchSyntax(d, matchValue{node: value}, false)
}

var lineBreaks = regexp.MustCompile("\n|\r\n?|\f")

func buildLoc(p csstree.Position, extra string) csstree.Position {
	if extra == "" {
		return p
	}
	lines := lineBreaks.Split(extra, -1)
	p.Offset += u16len(extra)
	p.Line += len(lines) - 1
	if len(lines) == 1 {
		p.Column += u16len(extra)
	} else {
		p.Column = u16len(lines[len(lines)-1]) + 1
	}
	return p
}

func fromLoc(n csstree.Node, end bool) (csstree.Position, bool) {
	if n == nil {
		return csstree.Position{}, false
	}
	loc := n.GetLoc()
	if loc == nil {
		return csstree.Position{}, false
	}
	if end {
		return loc.End, true
	}
	return loc.Start, true
}

var defaultLoc = csstree.Position{Offset: 0, Line: 1, Column: 1}

func newSyntaxMatchError(message string, d *descriptor, value matchValue, result matchResult) *lexError {
	tokens := result.tokens
	longestMatch := result.longestMatch
	var mismatchNode csstree.Node
	if longestMatch < len(tokens) {
		mismatchNode = tokens[longestMatch].node
	}
	var badNode csstree.Node
	if mismatchNode != value.node {
		badNode = mismatchNode
	}
	mismatchOffset, mismatchLength, entries := 0, 0, 0
	var css strings.Builder
	cssLen := 0
	for i, t := range tokens {
		if i == longestMatch {
			mismatchLength = u16len(t.value)
			mismatchOffset = cssLen
		}
		if badNode != nil && t.node == badNode {
			if i <= longestMatch {
				entries++
			} else {
				entries = 0
			}
		}
		css.WriteString(t.value)
		cssLen += u16len(t.value)
	}
	text := css.String()
	var start, end csstree.Position
	if longestMatch == len(tokens) || entries > 1 {
		n := badNode
		if n == nil {
			n = value.node
		}
		var ok bool
		if start, ok = fromLoc(n, true); !ok {
			start = buildLoc(defaultLoc, text)
		}
		end = start
	} else {
		var ok bool
		if start, ok = fromLoc(badNode, false); !ok {
			base, ok := fromLoc(value.node, false)
			if !ok {
				base = defaultLoc
			}
			start = buildLoc(base, u16slice(text, 0, mismatchOffset))
		}
		if end, ok = fromLoc(badNode, true); !ok {
			end = buildLoc(start, u16slice(text, mismatchOffset, mismatchOffset+mismatchLength))
		}
	}
	syntax := "<generic>"
	if s := d.getSyntax(); s != nil {
		syntax = generateSyntax(s)
	}
	return &lexError{
		Message:        message,
		IsSyntaxMatch:  true,
		Syntax:         syntax,
		CSS:            text,
		MismatchOffset: mismatchOffset,
		MismatchLength: mismatchLength,
		Start:          start,
		End:            end,
	}
}

// u16slice returns s[start:end] in UTF-16 offsets, clamped to s.
func u16slice(s string, start, end int) string {
	u := toU16(s)
	if start < 0 {
		start = 0
	}
	if end > len(u) {
		end = len(u)
	}
	if start >= end {
		return ""
	}
	return u[start:end].String()
}
