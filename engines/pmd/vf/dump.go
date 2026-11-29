package vf

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"
)

// dumpEscaper escapes as internal/refdump/VfRefDump.java does.
var dumpEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`)

// dumpString escapes s as VfRefDump does, and writes a lone surrogate as
// "?", as Java's UTF-8 encoder writes it.
func dumpString(s string) string {
	if !utf8.ValidString(s) {
		var b strings.Builder
		for i := 0; i < len(s); {
			if s[i] == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 {
				b.WriteByte('?')
				i += 3
				continue
			}
			r, size := utf8.DecodeRuneInString(s[i:])
			b.WriteRune(r)
			i += size
		}
		s = b.String()
	}
	return dumpEscaper.Replace(s)
}

// DumpTokens writes the tokens of the token manager alone for the
// normalized text, in the format of VfRefDump's "tokens" mode: each
// special token before its token, then the token, up to EOF; a lexical
// error ends the list with an ERROR line. With escapes, Java's unicode
// escapes are translated first, as JavaEscapeTranslator translates them
// for VfCpdLexer ("cpdtokens"); file is the path an invalid escape's
// message names.
func DumpTokens(b *strings.Builder, text, file string, escapes bool) {
	var doc *document
	if escapes {
		var err error
		if doc, err = translateEscapes(text, true); err != nil {
			fmt.Fprintf(b, "ERROR %s\n", dumpEscaper.Replace(err.(*MalformedSourceError).ProcessingError(file)))
			return
		}
	} else {
		doc = newDocument(text)
	}
	l := newLexer(doc)
	for {
		t, err := l.Next()
		if err != nil {
			fmt.Fprintf(b, "ERROR LexException: %s\n", dumpEscaper.Replace(err.Error()))
			return
		}
		for _, s := range t.Specials {
			dumpToken(b, doc, s, "special ")
		}
		dumpToken(b, doc, t, "")
		if t.Kind == kindEOF {
			return
		}
	}
}

func dumpToken(b *strings.Builder, doc *document, t *Token, prefix string) {
	bl, bc, el, ec := doc.tokenLocation(t)
	fmt.Fprintf(b, "%s%s\t%s\t%d:%d-%d:%d\n", prefix, t.KindName(), dumpString(t.Image), bl, bc, el, ec)
}

// DumpTree writes the tree in the format of VfRefDump's "tree" mode.
func DumpTree(b *strings.Builder, root *Node) {
	var dump func(n *Node, depth int)
	dump = func(n *Node, depth int) {
		fmt.Fprintf(b, "%d %s %d:%d-%d:%d", depth, n.XPathName(), n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn)
		var attrs []string
		for _, g := range n.Getters() {
			v := "<null>"
			if !g.Null {
				v = dumpString(g.Value)
			}
			attrs = append(attrs, " ["+g.Name+"="+v+"]")
		}
		slices.Sort(attrs)
		for _, a := range attrs {
			b.WriteString(a)
		}
		b.WriteByte('\n')
		for _, c := range n.Children {
			dump(c, depth+1)
		}
	}
	dump(root, 0)
}

// DumpParseTokens writes the tokens of the parse, from the first token of
// the root node to EOF, in the format of VfRefDump's "ptokens" mode.
func DumpParseTokens(b *strings.Builder, root *Node) {
	for t := root.First; t != nil; t = t.next {
		for _, s := range t.Specials {
			dumpToken(b, root.doc, s, "special ")
		}
		dumpToken(b, root.doc, t, "")
		if t.Kind == kindEOF {
			return
		}
	}
}

// TreeDump converts the tree for package treedump: each node with its
// attributes sorted by name, without the coordinates, null values written
// as empty strings, as PMD's XML tree renderer writes them.
func TreeDump(n *Node) *treedump.Node {
	d := &treedump.Node{Name: n.XPathName()}
	for _, g := range n.Getters() {
		switch g.Name {
		case "BeginLine", "BeginColumn", "EndLine", "EndColumn":
			continue
		}
		d.Attributes = append(d.Attributes, [2]string{g.Name, g.Value})
	}
	slices.SortFunc(d.Attributes, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	for _, c := range n.Children {
		d.Children = append(d.Children, TreeDump(c))
	}
	return d
}
