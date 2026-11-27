package apex

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// DumpOptions configures DumpXML.
type DumpOptions struct {
	// CommonAttributes includes BeginLine, BeginColumn, EndLine and
	// EndColumn, as PMD's renderCommonAttributes property does.
	CommonAttributes bool
	// TrailingNewline adds the newline that "sf code-analyzer ast-dump"
	// prints after PMD's output.
	TrailingNewline bool
}

// DumpXML writes the tree in the format of PMD's XML tree renderer with its
// default settings, which is what "sf code-analyzer ast-dump --format xml"
// prints: four-space indentation, single-quoted attributes sorted by name,
// and PMD's attribute escaping, which escapes "<" before "&" so that "<"
// becomes "&amp;lt;".
func DumpXML(w io.Writer, root *Node, opts DumpOptions) error {
	var sb strings.Builder
	sb.WriteString("<?xml version='1.0' encoding='UTF-8' ?>\n")
	dumpNode(&sb, root, 0, opts)
	sb.WriteString("\n")
	if opts.TrailingNewline {
		sb.WriteString("\n")
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

func dumpNode(sb *strings.Builder, n *Node, depth int, opts DumpOptions) {
	indent := strings.Repeat("    ", depth)
	sb.WriteString(indent)
	sb.WriteString("<")
	sb.WriteString(n.Kind)
	for _, a := range n.attributes {
		if !opts.CommonAttributes && coordinateAttributes[a.Name] {
			continue
		}
		sb.WriteString(" ")
		sb.WriteString(a.Name)
		sb.WriteString("='")
		sb.WriteString(escapeXMLAttribute(a.Value))
		sb.WriteString("'")
	}
	if len(n.Children) == 0 {
		sb.WriteString(" />")
		return
	}
	sb.WriteString(">")
	for _, c := range n.Children {
		sb.WriteString("\n")
		dumpNode(sb, c, depth+1, opts)
	}
	sb.WriteString("\n")
	sb.WriteString(indent)
	sb.WriteString("</")
	sb.WriteString(n.Kind)
	sb.WriteString(">")
}

// escapeXMLAttribute mirrors XmlTreeRenderer.escapeXmlAttribute for single
// quoted attributes.
func escapeXMLAttribute(s string) string {
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, "&", "&amp;")
	return strings.ReplaceAll(s, "'", "&apos;")
}

// DumpJSON writes the tree in the format of "sf code-analyzer ast-dump
// --format json". code-analyzer builds that output by parsing PMD's XML
// dump with fast-xml-parser, which shapes it as follows:
//   - the first entry is the XML prolog;
//   - attribute values are the XML-decoded attribute text, in which "<"
//     stays "&lt;" because of PMD's escaping, with leading and trailing
//     whitespace removed;
//   - the children of a node are grouped by element name, in the order in
//     which each name first appears, so the list is not in document order
//     when a node has children of different kinds interleaved.
func DumpJSON(w io.Writer, root *Node, file string) error {
	var sb strings.Builder
	count := 1
	root.Walk(func(*Node) bool { count++; return true })
	sb.WriteString("{\n")
	sb.WriteString(`  "status": "success",` + "\n")
	sb.WriteString(`  "file": ` + jsString(file) + ",\n")
	sb.WriteString(`  "language": "apex",` + "\n")
	sb.WriteString(`  "totalNodes": ` + strconv.Itoa(count) + ",\n")
	sb.WriteString(`  "nodes": [` + "\n")
	writeJSONNode(&sb, "?xml", [][2]string{{"version", "1.0"}, {"encoding", "UTF-8"}}, nil)
	var walk func(n *Node, ancestors []string)
	walk = func(n *Node, ancestors []string) {
		sb.WriteString(",\n")
		var attrs [][2]string
		for _, a := range n.attributes {
			if !coordinateAttributes[a.Name] {
				attrs = append(attrs, [2]string{a.Name, strings.TrimFunc(strings.ReplaceAll(a.Value, "<", "&lt;"), isJSWhitespace)})
			}
		}
		writeJSONNode(&sb, n.Kind, attrs, ancestors)
		next := append(ancestors[:len(ancestors):len(ancestors)], n.Kind)
		var kinds []string
		groups := map[string][]*Node{}
		for _, c := range n.Children {
			if _, ok := groups[c.Kind]; !ok {
				kinds = append(kinds, c.Kind)
			}
			groups[c.Kind] = append(groups[c.Kind], c)
		}
		for _, k := range kinds {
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
