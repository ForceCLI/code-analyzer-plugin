package css

// skyfire's csstree leaves the prelude of @layer, and the prelude of
// @import when it has a media query list, as a Raw node, where CSSTree
// builds LayerList, Layer and the nodes of the import prelude. The
// functions here find in the tokens of the Raw text what CSSTree's parsers
// (lib/syntax/node/LayerList.js, Layer.js and lib/syntax/atrule/import.js)
// build there and the rules read.

import "github.com/octoberswimmer/skyfire/csstree"

type layerName struct {
	name string
	loc  csstree.Loc
}

type rawToken struct{ kind, start, end int }

type rawScanner struct {
	raw    *csstree.Raw
	src    u16
	tokens []rawToken
	i      int
}

func newRawScanner(raw *csstree.Raw) *rawScanner {
	s := &rawScanner{raw: raw, src: toU16(raw.Value)}
	tokenize(s.src, func(kind, start, end int) { s.tokens = append(s.tokens, rawToken{kind, start, end}) })
	return s
}

func (s *rawScanner) eof() bool { return s.i >= len(s.tokens) }

func (s *rawScanner) is(kind int) bool { return !s.eof() && s.tokens[s.i].kind == kind }

func (s *rawScanner) text(t rawToken) string { return s.src[t.start:t.end].String() }

// nonSC returns the index of the first token from i that is not white
// space or a comment.
func (s *rawScanner) nonSC(i int) int {
	for i < len(s.tokens) && (s.tokens[i].kind == tWhiteSpace || s.tokens[i].kind == tComment) {
		i++
	}
	return i
}

func (s *rawScanner) skipSC() { s.i = s.nonSC(s.i) }

func (s *rawScanner) position(offset int) csstree.Position {
	return buildLoc(s.raw.Loc.Start, s.src[:offset].String())
}

// balancedEnd returns the index after the token that closes the function
// or parenthesis token at i, or the number of tokens.
func (s *rawScanner) balancedEnd(i int) int {
	depth := 0
	for ; i < len(s.tokens); i++ {
		switch s.tokens[i].kind {
		case tFunction, tLeftParenthesis:
			depth++
		case tRightParenthesis:
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s.tokens)
}

// layer parses a Layer at the current token: identifiers joined by "."
// with nothing between them. It returns nil when there is none, where
// CSSTree's parse fails.
func (s *rawScanner) layer() *layerName {
	if !s.is(tIdent) {
		return nil
	}
	start := s.tokens[s.i].start
	name := s.text(s.tokens[s.i])
	s.i++
	for s.is(tDelim) && s.src[s.tokens[s.i].start] == '.' {
		s.i++
		if !s.is(tIdent) {
			return nil
		}
		name += "." + s.text(s.tokens[s.i])
		s.i++
	}
	end := s.tokens[s.i-1].end
	return &layerName{name, csstree.Loc{Start: s.position(start), End: s.position(end)}}
}

// rawLayerList returns the Layer nodes of a Raw @layer prelude, or nil
// when CSSTree's LayerList parse fails, which leaves the prelude Raw
// upstream too.
func rawLayerList(raw *csstree.Raw) []layerName {
	if raw == nil || raw.Loc == nil {
		return nil
	}
	s := newRawScanner(raw)
	var layers []layerName
	s.skipSC()
	for !s.eof() {
		l := s.layer()
		if l == nil {
			return nil
		}
		layers = append(layers, *l)
		next := s.nonSC(s.i)
		if next >= len(s.tokens) || s.tokens[next].kind != tComma {
			s.i = next
			break
		}
		s.i = next + 1
		s.skipSC()
	}
	if !s.eof() {
		return nil
	}
	return layers
}

// importPrelude is what the rules read of an @import's prelude: its first
// child (the url or string), its second child when it is the layer
// keyword or a layer() function, and the Layer node in layer() when the
// prelude is Raw.
type importPrelude struct {
	first, second csstree.Node
	layer         *layerName
}

func importPreludeOf(prelude csstree.Node) importPrelude {
	switch p := prelude.(type) {
	case *csstree.AtrulePrelude:
		var result importPrelude
		if len(p.Children) > 0 {
			result.first = p.Children[0]
		}
		if len(p.Children) > 1 {
			result.second = p.Children[1]
		}
		return result
	case *csstree.Raw:
		if p.Loc != nil {
			return rawImportPrelude(newRawScanner(p))
		}
	}
	return importPrelude{}
}

func rawImportPrelude(s *rawScanner) importPrelude {
	var result importPrelude
	s.skipSC()
	if s.eof() {
		return result
	}
	t := s.tokens[s.i]
	end := s.i + 1
	switch {
	case t.kind == tString || t.kind == tURL:
	case t.kind == tFunction && cmpStr(s.src, t.start, t.end, "url("):
		end = s.balancedEnd(s.i)
	default:
		return result
	}
	// The url or string, decoded as CSSTree decodes it.
	if v, err := csstree.ParseValue(s.src[t.start:s.tokens[end-1].end].String()); err == nil && v != nil && len(v.Children) == 1 {
		result.first = v.Children[0]
	}
	s.i = end
	s.skipSC()
	if s.eof() {
		return result
	}
	t = s.tokens[s.i]
	loc := func(from, to int) *csstree.Loc {
		return &csstree.Loc{Start: s.position(from), End: s.position(to)}
	}
	switch {
	case t.kind == tIdent && cmpStr(s.src, t.start, t.end, "layer"):
		result.second = &csstree.Identifier{Base: csstree.Base{Loc: loc(t.start, t.end)}, Name: s.text(t)}
	case t.kind == tFunction && cmpStr(s.src, t.start, t.end, "layer("):
		fnEnd := s.balancedEnd(s.i)
		result.second = &csstree.Function{Base: csstree.Base{Loc: loc(t.start, s.tokens[fnEnd-1].end)}, Name: s.src[t.start : t.end-1].String()}
		// The argument of layer() is a Layer followed by ")"; otherwise
		// CSSTree gives it as Raw.
		s.i++
		s.skipSC()
		if l := s.layer(); l != nil {
			s.skipSC()
			if s.i < fnEnd && s.is(tRightParenthesis) && s.i == fnEnd-1 {
				result.layer = l
			}
		}
	}
	return result
}
