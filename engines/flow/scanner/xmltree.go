package scanner

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf16"
)

// NS is the Salesforce metadata namespace of flow XML.
const NS = "http://soap.sforce.com/2006/04/metadata"

// nsPrefix is the namespace in ElementTree's "{uri}" tag notation.
const nsPrefix = "{" + NS + "}"

// nsLen is the length of nsPrefix.  Python's get_tag removes this many
// characters from every tag, whatever its namespace.
const nsLen = 41

// Element is an XML element as ElementTree represents it: a tag in
// "{uri}local" form, the text before the first child, the children and the
// tail text after the element's end tag.  Text and Tail are empty where
// ElementTree has None; ElementTree never stores an empty string.
type Element struct {
	Space    string
	Local    string
	Attrs    []xml.Attr
	Text     string
	Tail     string
	Children []*Element
	Parent   *Element
	// Line is the line of the start tag, as expat's CurrentLineNumber
	// reports it in the start element handler.
	Line int
	// order is the position of the element in document order.
	order int
}

// Tag returns the tag in ElementTree's "{uri}local" form.
func (e *Element) Tag() string {
	if e.Space == "" {
		return e.Local
	}
	return "{" + e.Space + "}" + e.Local
}

// is reports whether e is in the metadata namespace with the local name.
func (e *Element) is(local string) bool {
	return e != nil && e.Space == NS && e.Local == local
}

// Iter returns e and its descendants in document order, as Element.iter().
func (e *Element) Iter() []*Element {
	var out []*Element
	var visit func(*Element)
	visit = func(x *Element) {
		out = append(out, x)
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit(e)
	return out
}

// descendants returns the descendants of e in document order, without e.
func (e *Element) descendants() []*Element {
	all := e.Iter()
	return all[1:]
}

// FindAllChildren returns the children in the metadata namespace with the
// local name: findall('./{ns}local').
func (e *Element) FindAllChildren(local string) []*Element {
	var out []*Element
	for _, c := range e.Children {
		if c.is(local) {
			out = append(out, c)
		}
	}
	return out
}

// FindChild returns the first child with the local name: find('{ns}local').
func (e *Element) FindChild(local string) *Element {
	for _, c := range e.Children {
		if c.is(local) {
			return c
		}
	}
	return nil
}

// FindAllDescendants returns the descendants with the local name in
// document order: findall('.//{ns}local').
func (e *Element) FindAllDescendants(local string) []*Element {
	var out []*Element
	for _, d := range e.descendants() {
		if d.is(local) {
			out = append(out, d)
		}
	}
	return out
}

// FindPath follows a path of child local names, returning the first
// element reached by find('./{ns}a/{ns}b').
func (e *Element) FindPath(locals ...string) *Element {
	all := e.FindAllPath(locals...)
	if len(all) == 0 {
		return nil
	}
	return all[0]
}

// FindAllPath returns every element reached by findall('./{ns}a/{ns}b'),
// in document order.
func (e *Element) FindAllPath(locals ...string) []*Element {
	current := []*Element{e}
	for _, l := range locals {
		var next []*Element
		for _, c := range current {
			next = append(next, c.FindAllChildren(l)...)
		}
		current = next
	}
	return current
}

// FindAllPathDescendants returns the elements reached by
// findall('.//{ns}first/{ns}rest...'), in document order.
func (e *Element) FindAllPathDescendants(first string, rest ...string) []*Element {
	var out []*Element
	for _, d := range e.FindAllDescendants(first) {
		out = append(out, d.FindAllPath(rest...)...)
	}
	return out
}

// ParseFile parses a flow file as CP.get_root does.
func ParseFile(path string) (*Element, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseBytes(data)
}

// ParseBytes parses an XML document into an Element tree with start-tag
// line numbers.  UTF-8, UTF-16 with a byte order mark, ISO-8859-1 and
// US-ASCII documents are read; expat reads the same set.
func ParseBytes(data []byte) (*Element, error) {
	data, err := toUTF8(data)
	if err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	// toUTF8 converted the document, so any declared encoding is read as is.
	d.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		return input, nil
	}
	var root *Element
	var stack []*Element
	var last *Element
	lastOffset := int64(0)
	line := 1
	var prev byte
	order := 0
	advance := func(to int64) {
		for i := lastOffset; i < to && i < int64(len(data)); i++ {
			b := data[i]
			if b == '\n' {
				if prev != '\r' {
					line++
				}
			} else if b == '\r' {
				line++
			}
			prev = b
		}
		if to > lastOffset {
			lastOffset = to
		}
	}
	for {
		advance(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			el := &Element{Space: t.Name.Space, Local: t.Name.Local, Line: line, order: order}
			order++
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				el.Attrs = append(el.Attrs, a)
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, fmt.Errorf("junk after document element: line %d", line)
				}
				root = el
			} else {
				parent := stack[len(stack)-1]
				el.Parent = parent
				parent.Children = append(parent.Children, el)
			}
			stack = append(stack, el)
			last = nil
		case xml.EndElement:
			last = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			if last != nil {
				last.Tail += string(t)
			} else {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no element found")
	}
	return root, nil
}

// toUTF8 converts a document with a UTF-16 byte order mark or an
// ISO-8859-1 declaration to UTF-8 and removes a UTF-8 byte order mark.
func toUTF8(data []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return data[3:], nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		big := data[0] == 0xFE
		body := data[2:]
		units := make([]uint16, len(body)/2)
		for i := range units {
			if big {
				units[i] = uint16(body[2*i])<<8 | uint16(body[2*i+1])
			} else {
				units[i] = uint16(body[2*i+1])<<8 | uint16(body[2*i])
			}
		}
		return []byte(string(utf16.Decode(units))), nil
	}
	end := bytes.Index(data, []byte("?>"))
	if bytes.HasPrefix(data, []byte("<?xml")) && end > 0 {
		decl := strings.ToLower(string(data[:end]))
		if strings.Contains(decl, "iso-8859-1") || strings.Contains(decl, "latin-1") || strings.Contains(decl, "latin1") {
			var b strings.Builder
			for _, c := range data {
				b.WriteRune(rune(c))
			}
			return []byte(b.String()), nil
		}
	}
	return data, nil
}

// CleanString removes the namespace declarations and prefixes that
// ElementTree writes, and turns "*" into "start", as clean_string does.
func CleanString(msg string) string {
	if msg == "*" {
		return "start"
	}
	msg = strings.ReplaceAll(msg, "<ns0:", "<")
	msg = strings.ReplaceAll(msg, "</ns0:", "</")
	msg = strings.ReplaceAll(msg, ` xmlns="http://soap.sforce.com/2006/04/metadata"`, "")
	msg = strings.ReplaceAll(msg, ` xmlns:ns0="http://soap.sforce.com/2006/04/metadata"`, "")
	msg = strings.ReplaceAll(msg, "&lt;ns0:", "&lt;")
	msg = strings.ReplaceAll(msg, "&lt;/ns0:", "&lt;")
	return msg
}

// ToString serializes an element as ElementTree.tostring(elem,
// encoding='unicode') does, then strips and cleans it as CP.to_string.
func ToString(e *Element) string {
	return CleanString(strings.TrimSpace(serialize(e)))
}

var knownNamespaces = map[string]string{
	"http://www.w3.org/XML/1998/namespace":        "xml",
	"http://www.w3.org/1999/xhtml":                "html",
	"http://www.w3.org/1999/02/22-rdf-syntax-ns#": "rdf",
	"http://schemas.xmlsoap.org/wsdl/":            "wsdl",
	"http://www.w3.org/2001/XMLSchema":            "xs",
	"http://www.w3.org/2001/XMLSchema-instance":   "xsi",
	"http://purl.org/dc/elements/1.1/":            "dc",
}

func serialize(e *Element) string {
	namespaces := map[string]string{}
	count := 0
	add := func(space string) {
		if space == "" {
			return
		}
		if _, ok := namespaces[space]; ok {
			return
		}
		prefix, ok := knownNamespaces[space]
		if !ok {
			prefix = fmt.Sprintf("ns%d", count)
		}
		if prefix != "xml" {
			namespaces[space] = prefix
			count++
		}
	}
	for _, x := range e.Iter() {
		add(x.Space)
		for _, a := range x.Attrs {
			add(a.Name.Space)
		}
	}
	qname := func(space, local string) string {
		if space == "" {
			return local
		}
		if space == "http://www.w3.org/XML/1998/namespace" {
			return "xml:" + local
		}
		return namespaces[space] + ":" + local
	}
	var b strings.Builder
	var write func(x *Element, top bool)
	write = func(x *Element, top bool) {
		tag := qname(x.Space, x.Local)
		b.WriteString("<" + tag)
		if top && len(namespaces) > 0 {
			type decl struct{ uri, prefix string }
			var decls []decl
			for uri, p := range namespaces {
				decls = append(decls, decl{uri, p})
			}
			sort.Slice(decls, func(i, j int) bool { return decls[i].prefix < decls[j].prefix })
			for _, d := range decls {
				b.WriteString(` xmlns:` + d.prefix + `="` + escapeAttrib(d.uri) + `"`)
			}
		}
		for _, a := range x.Attrs {
			b.WriteString(" " + qname(a.Name.Space, a.Name.Local) + `="` + escapeAttrib(a.Value) + `"`)
		}
		if x.Text != "" || len(x.Children) > 0 {
			b.WriteString(">")
			b.WriteString(escapeCData(x.Text))
			for _, c := range x.Children {
				write(c, false)
			}
			b.WriteString("</" + tag + ">")
		} else {
			b.WriteString(" />")
		}
		b.WriteString(escapeCData(x.Tail))
	}
	write(e, true)
	return b.String()
}

func escapeCData(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, ">", "&gt;")
}

func escapeAttrib(s string) string {
	s = escapeCData(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "\r", "&#13;")
	s = strings.ReplaceAll(s, "\n", "&#10;")
	return strings.ReplaceAll(s, "\t", "&#09;")
}
