// Package treedump writes PMD trees as "sf code-analyzer ast-dump" prints
// them: PMD's XML tree renderer (XmlTreeRenderer with its default
// settings) for the xml format, and code-analyzer's conversion of that XML
// for the json format.
package treedump

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Node is a node of a tree to dump: its XPath name, its attributes in the
// order to write them (PMD sorts them by name, see SortAttributes), and
// its children. The writers write the names as XMLName and
// XMLAttributeName give them.
type Node struct {
	Name       string
	Attributes [][2]string
	Children   []*Node
}

// XMLOptions configures WriteXML.
type XMLOptions struct {
	// TrailingNewline adds the newline that "sf code-analyzer ast-dump"
	// prints after PMD's output.
	TrailingNewline bool
}

// WriteXML writes the tree in the format of PMD's XML tree renderer:
// four-space indentation, single-quoted attributes, and PMD's attribute
// escaping, which escapes "<" before "&" so that "<" becomes "&amp;lt;".
func WriteXML(w io.Writer, root *Node, opts XMLOptions) error {
	root = renamed(root)
	var sb strings.Builder
	sb.WriteString("<?xml version='1.0' encoding='UTF-8' ?>\n")
	writeXMLNode(&sb, root, 0)
	sb.WriteString("\n")
	if opts.TrailingNewline {
		sb.WriteString("\n")
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

func writeXMLNode(sb *strings.Builder, n *Node, depth int) {
	indent := strings.Repeat("    ", depth)
	sb.WriteString(indent)
	sb.WriteString("<")
	sb.WriteString(n.Name)
	for _, a := range n.Attributes {
		sb.WriteString(" ")
		sb.WriteString(a[0])
		sb.WriteString("='")
		sb.WriteString(escapeXMLAttribute(a[1]))
		sb.WriteString("'")
	}
	if len(n.Children) == 0 {
		sb.WriteString(" />")
		return
	}
	sb.WriteString(">")
	for _, c := range n.Children {
		sb.WriteString("\n")
		writeXMLNode(sb, c, depth+1)
	}
	sb.WriteString("\n")
	sb.WriteString(indent)
	sb.WriteString("</")
	sb.WriteString(n.Name)
	sb.WriteString(">")
}

// escapeXMLAttribute mirrors XmlTreeRenderer.escapeXmlAttribute for single
// quoted attributes.
func escapeXMLAttribute(s string) string {
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, "&", "&amp;")
	return strings.ReplaceAll(s, "'", "&apos;")
}

// WriteJSON writes the tree in the format of "sf code-analyzer ast-dump
// --format json" for a file of the language. code-analyzer builds that
// output by parsing PMD's XML dump with fast-xml-parser, which shapes it as
// follows:
//   - the first entry is the XML prolog;
//   - attribute values are the XML-decoded attribute text, in which "<"
//     stays "&lt;" because of PMD's escaping, with each carriage return
//     and carriage return line feed replaced by a line feed (the parser
//     normalizes the line endings of the whole text) and leading and
//     trailing whitespace removed;
//   - the children of a node are grouped by element name, in the order in
//     which each name first appears, so the list is not in document order
//     when a node has children of different kinds interleaved.
func WriteJSON(w io.Writer, root *Node, file, language string) error {
	root = renamed(root)
	var sb strings.Builder
	count := 1
	var countNodes func(*Node)
	countNodes = func(n *Node) {
		count++
		for _, c := range n.Children {
			countNodes(c)
		}
	}
	countNodes(root)
	sb.WriteString("{\n")
	sb.WriteString(`  "status": "success",` + "\n")
	sb.WriteString(`  "file": ` + jsString(file) + ",\n")
	sb.WriteString(`  "language": ` + jsString(language) + ",\n")
	sb.WriteString(`  "totalNodes": ` + strconv.Itoa(count) + ",\n")
	sb.WriteString(`  "nodes": [` + "\n")
	writeJSONNode(&sb, "?xml", [][2]string{{"version", "1.0"}, {"encoding", "UTF-8"}}, nil)
	var walk func(n *Node, ancestors []string)
	walk = func(n *Node, ancestors []string) {
		sb.WriteString(",\n")
		attrs := make([][2]string, len(n.Attributes))
		for i, a := range n.Attributes {
			v := lineEndings.Replace(strings.ReplaceAll(a[1], "<", "&lt;"))
			attrs[i] = [2]string{a[0], strings.TrimFunc(v, isJSWhitespace)}
		}
		writeJSONNode(&sb, n.Name, attrs, ancestors)
		next := append(ancestors[:len(ancestors):len(ancestors)], n.Name)
		var names []string
		groups := map[string][]*Node{}
		for _, c := range n.Children {
			if _, ok := groups[c.Name]; !ok {
				names = append(names, c.Name)
			}
			groups[c.Name] = append(groups[c.Name], c)
		}
		for _, k := range names {
			for _, c := range groups[k] {
				walk(c, next)
			}
		}
	}
	walk(root, []string{})
	sb.WriteString("\n  ]\n}\n")
	_, err := io.WriteString(w, sb.String())
	return err
}

// lineEndings is fast-xml-parser's replacement of /\r\n?/g by "\n".
var lineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func writeJSONNode(sb *strings.Builder, name string, attrs [][2]string, ancestors []string) {
	sb.WriteString("    {\n")
	sb.WriteString(`      "nodeName": ` + jsString(name) + ",\n")
	if len(attrs) == 0 {
		sb.WriteString(`      "attributes": {},` + "\n")
	} else {
		sb.WriteString(`      "attributes": {` + "\n")
		for i, a := range attrs {
			sb.WriteString("        " + jsString(a[0]) + ": " + jsString(a[1]))
			if i < len(attrs)-1 {
				sb.WriteString(",")
			}
			sb.WriteString("\n")
		}
		sb.WriteString("      },\n")
	}
	if len(ancestors) == 0 {
		sb.WriteString(`      "parent": null,` + "\n")
		sb.WriteString(`      "ancestors": []` + "\n")
	} else {
		sb.WriteString(`      "parent": ` + jsString(ancestors[len(ancestors)-1]) + ",\n")
		sb.WriteString(`      "ancestors": [` + "\n")
		for i, a := range ancestors {
			sb.WriteString("        " + jsString(a))
			if i < len(ancestors)-1 {
				sb.WriteString(",")
			}
			sb.WriteString("\n")
		}
		sb.WriteString("      ]\n")
	}
	sb.WriteString("    }")
}

// jsString quotes a string as JavaScript's JSON.stringify does.
func jsString(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&sb, `\u%04x`, r)
			} else {
				sb.WriteRune(r)
			}
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

// isJSWhitespace reports whether String.prototype.trim removes a character.
func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// SortAttributes orders attributes as XmlTreeRenderer's TreeMap keeps
// them: by name in the order of String.compareTo (UTF-16 code units), the
// last of two attributes with the same name replacing the first, and
// without the coordinates and the other attributes the xml renderer of
// TreeRenderers leaves out.
func SortAttributes(attrs [][2]string) [][2]string {
	byName := map[string]int{}
	var out [][2]string
	for _, a := range attrs {
		switch a[0] {
		case "BeginLine", "BeginColumn", "EndLine", "EndColumn", "SingleLine", "FindBoundary":
			continue
		}
		if i, ok := byName[a[0]]; ok {
			out[i] = a
			continue
		}
		byName[a[0]] = len(out)
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b [2]string) int { return compareUTF16(a[0], b[0]) })
	return out
}

func compareUTF16(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return int(ua[i]) - int(ub[i])
		}
	}
	return len(ua) - len(ub)
}

// Names. PMD 7.26.0's XmlTreeRenderer rejects a node or attribute name
// that is not an XML name or that starts with "xml" in any case
// (checkValidName), which makes every HTML and XML dump fail upstream
// (PORT_NOTES.md, "AST dump", bugs 2 and 3). The port writes names that
// start with "xml" as they are, removes "#" from node names (#document,
// #text, ... of the HTML tree), as PMD's XML module names DOM nodes, and
// encodes what remains invalid: each character that a name cannot have at
// its place becomes _xHHHH_ (its code point in upper case hexadecimal),
// and so does an underscore followed by "x".

// XMLName is the name written for a node.
func XMLName(name string) string {
	if isXMLName(name) {
		return name
	}
	if s := strings.ReplaceAll(name, "#", ""); s != "" {
		name = s
	}
	if isXMLName(name) {
		return name
	}
	return encodeName(name)
}

// XMLAttributeName is the name written for an attribute.
func XMLAttributeName(name string) string {
	if isXMLName(name) {
		return name
	}
	return encodeName(name)
}

func renamed(n *Node) *Node {
	r := &Node{Name: XMLName(n.Name), Attributes: make([][2]string, len(n.Attributes)), Children: make([]*Node, len(n.Children))}
	for i, a := range n.Attributes {
		r.Attributes[i] = [2]string{XMLAttributeName(a[0]), a[1]}
	}
	for i, c := range n.Children {
		r.Children[i] = renamed(c)
	}
	return r
}

// isXMLName matches XmlTreeRenderer.XML_NAME, the Name production of XML
// 1.0.
func isXMLName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range []rune(s) {
		if i == 0 && !isNameStartChar(r) || i > 0 && !isNameChar(r) {
			return false
		}
	}
	return true
}

func isNameStartChar(r rune) bool {
	switch {
	case r == ':' || r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
		return true
	case r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6, r >= 0xF8 && r <= 0x2FF,
		r >= 0x370 && r <= 0x37D, r >= 0x37F && r <= 0x1FFF, r >= 0x200C && r <= 0x200D,
		r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF, r >= 0x3001 && r <= 0xD7FF,
		r >= 0xF900 && r <= 0xFDCF, r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000 && r <= 0xEFFFF:
		return true
	}
	return false
}

func isNameChar(r rune) bool {
	return isNameStartChar(r) || r == '.' || r == '-' || r >= '0' && r <= '9' || r == 0xB7 ||
		r >= 0x300 && r <= 0x36F || r >= 0x203F && r <= 0x2040
}

func encodeName(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		ok := i == 0 && isNameStartChar(r) || i > 0 && isNameChar(r)
		if ok && !(r == '_' && i+1 < len(rs) && rs[i+1] == 'x') {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "_x%04X_", r)
		}
	}
	return b.String()
}
