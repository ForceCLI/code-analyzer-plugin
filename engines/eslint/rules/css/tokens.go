package css

// The tokens the lexer matches (lib/lexer/prepare-tokens.js of CSSTree
// 3.6.9, MIT license): a value given as text is tokenized; a value given as
// a node is generated with CSSTree's generator in its default "safe" mode
// (lib/generator/create.js, token-before.js and the generate functions of
// lib/syntax/node), and each token it emits records the node that emitted
// it.

import (
	"strconv"
	"strings"

	"github.com/octoberswimmer/skyfire/csstree"
)

type token struct {
	kind  int
	value string
	// node is the node whose generate function emitted the token, or nil
	// for the white space the generator inserts and for tokens of text.
	node csstree.Node
}

func stringToTokens(s string) []token {
	src := toU16(s)
	var tokens []token
	tokenize(src, func(kind, start, end int) {
		tokens = append(tokens, token{kind: kind, value: src[start:end].String()})
	})
	return tokens
}

type pairKey struct{ prev, next int }

func pairCode(v any) int {
	switch v := v.(type) {
	case int:
		return v
	case string:
		return charTypeCode(v)
	}
	return 0
}

func charTypeCode(s string) int {
	c := toU16(s).at(0)
	if c < 0 {
		// NaN << 8 is 0
		return 0
	}
	if c > 0x7F {
		return 0x8000
	}
	return c << 8
}

var safePairs = [][2]any{
	{tIdent, tIdent}, {tIdent, tFunction}, {tIdent, tURL}, {tIdent, tBadURL}, {tIdent, "-"}, {tIdent, tNumber},
	{tIdent, tPercentage}, {tIdent, tDimension}, {tIdent, tCDC}, {tIdent, tLeftParenthesis},
	{tAtKeyword, tIdent}, {tAtKeyword, tFunction}, {tAtKeyword, tURL}, {tAtKeyword, tBadURL}, {tAtKeyword, "-"},
	{tAtKeyword, tNumber}, {tAtKeyword, tPercentage}, {tAtKeyword, tDimension}, {tAtKeyword, tCDC},
	{tHash, tIdent}, {tHash, tFunction}, {tHash, tURL}, {tHash, tBadURL}, {tHash, "-"}, {tHash, tNumber},
	{tHash, tPercentage}, {tHash, tDimension}, {tHash, tCDC},
	{tDimension, tIdent}, {tDimension, tFunction}, {tDimension, tURL}, {tDimension, tBadURL}, {tDimension, "-"},
	{tDimension, tNumber}, {tDimension, tPercentage}, {tDimension, tDimension}, {tDimension, tCDC},
	{"#", tIdent}, {"#", tFunction}, {"#", tURL}, {"#", tBadURL}, {"#", "-"}, {"#", tNumber}, {"#", tPercentage},
	{"#", tDimension}, {"#", tCDC},
	{"-", tIdent}, {"-", tFunction}, {"-", tURL}, {"-", tBadURL}, {"-", "-"}, {"-", tNumber}, {"-", tPercentage},
	{"-", tDimension}, {"-", tCDC},
	{tNumber, tIdent}, {tNumber, tFunction}, {tNumber, tURL}, {tNumber, tBadURL}, {tNumber, tNumber},
	{tNumber, tPercentage}, {tNumber, tDimension}, {tNumber, "%"}, {tNumber, tCDC},
	{"@", tIdent}, {"@", tFunction}, {"@", tURL}, {"@", tBadURL}, {"@", "-"}, {"@", tCDC},
	{".", tNumber}, {".", tPercentage}, {".", tDimension},
	{"+", tNumber}, {"+", tPercentage}, {"+", tDimension},
	{"/", "*"},
	// safe mode only
	{tIdent, tHash}, {tDimension, tHash}, {tHash, tHash}, {tAtKeyword, tLeftParenthesis}, {tAtKeyword, tString},
	{tAtKeyword, tColon}, {tPercentage, tPercentage}, {tPercentage, tDimension}, {tPercentage, tFunction},
	{tPercentage, "-"}, {tRightParenthesis, tIdent}, {tRightParenthesis, tFunction}, {tRightParenthesis, tPercentage},
	{tRightParenthesis, tDimension}, {tRightParenthesis, tHash}, {tRightParenthesis, "-"},
}

var whiteSpaceRequired = func() map[pairKey]bool {
	m := map[pairKey]bool{}
	for _, p := range safePairs {
		m[pairKey{pairCode(p[0]), pairCode(p[1])}] = true
	}
	return m
}()

type tokenGenerator struct {
	tokens   []token
	prevCode int
	current  csstree.Node
}

// nodeToTokens returns the tokens CSSTree's generator emits for a node.
func nodeToTokens(n csstree.Node) []token {
	g := &tokenGenerator{}
	g.node(n)
	return g.tokens
}

func (g *tokenGenerator) emit(value string, kind int, auto bool) {
	var node csstree.Node
	if !auto {
		node = g.current
	}
	g.tokens = append(g.tokens, token{kind: kind, value: value, node: node})
}

func (g *tokenGenerator) token(kind int, value string) {
	nextCode := kind
	if kind == tDelim {
		nextCode = charTypeCode(value)
	}
	nextCharCode := toU16(value).at(0)
	var emitWs bool
	if (nextCharCode == '-' && kind != tIdent && kind != tFunction && kind != tCDC) || nextCharCode == '+' {
		emitWs = whiteSpaceRequired[pairKey{g.prevCode, nextCharCode << 8}]
	} else {
		emitWs = whiteSpaceRequired[pairKey{g.prevCode, nextCode}]
	}
	if emitWs {
		g.emit(" ", tWhiteSpace, true)
	}
	g.prevCode = nextCode
	g.emit(value, kind, false)
	if kind == tDelim && strings.HasPrefix(value, "\\") {
		g.emit("\n", tWhiteSpace, true)
	}
}

func (g *tokenGenerator) tokenize(chunk string) {
	src := toU16(chunk)
	tokenize(src, func(kind, start, end int) {
		g.token(kind, src[start:end].String())
	})
}

func (g *tokenGenerator) children(list []csstree.Node, delimiter func(prev csstree.Node)) {
	for i, c := range list {
		if i > 0 && delimiter != nil {
			delimiter(list[i-1])
		}
		g.node(c)
	}
}

func (g *tokenGenerator) node(n csstree.Node) {
	saved := g.current
	g.current = n
	defer func() { g.current = saved }()
	switch n := n.(type) {
	case *csstree.AnPlusB:
		if n.A != nil && *n.A != "" {
			var a string
			switch *n.A {
			case "+1", "1":
				a = "n"
			case "-1":
				a = "-n"
			default:
				a = *n.A + "n"
			}
			if n.B != nil && *n.B != "" {
				b := *n.B
				if b[0] != '-' && b[0] != '+' {
					b = "+" + b
				}
				g.tokenize(a + b)
			} else {
				g.tokenize(a)
			}
		} else if n.B != nil {
			g.tokenize(*n.B)
		}
	case *csstree.Atrule:
		g.token(tAtKeyword, "@"+n.Name)
		if n.Prelude != nil {
			g.node(n.Prelude)
		}
		if n.Block != nil {
			g.node(n.Block)
		} else {
			g.token(tSemicolon, ";")
		}
	case *csstree.AtrulePrelude:
		g.children(n.Children, nil)
	case *csstree.AttributeSelector:
		g.token(tDelim, "[")
		g.node(n.Name)
		if n.Matcher != nil {
			g.tokenize(*n.Matcher)
			g.node(n.Value)
		}
		if n.Flags != nil {
			g.token(tIdent, *n.Flags)
		}
		g.token(tDelim, "]")
	case *csstree.Block:
		g.token(tLeftCurlyBracket, "{")
		g.children(n.Children, func(prev csstree.Node) {
			if _, ok := prev.(*csstree.Declaration); ok {
				g.token(tSemicolon, ";")
			}
		})
		g.token(tRightCurlyBracket, "}")
	case *csstree.Brackets:
		g.token(tDelim, "[")
		g.children(n.Children, nil)
		g.token(tDelim, "]")
	case *csstree.CDC:
		g.token(tCDC, "-->")
	case *csstree.CDO:
		g.token(tCDO, "<!--")
	case *csstree.ClassSelector:
		g.token(tDelim, ".")
		g.token(tIdent, n.Name)
	case *csstree.Combinator:
		g.tokenize(n.Name)
	case *csstree.Comment:
		g.token(tComment, "/*"+n.Value+"*/")
	case *csstree.Condition:
		for _, c := range n.Children {
			if _, ok := c.(*csstree.Condition); ok {
				g.token(tLeftParenthesis, "(")
				g.node(c)
				g.token(tRightParenthesis, ")")
			} else {
				g.node(c)
			}
		}
	case *csstree.Declaration:
		g.token(tIdent, n.Property)
		g.token(tColon, ":")
		g.node(n.Value)
		switch imp := n.Important.(type) {
		case bool:
			if imp {
				g.token(tDelim, "!")
				g.token(tIdent, "important")
			}
		case string:
			if imp != "" {
				g.token(tDelim, "!")
				g.token(tIdent, imp)
			}
		}
	case *csstree.Dimension:
		g.token(tDimension, n.Value+n.Unit)
	case *csstree.Feature:
		g.token(tLeftParenthesis, "(")
		g.token(tIdent, n.Name)
		if n.Value != nil {
			g.token(tColon, ":")
			g.node(n.Value)
		}
		g.token(tRightParenthesis, ")")
	case *csstree.FeatureFunction:
		g.token(tFunction, n.Feature+"(")
		g.node(n.Value)
		g.token(tRightParenthesis, ")")
	case *csstree.FeatureRange:
		g.token(tLeftParenthesis, "(")
		g.node(n.Left)
		g.tokenize(n.LeftComparison)
		g.node(n.Middle)
		if n.Right != nil {
			if n.RightComparison != nil {
				g.tokenize(*n.RightComparison)
			}
			g.node(n.Right)
		}
		g.token(tRightParenthesis, ")")
	case *csstree.Function:
		g.token(tFunction, n.Name+"(")
		g.children(n.Children, nil)
		g.token(tRightParenthesis, ")")
	case *csstree.GeneralEnclosed:
		if n.Function != nil && *n.Function != "" {
			g.token(tFunction, *n.Function+"(")
		} else {
			g.token(tLeftParenthesis, "(")
		}
		g.children(n.Children, nil)
		g.token(tRightParenthesis, ")")
	case *csstree.Hash:
		g.token(tHash, "#"+n.Value)
	case *csstree.Identifier:
		g.token(tIdent, n.Name)
	case *csstree.IdSelector:
		g.token(tDelim, "#"+n.Name)
	case *csstree.Layer:
		g.tokenize(n.Name)
	case *csstree.LayerList:
		g.children(n.Children, func(csstree.Node) { g.token(tComma, ",") })
	case *csstree.MediaQuery:
		if n.MediaType != nil && *n.MediaType != "" {
			if n.Modifier != nil && *n.Modifier != "" {
				g.token(tIdent, *n.Modifier)
			}
			g.token(tIdent, *n.MediaType)
			if n.Condition != nil {
				g.token(tIdent, "and")
				g.node(n.Condition)
			}
		} else if n.Condition != nil {
			g.node(n.Condition)
		}
	case *csstree.MediaQueryList:
		g.children(n.Children, func(csstree.Node) { g.token(tComma, ",") })
	case *csstree.NestingSelector:
		g.token(tDelim, "&")
	case *csstree.Nth:
		g.node(n.Nth)
		if n.Selector != nil {
			g.token(tIdent, "of")
			g.node(n.Selector)
		}
	case *csstree.Number:
		g.token(tNumber, n.Value)
	case *csstree.Operator:
		g.tokenize(n.Value)
	case *csstree.Parentheses:
		g.token(tLeftParenthesis, "(")
		g.children(n.Children, nil)
		g.token(tRightParenthesis, ")")
	case *csstree.Percentage:
		g.token(tPercentage, n.Value+"%")
	case *csstree.PseudoClassSelector:
		g.token(tColon, ":")
		g.pseudo(n.Name, n.Children)
	case *csstree.PseudoElementSelector:
		g.token(tColon, ":")
		g.token(tColon, ":")
		g.pseudo(n.Name, n.Children)
	case *csstree.Ratio:
		// CSSTree's generator throws for a Ratio without a right term; its
		// parser builds none in a tree it returns.
		g.node(n.Left)
		g.token(tDelim, "/")
		if n.Right != nil {
			g.node(n.Right)
		}
	case *csstree.Raw:
		g.tokenize(n.Value)
	case *csstree.Rule:
		g.node(n.Prelude)
		g.node(n.Block)
	case *csstree.Scope:
		if n.Root != nil {
			g.token(tLeftParenthesis, "(")
			g.node(n.Root)
			g.token(tRightParenthesis, ")")
		}
		if n.Limit != nil {
			g.token(tIdent, "to")
			g.token(tLeftParenthesis, "(")
			g.node(n.Limit)
			g.token(tRightParenthesis, ")")
		}
	case *csstree.Selector:
		g.children(n.Children, nil)
	case *csstree.SelectorList:
		g.children(n.Children, func(csstree.Node) { g.token(tComma, ",") })
	case *csstree.String:
		g.token(tString, encodeString(n.Value))
	case *csstree.StyleSheet:
		g.children(n.Children, nil)
	case *csstree.SupportsDeclaration:
		g.token(tLeftParenthesis, "(")
		g.node(n.Declaration)
		g.token(tRightParenthesis, ")")
	case *csstree.TypeSelector:
		g.tokenize(n.Name)
	case *csstree.UnicodeRange:
		g.tokenize(n.Value)
	case *csstree.Url:
		g.token(tURL, encodeURL(n.Value))
	case *csstree.Value:
		g.children(n.Children, nil)
	case *csstree.WhiteSpace:
		g.token(tWhiteSpace, n.Value)
	}
}

func (g *tokenGenerator) pseudo(name string, children []csstree.Node) {
	if children == nil {
		g.token(tIdent, name)
		return
	}
	g.token(tFunction, name+"(")
	g.children(children, nil)
	g.token(tRightParenthesis, ")")
}

func encodeEscapes(s string, special func(r rune) bool, wsAlsoNeedsSpace bool) string {
	var b strings.Builder
	wsBeforeHexIsNeeded := false
	for _, r := range s {
		switch {
		case r == 0:
			b.WriteRune('�')
			continue
		case r <= 0x1f || r == 0x7f:
			b.WriteString("\\" + strconv.FormatInt(int64(r), 16))
			wsBeforeHexIsNeeded = true
			continue
		case special(r):
			b.WriteByte('\\')
			b.WriteRune(r)
			wsBeforeHexIsNeeded = false
		default:
			if wsBeforeHexIsNeeded && (r < 0x80 && isHexDigit(int(r)) || wsAlsoNeedsSpace && r < 0x80 && isWhiteSpace(int(r))) {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			wsBeforeHexIsNeeded = false
		}
	}
	return b.String()
}

func encodeString(s string) string {
	return `"` + encodeEscapes(s, func(r rune) bool { return r == '"' || r == '\\' }, true) + `"`
}

func encodeURL(s string) string {
	return "url(" + encodeEscapes(s, func(r rune) bool {
		return r == ' ' || r == '\\' || r == '"' || r == '\'' || r == '(' || r == ')'
	}, false) + ")"
}
