package css

// The value definition syntax of CSSTree 3.6.9 (lib/definition-syntax:
// parse.js, scanner.js and generate.js, MIT license): the parser of the
// syntax strings of the lexer's data and the generator of the syntax text
// that a mismatch error shows.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// syntaxNode is a node of a parsed syntax definition. Type is one of
// Group, Multiplier, Boolean, Type, Property, Keyword, AtKeyword,
// Function, String, Token, Comma, Combinator and Spaces.
type syntaxNode struct {
	Type string
	// Group
	Terms         []*syntaxNode
	Combinator    string
	DisallowEmpty bool
	Explicit      bool
	// Multiplier
	Comma    bool
	Min, Max int
	// Multiplier and Boolean
	Term *syntaxNode
	// Type, Property, Keyword, AtKeyword and Function
	Name string
	Opts *typeRange
	// String, Token and Combinator
	Value string
}

// typeRange is the range of a type, as <length [0,∞]>. A bound is nil
// for an infinite one, a float64, or a string when a unit follows the
// number.
type typeRange struct {
	Min, Max any
}

type syntaxError struct{ message string }

func (e *syntaxError) Error() string { return e.message }

type syntaxScanner struct {
	str u16
	pos int
}

func (s *syntaxScanner) charCodeAt(pos int) int { return s.str.get(pos) }
func (s *syntaxScanner) charCode() int          { return s.charCodeAt(s.pos) }
func (s *syntaxScanner) nextCharCode() int      { return s.charCodeAt(s.pos + 1) }

func isSyntaxNameCode(code int) bool {
	return code < 128 && (code >= 'a' && code <= 'z' || code >= 'A' && code <= 'Z' || code >= '0' && code <= '9' || code == '-')
}

func (s *syntaxScanner) findWsEnd(pos int) int {
	for ; pos < len(s.str); pos++ {
		c := s.str[pos]
		if c != 13 && c != 10 && c != 12 && c != 32 && c != 9 {
			break
		}
	}
	return pos
}

func (s *syntaxScanner) skipWs() { s.pos = s.findWsEnd(s.pos) }

func (s *syntaxScanner) substringToPos(end int) string {
	r := s.str[s.pos:end].String()
	s.pos = end
	return r
}

func (s *syntaxScanner) eat(code int) {
	if s.charCode() != code {
		s.error("Expect `" + string(rune(code)) + "`")
	}
	s.pos++
}

func (s *syntaxScanner) peek() string {
	if s.pos < len(s.str) {
		s.pos++
		return s.str[s.pos-1 : s.pos].String()
	}
	return ""
}

func (s *syntaxScanner) error(message string) {
	panic(&syntaxError{message})
}

func (s *syntaxScanner) scanWord() string {
	end := s.pos
	for ; end < len(s.str); end++ {
		if !isSyntaxNameCode(int(s.str[end])) {
			break
		}
	}
	if s.pos == end {
		s.error("Expect a keyword")
	}
	return s.substringToPos(end)
}

func (s *syntaxScanner) scanNumber() string {
	end := s.pos
	for ; end < len(s.str); end++ {
		if c := s.str[end]; c < 48 || c > 57 {
			break
		}
	}
	if s.pos == end {
		s.error("Expect a number")
	}
	return s.substringToPos(end)
}

func (s *syntaxScanner) scanString() string {
	end := -1
	for i := s.pos + 1; i < len(s.str); i++ {
		if s.str[i] == '\'' {
			end = i
			break
		}
	}
	if end == -1 {
		s.pos = len(s.str)
		s.error("Expect an apostrophe")
	}
	return s.substringToPos(end + 1)
}

func readMultiplierRange(s *syntaxScanner) (int, int) {
	s.eat('{')
	s.skipWs()
	min := s.scanNumber()
	max := ""
	s.skipWs()
	if s.charCode() == ',' {
		s.pos++
		s.skipWs()
		if s.charCode() != '}' {
			max = s.scanNumber()
			s.skipWs()
		}
	} else {
		max = min
	}
	s.eat('}')
	minN, _ := strconv.Atoi(min)
	maxN := 0
	if max != "" {
		maxN, _ = strconv.Atoi(max)
	}
	return minN, maxN
}

func readMultiplier(s *syntaxScanner) *syntaxNode {
	var min, max int
	comma := false
	switch s.charCode() {
	case '*':
		s.pos++
		min, max = 0, 0
	case '+':
		s.pos++
		min, max = 1, 0
	case '?':
		s.pos++
		min, max = 0, 1
	case '#':
		s.pos++
		comma = true
		switch s.charCode() {
		case '{':
			min, max = readMultiplierRange(s)
		case '?':
			s.pos++
			min, max = 0, 0
		default:
			min, max = 1, 0
		}
	case '{':
		min, max = readMultiplierRange(s)
	default:
		return nil
	}
	return &syntaxNode{Type: "Multiplier", Comma: comma, Min: min, Max: max}
}

func maybeMultiplied(s *syntaxScanner, node *syntaxNode) *syntaxNode {
	multiplier := readMultiplier(s)
	if multiplier != nil {
		multiplier.Term = node
		if s.charCode() == '#' && s.charCodeAt(s.pos-1) == '+' {
			return maybeMultiplied(s, multiplier)
		}
		return multiplier
	}
	return node
}

func maybeToken(s *syntaxScanner) *syntaxNode {
	ch := s.peek()
	if ch == "" {
		return nil
	}
	return maybeMultiplied(s, &syntaxNode{Type: "Token", Value: ch})
}

func readProperty(s *syntaxScanner) *syntaxNode {
	s.eat('<')
	s.eat('\'')
	name := s.scanWord()
	s.eat('\'')
	s.eat('>')
	return maybeMultiplied(s, &syntaxNode{Type: "Property", Name: name})
}

const infinity = 8734

func readTypeRange(s *syntaxScanner) *typeRange {
	var min, max any
	sign := 1.0
	s.eat('[')
	if s.charCode() == '-' {
		s.peek()
		sign = -1
	}
	if sign == -1 && s.charCode() == infinity {
		s.peek()
	} else {
		n, _ := strconv.ParseFloat(s.scanNumber(), 64)
		min = sign * n
		if isSyntaxNameCode(s.charCode()) {
			min = jsNumberString(sign*n) + s.scanWord()
		}
	}
	s.skipWs()
	s.eat(',')
	s.skipWs()
	if s.charCode() == infinity {
		s.peek()
	} else {
		sign = 1
		if s.charCode() == '-' {
			s.peek()
			sign = -1
		}
		n, _ := strconv.ParseFloat(s.scanNumber(), 64)
		max = sign * n
		if isSyntaxNameCode(s.charCode()) {
			max = jsNumberString(sign*n) + s.scanWord()
		}
	}
	s.eat(']')
	return &typeRange{Min: min, Max: max}
}

func readType(s *syntaxScanner) *syntaxNode {
	s.eat('<')
	name := s.scanWord()
	if name == "boolean-expr" {
		s.eat('[')
		group := readImplicitGroup(s, ']')
		s.eat(']')
		s.eat('>')
		term := group
		if len(group.Terms) == 1 {
			term = group.Terms[0]
		}
		return maybeMultiplied(s, &syntaxNode{Type: "Boolean", Term: term})
	}
	if s.charCode() == '(' && s.nextCharCode() == ')' {
		s.pos += 2
		name += "()"
	}
	var opts *typeRange
	if s.charCodeAt(s.findWsEnd(s.pos)) == '[' {
		s.skipWs()
		opts = readTypeRange(s)
	}
	s.eat('>')
	return maybeMultiplied(s, &syntaxNode{Type: "Type", Name: name, Opts: opts})
}

func readKeywordOrFunction(s *syntaxScanner) *syntaxNode {
	name := s.scanWord()
	if s.charCode() == '(' {
		s.pos++
		return &syntaxNode{Type: "Function", Name: name}
	}
	return maybeMultiplied(s, &syntaxNode{Type: "Keyword", Name: name})
}

var combinatorPrecedence = map[string]int{" ": 1, "&&": 2, "||": 3, "|": 4}

func regroupTerms(terms *[]*syntaxNode, combinators map[string]bool) string {
	var list []string
	for c := range combinators {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool { return combinatorPrecedence[list[i]] < combinatorPrecedence[list[j]] })
	combinator := ""
	t := *terms
	for len(list) > 0 {
		combinator = list[0]
		list = list[1:]
		i, subgroupStart := 0, 0
		for ; i < len(t); i++ {
			term := t[i]
			if term.Type != "Combinator" {
				continue
			}
			if term.Value == combinator {
				if subgroupStart == -1 {
					subgroupStart = i - 1
				}
				t = append(t[:i], t[i+1:]...)
				i--
			} else {
				if subgroupStart != -1 && i-subgroupStart > 1 {
					group := &syntaxNode{Type: "Group", Terms: append([]*syntaxNode(nil), t[subgroupStart:i]...), Combinator: combinator}
					t = append(t[:subgroupStart], append([]*syntaxNode{group}, t[i:]...)...)
					i = subgroupStart + 1
				}
				subgroupStart = -1
			}
		}
		if subgroupStart != -1 && len(list) > 0 {
			group := &syntaxNode{Type: "Group", Terms: append([]*syntaxNode(nil), t[subgroupStart:i]...), Combinator: combinator}
			t = append(t[:subgroupStart], append([]*syntaxNode{group}, t[i:]...)...)
		}
	}
	*terms = t
	return combinator
}

func readImplicitGroup(s *syntaxScanner, stopCharCode int) *syntaxNode {
	combinators := map[string]bool{}
	var terms []*syntaxNode
	var prevToken *syntaxNode
	prevTokenPos := s.pos
	for s.charCode() != stopCharCode {
		token := peekSyntax(s, stopCharCode)
		if token == nil {
			break
		}
		if token.Type == "Spaces" {
			continue
		}
		if token.Type == "Combinator" {
			if prevToken == nil || prevToken.Type == "Combinator" {
				s.pos = prevTokenPos
				s.error("Unexpected combinator")
			}
			combinators[token.Value] = true
		} else if prevToken != nil && prevToken.Type != "Combinator" {
			combinators[" "] = true
			terms = append(terms, &syntaxNode{Type: "Combinator", Value: " "})
		}
		terms = append(terms, token)
		prevToken = token
		prevTokenPos = s.pos
	}
	if prevToken != nil && prevToken.Type == "Combinator" {
		s.pos -= prevTokenPos
		s.error("Unexpected combinator")
	}
	combinator := regroupTerms(&terms, combinators)
	if combinator == "" {
		combinator = " "
	}
	return &syntaxNode{Type: "Group", Terms: terms, Combinator: combinator}
}

func readGroup(s *syntaxScanner, stopCharCode int) *syntaxNode {
	s.eat('[')
	result := readImplicitGroup(s, stopCharCode)
	s.eat(']')
	result.Explicit = true
	if s.charCode() == '!' {
		s.pos++
		result.DisallowEmpty = true
	}
	return result
}

func peekSyntax(s *syntaxScanner, stopCharCode int) *syntaxNode {
	code := s.charCode()
	switch code {
	case ']':
	case '[':
		return maybeMultiplied(s, readGroup(s, stopCharCode))
	case '<':
		if s.nextCharCode() == '\'' {
			return readProperty(s)
		}
		return readType(s)
	case '|':
		n := 1
		if s.nextCharCode() == '|' {
			n = 2
		}
		return &syntaxNode{Type: "Combinator", Value: s.substringToPos(s.pos + n)}
	case '&':
		s.pos++
		s.eat('&')
		return &syntaxNode{Type: "Combinator", Value: "&&"}
	case ',':
		s.pos++
		return &syntaxNode{Type: "Comma"}
	case '\'':
		return maybeMultiplied(s, &syntaxNode{Type: "String", Value: s.scanString()})
	case ' ', '\t', '\n', '\r', '\f':
		return &syntaxNode{Type: "Spaces", Value: s.substringToPos(s.findWsEnd(s.pos))}
	case '@':
		code = s.nextCharCode()
		if isSyntaxNameCode(code) {
			s.pos++
			return &syntaxNode{Type: "AtKeyword", Name: s.scanWord()}
		}
		return maybeToken(s)
	case '*', '+', '?', '#', '!':
	case '{':
		code = s.nextCharCode()
		if code < 48 || code > 57 {
			return maybeToken(s)
		}
	default:
		if isSyntaxNameCode(code) {
			return readKeywordOrFunction(s)
		}
		return maybeToken(s)
	}
	return nil
}

// parseSyntax parses a syntax definition.
func parseSyntax(source string) (result *syntaxNode, err error) {
	defer func() {
		if r := recover(); r != nil {
			se, ok := r.(*syntaxError)
			if !ok {
				panic(r)
			}
			err = se
		}
	}()
	s := &syntaxScanner{str: toU16(source)}
	result = readImplicitGroup(s, -1)
	if s.pos != len(s.str) {
		s.error("Unexpected input")
	}
	if len(result.Terms) == 1 && result.Terms[0].Type == "Group" {
		return result.Terms[0], nil
	}
	return result, nil
}

func mustParseSyntax(source string) *syntaxNode {
	n, err := parseSyntax(source)
	if err != nil {
		panic(fmt.Sprintf("css: syntax %q: %v", source, err))
	}
	return n
}

// generateSyntax returns the text of a syntax definition as CSSTree's
// generate() writes it without options.
func generateSyntax(node *syntaxNode) string {
	switch node.Type {
	case "Group":
		combinator := node.Combinator
		if combinator != " " {
			combinator = " " + combinator + " "
		}
		parts := make([]string, len(node.Terms))
		for i, t := range node.Terms {
			parts[i] = generateSyntax(t)
		}
		result := strings.Join(parts, combinator)
		if node.Explicit {
			if strings.HasPrefix(result, ",") {
				result = "[" + result + " ]"
			} else {
				result = "[ " + result + " ]"
			}
		}
		if node.DisallowEmpty {
			result += "!"
		}
		return result
	case "Multiplier":
		return generateSyntax(node.Term) + generateMultiplier(node)
	case "Boolean":
		return "<boolean-expr[" + generateSyntax(node.Term) + "]>"
	case "Type":
		opts := ""
		if node.Opts != nil {
			opts = " [" + rangeBound(node.Opts.Min, "-∞") + "," + rangeBound(node.Opts.Max, "∞") + "]"
		}
		return "<" + node.Name + opts + ">"
	case "Property":
		return "<'" + node.Name + "'>"
	case "Keyword":
		return node.Name
	case "AtKeyword":
		return "@" + node.Name
	case "Function":
		return node.Name + "("
	case "String", "Token":
		return node.Value
	case "Comma":
		return ","
	}
	panic("css: unknown syntax node type " + node.Type)
}

func rangeBound(v any, infinite string) string {
	switch v := v.(type) {
	case nil:
		return infinite
	case float64:
		return jsNumberString(v)
	case string:
		return v
	}
	return ""
}

func generateMultiplier(m *syntaxNode) string {
	switch {
	case m.Min == 0 && m.Max == 0:
		if m.Comma {
			return "#?"
		}
		return "*"
	case m.Min == 0 && m.Max == 1:
		return "?"
	case m.Min == 1 && m.Max == 0:
		if m.Comma {
			return "#"
		}
		return "+"
	case m.Min == 1 && m.Max == 1:
		return ""
	}
	prefix := ""
	if m.Comma {
		prefix = "#"
	}
	if m.Min == m.Max {
		return prefix + "{" + strconv.Itoa(m.Min) + "}"
	}
	max := ""
	if m.Max != 0 {
		max = strconv.Itoa(m.Max)
	}
	return prefix + "{" + strconv.Itoa(m.Min) + "," + max + "}"
}

// jsNumberString is JavaScript's String() of a number.
func jsNumberString(f float64) string { return jsvalue.NumberToString(f) }
