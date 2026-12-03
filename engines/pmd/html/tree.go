package html

// The tree is built as jsoup 1.23.2's XmlTreeBuilder builds it
// (org/jsoup/parser/XmlTreeBuilder.java: insertElementFor,
// popStackToClose, insertCommentFor, insertCharacterFor, insertDoctypeFor,
// insertXmlDeclarationFor) and wrapped as PMD's HtmlTreeBuilder wraps
// jsoup's nodes; see the license notice in scan.go.

import "strings"

// voidElements are HTML's void elements, which have no content. jsoup's
// XML parser gives them the nodes that follow them up to the end tag of
// an enclosing element; the port does not (Options.Quirks does).
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"keygen": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

func isVoidElement(name string) bool { return voidElements[strings.ToLower(name)] }

// maxDepth is TreeBuilder.defaultMaxDepth, the most open elements jsoup
// keeps (enforceStackDepthLimit): before an element is inserted, the most
// recently opened elements are closed until fewer than maxDepth are open.
const maxDepth = 512

// build builds the tree of the tokens.
func build(toks []token, opts Options) *Node {
	doc := &Node{Type: DocumentNode, Name: "#document", closeEnd: -1, tagCloseStart: -1, tagCloseEnd: -1}
	var stack []*Node
	current := func() *Node {
		if len(stack) == 0 {
			return doc
		}
		return stack[len(stack)-1]
	}
	appendChild := func(n *Node) {
		p := current()
		n.Parent = p
		if n.closeEnd == 0 {
			n.closeEnd = -1
		}
		n.tagCloseStart, n.tagCloseEnd = -1, -1
		p.Children = append(p.Children, n)
	}
	// pendingVoid is a void element whose start tag was the last token; an
	// end tag of its name right after it is its end tag (<img></img>).
	var pendingVoid *Node
	for _, t := range toks {
		if pv := pendingVoid; pv != nil {
			pendingVoid = nil
			if t.kind == tkEnd && t.tag.name == pv.Name {
				pv.closeEnd = t.end
				pv.tagCloseStart, pv.tagCloseEnd = t.start, t.end
				continue
			}
		}
		switch t.kind {
		case tkStart:
			el := &Node{Type: ElementNode, Name: javaTrim(t.tag.name), Attrs: dedupe(t.tag.attrs), SelfClosing: t.tag.selfClosing, srcStart: t.start, srcEnd: t.end}
			if len(stack) >= maxDepth {
				stack = stack[:maxDepth-1]
			}
			appendChild(el)
			if t.tag.selfClosing {
				continue
			}
			if !opts.Quirks && isVoidElement(el.Name) {
				pendingVoid = el
				continue
			}
			stack = append(stack, el)
		case tkEnd:
			if t.closesRaw && len(stack) > 0 {
				// The end tag of a script or style element closes it in
				// any case.
				el := stack[len(stack)-1]
				el.closeEnd = t.end
				if strings.ToLower(el.Name) == strings.ToLower(t.tag.name) {
					el.tagCloseStart, el.tagCloseEnd = t.start, t.end
				}
				stack = stack[:len(stack)-1]
				continue
			}
			// popStackToClose
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].Name == t.tag.name {
					stack[i].closeEnd = t.end
					// TreeBuilder.trackNodePosition: each popped element
					// whose normal (lower case) name is the end tag's
					// gets the end tag's range.
					normal := strings.ToLower(t.tag.name)
					for _, el := range stack[i:] {
						if strings.ToLower(el.Name) == normal {
							el.tagCloseStart, el.tagCloseEnd = t.start, t.end
						}
					}
					stack = stack[:i]
					break
				}
			}
		case tkText, tkRawText:
			appendChild(&Node{Type: TextNode, Name: "#text", Text: t.text, srcStart: t.start, srcEnd: t.end})
		case tkCData:
			appendChild(&Node{Type: CDataNode, Name: "#cdata", Text: t.text, srcStart: t.start, srcEnd: t.end})
		case tkComment:
			appendChild(&Node{Type: CommentNode, Name: "#comment", Text: t.text, srcStart: t.start, srcEnd: t.end})
		case tkDoctype:
			appendChild(&Node{Type: DocumentTypeNode, Name: "#doctype", DoctypeName: t.doctype.name,
				PublicID: t.doctype.publicID, SystemID: t.doctype.systemID, srcStart: t.start, srcEnd: t.end})
		case tkDecl:
			appendChild(&Node{Type: XMLDeclarationNode, Name: "#declaration", DeclName: t.tag.name, Attrs: t.tag.attrs, srcStart: t.start, srcEnd: t.end})
		}
	}
	return doc
}

// dedupe is Attributes.deduplicate with case-sensitive names: the first
// attribute of each name is kept.
func dedupe(attrs []Attr) []Attr {
	var out []Attr
	for i, a := range attrs {
		dup := false
		for _, b := range attrs[:i] {
			if a.Name == b.Name {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, a)
		}
	}
	return out
}
