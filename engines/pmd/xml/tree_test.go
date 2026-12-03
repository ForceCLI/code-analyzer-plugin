package xml

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// dumpTree writes a tree in the format of internal/refdump/XmlRefDump.java:
// one line per node with its depth, XPath name, coordinates and sorted
// XPath attributes.
func dumpTree(root *Node) string {
	var b strings.Builder
	escape := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`)
	var dump func(n *Node, depth int)
	dump = func(n *Node, depth int) {
		b.WriteString(strconv.Itoa(depth) + " " + n.XPathName() + " " +
			strconv.Itoa(n.BeginLine) + ":" + strconv.Itoa(n.BeginColumn) + "-" + strconv.Itoa(n.EndLine) + ":" + strconv.Itoa(n.EndColumn))
		var attrs []string
		for _, a := range n.XPathAttributes() {
			v := a.Value
			if a.Type == xpath.Untyped {
				v = "null"
			}
			attrs = append(attrs, a.Name+"="+escape.Replace(v))
		}
		sort.Strings(attrs)
		for _, a := range attrs {
			b.WriteString(" [" + a + "]")
		}
		b.WriteString("\n")
		for _, c := range n.Children {
			dump(c, depth+1)
		}
	}
	dump(root, 0)
	return b.String()
}

// dumpFile parses a file as the engine does and dumps its tree, or the
// processing error PMD reports for it.
func dumpFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root, err := Parse(strings.ToValidUTF8(string(data), "\uFFFD"))
	if err != nil {
		return "ERROR ParseException: Parse exception: " + err.Error() + "\n"
	}
	return dumpTree(root)
}

// portDifferences are the files of testdata/trees for which the port does
// not build PMD's tree or report PMD's error.  For these, <name>.port.txt
// holds the port's output; <name>.pmd.txt is PMD's.
var portDifferences = map[string]string{
	// PMD's DOMLineNumbers does not find these texts in the source and
	// gives them a region that ends before it starts; the port uses the
	// text's place in the source.
	"charRefText":    "text written with a character reference",
	"gtInText":       "text with a literal >",
	"quotesMixed":    "text with escaped and literal quotes",
	"externalEntity": "text with a reference to an external entity",
	// Xerces reports positions or messages the port does not reproduce.
	"declEmpty":        "<?xml?>: Xerces reports column 11, past the end of the line",
	"doctypeInContent": "Xerces reports its internal error \"Scanner State 24 not Recognized\"",
	"emptyPrefixedNs":  "Xerces writes the attribute's QName object into the message",
	// Neither tree: PMD throws a NullPointerException in DOMLineNumbers,
	// the port does not parse markup in entities.
	"entityMarkup": "an entity whose replacement text has markup",
	// The port checks XML 1.1 documents with the characters of XML 1.0.
	"version11ctrl": "a character reference to a control character in XML 1.1",
}

// TestParse_builds_the_trees_of_pmd compares the trees of the files in
// testdata/trees with PMD 7.26.0's, written by XmlRefDump: names,
// attributes, coordinates, and the messages and positions of Xerces's
// errors for documents that are not well-formed.
func TestParse_builds_the_trees_of_pmd(t *testing.T) {
	files, err := filepath.Glob("testdata/trees/*.xml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 90 {
		t.Fatalf("%d files", len(files))
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".xml")
		t.Run(name, func(t *testing.T) {
			wantFile := strings.TrimSuffix(file, ".xml") + ".pmd.txt"
			portFile := strings.TrimSuffix(file, ".xml") + ".port.txt"
			_, hasPort := os.Stat(portFile)
			if _, listed := portDifferences[name]; listed != (hasPort == nil) {
				t.Fatalf("%s: listed in portDifferences: %v, has a .port.txt file: %v", name, listed, hasPort == nil)
			}
			if hasPort == nil {
				wantFile = portFile
			}
			want, err := os.ReadFile(wantFile)
			if err != nil {
				t.Fatal(err)
			}
			if got := dumpFile(t, file); got != string(want) {
				t.Errorf("tree:\n%s\nwant (%s):\n%s", got, filepath.Base(wantFile), want)
			}
		})
	}
}

// printRelevantAttributes is the tree dump of PMD's XmlParserTest
// (RelevantAttributePrinter of pmd-lang-test, a TextTreeRenderer).
func printRelevantAttributes(root *Node) string {
	return printTree(root, func(n *Node) []string {
		var attrs []string
		for _, a := range n.XPathAttributes() {
			switch a.Name {
			case "BeginLine", "EndLine", "BeginColumn", "EndColumn":
				continue
			case "Image":
				if a.Type == xpath.Untyped {
					continue
				}
			}
			attrs = append(attrs, "@"+a.Name+" = "+attributeValue(a))
		}
		return attrs
	})
}

// printCoordinates is the tree dump of PMD's XmlCoordinatesTest
// (CoordinatesPrinter).
func printCoordinates(root *Node) string {
	return printTree(root, func(n *Node) []string {
		return []string{
			"@BeginColumn = " + strconv.Itoa(n.BeginColumn),
			"@BeginLine = " + strconv.Itoa(n.BeginLine),
			"@EndColumn = " + strconv.Itoa(n.EndColumn),
			"@EndLine = " + strconv.Itoa(n.EndLine),
		}
	})
}

func attributeValue(a xpath.Attribute) string {
	switch a.Type {
	case xpath.Untyped:
		return "null"
	case xpath.Boolean, xpath.Integer, xpath.Double:
		return a.Value
	}
	return `"` + escapeJava(a.Value) + `"`
}

// escapeJava is PMD's StringUtil.escapeJava.
func escapeJava(s string) string {
	var b strings.Builder
	for _, c := range utf16.Encode([]rune(s)) {
		switch c {
		case 0:
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		case '"':
			b.WriteString(`\"`)
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		default:
			if c < 0x20 || c > 0x7e {
				h := "0000" + strconv.FormatInt(int64(c), 16)
				b.WriteString(`\u` + h[len(h)-4:])
			} else {
				b.WriteByte(byte(c))
			}
		}
	}
	return b.String()
}

// printTree is TextTreeRenderer with ASCII characters and the attributes
// of each node sorted by name.
func printTree(root *Node, attributes func(*Node) []string) string {
	var b strings.Builder
	var print func(n *Node, prefix string, isTail bool)
	print = func(n *Node, prefix string, isTail bool) {
		b.WriteString(prefix + "+- " + n.XPathName())
		attrs := attributes(n)
		sort.SliceStable(attrs, func(i, j int) bool {
			return strings.SplitN(attrs[i], " ", 2)[0] < strings.SplitN(attrs[j], " ", 2)[0]
		})
		b.WriteString("[" + strings.Join(attrs, ", ") + "]\n")
		childPrefix := prefix + "|  "
		if isTail {
			childPrefix = prefix + "   "
		}
		for i, c := range n.Children {
			print(c, childPrefix, i == len(n.Children)-1)
		}
	}
	print(root, "", true)
	return b.String()
}

func parseTestFile(t *testing.T, path string) *Node {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root, err := Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// The tests of PMD's XmlParserTest and XmlCoordinatesTest
// (pmd-xml/src/test/java/net/sourceforge/pmd/lang/xml/ast) with their
// expected dumps in testdata/ast.
func TestParse_matches_pmds_xml_parser_tests(t *testing.T) {
	for _, name := range []string{"sampleXml", "sampleNs", "bug1518"} {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/ast/" + name + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			if got := printRelevantAttributes(parseTestFile(t, "testdata/ast/"+name+".xml")); got != string(want) {
				t.Errorf("tree:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestParse_matches_pmds_xml_coordinates_test(t *testing.T) {
	want, err := os.ReadFile("testdata/ast/xmlCoords.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := printCoordinates(parseTestFile(t, "testdata/ast/xmlCoords.xml")); got != string(want) {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}
}

func TestParse_gives_an_auto_closing_root_element_its_length(t *testing.T) {
	source := "<elementName att1='foo' att2='bar' att3='other' />"
	root, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if root.BeginLine != 1 || root.BeginColumn != 1 || root.EndLine != 1 || root.EndColumn != len(source) {
		t.Errorf("document at %d:%d-%d:%d", root.BeginLine, root.BeginColumn, root.EndLine, root.EndColumn)
	}
}

func TestParse_does_not_read_external_dtds_and_schemas(t *testing.T) {
	for _, source := range []string{
		`<!DOCTYPE struts-config PUBLIC  "-//Apache Software Foundation//DTD Struts Configuration 1.1//EN "  "http://jakarta.inexistinghost.org/struts/dtds/struts-config_1_1.dtd" ><struts-config/>`,
		`<?xml version="1.0" encoding="UTF-8"?> <web-app xmlns="http://java.sun.com/xml/ns/javaee" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://java.sun.com/xml/ns/javaee http://java.inexisting.com/xml/ns/javaee/web-app_2_5.xsd" version="2.5"></web-app>`,
	} {
		if _, err := Parse(source); err != nil {
			t.Errorf("%s: %v", source, err)
		}
	}
}

func TestParse_reports_the_declaration_of_the_document(t *testing.T) {
	cases := []struct {
		source       string
		encoding     string
		hasEncoding  bool
		standalone   bool
		version      string
		xmlEncodAttr xpath.Type
	}{
		{"<a/>", "", false, false, "1.0", xpath.Untyped},
		{`<?xml version="1.0"?><a/>`, "", false, false, "1.0", xpath.Untyped},
		{`<?xml version='1.1' encoding='latin1' standalone='yes'?><a/>`, "latin1", true, true, "1.1", xpath.String},
		{`<?xml version="1.0" encoding="UTF-8" standalone="no" ?><a/>`, "UTF-8", true, false, "1.0", xpath.String},
	}
	for _, c := range cases {
		root, err := Parse(c.source)
		if err != nil {
			t.Fatalf("%s: %v", c.source, err)
		}
		enc, ok := root.XMLEncoding()
		if enc != c.encoding || ok != c.hasEncoding || root.XMLStandalone() != c.standalone || root.XMLVersion() != c.version {
			t.Errorf("%s: encoding %q %v, standalone %v, version %q", c.source, enc, ok, root.XMLStandalone(), root.XMLVersion())
		}
		if a := root.XPathAttributes()[5]; a.Name != "XmlEncoding" || a.Type != c.xmlEncodAttr {
			t.Errorf("%s: attribute %+v", c.source, a)
		}
	}
}

func TestParse_normalizes_line_endings_and_removes_a_byte_order_mark(t *testing.T) {
	root, err := Parse("\uFEFF<a>\r\n<b>x\ry</b>\r\n</a>")
	if err != nil {
		t.Fatal(err)
	}
	b := root.Children[0].Children[1]
	if b.Name != "b" || b.BeginLine != 2 || b.BeginColumn != 1 || b.Children[0].Value != "x\ny" || b.EndLine != 3 || b.EndColumn != 5 {
		t.Errorf("b = %q at %d:%d-%d:%d, text %q", b.Name, b.BeginLine, b.BeginColumn, b.EndLine, b.EndColumn, b.Children[0].Value)
	}
}

func TestParse_keeps_namespace_declarations_and_sorts_attributes_by_name(t *testing.T) {
	root, err := Parse(`<p:a xmlns:p="u" z="1" B="2" a="&lt;&#10;x	y"/>`)
	if err != nil {
		t.Fatal(err)
	}
	el := root.Children[0]
	want := []Attr{{"B", "2"}, {"a", "<\nx y"}, {"xmlns:p", "u"}, {"z", "1"}}
	if el.Name != "p:a" || len(el.Attrs) != len(want) {
		t.Fatalf("element %q, attributes %v", el.Name, el.Attrs)
	}
	for i, a := range want {
		if el.Attrs[i] != a {
			t.Errorf("attribute %d = %v, want %v", i, el.Attrs[i], a)
		}
	}
}

func TestParse_without_namespaces_accepts_unbound_prefixes(t *testing.T) {
	source := `<x:CustomObject><y:visibility a:b="1">Public</y:visibility></x:CustomObject>`
	if _, err := Parse(source); err == nil {
		t.Error("namespace aware parse accepted unbound prefixes")
	}
	root, err := ParseWithOptions(source, ParseOptions{NamespaceUnaware: true})
	if err != nil {
		t.Fatal(err)
	}
	if root.DocumentElement().Name != "x:CustomObject" {
		t.Errorf("root element %q", root.DocumentElement().Name)
	}
	if _, err := ParseWithOptions(`<a b="1" b="2"/>`, ParseOptions{NamespaceUnaware: true}); err == nil {
		t.Error("duplicate attributes accepted")
	}
}

// DisallowDoctype reports a document type declaration as Xerces does with
// disallow-doctype-decl (the expected errors were printed by the JDK's
// Xerces with that feature set).
func TestParse_with_disallow_doctype_rejects_document_type_declarations(t *testing.T) {
	disallowed := `DOCTYPE is disallowed when the feature "http://apache.org/xml/features/disallow-doctype-decl" set to true.`
	for _, c := range []struct{ source, want string }{
		{"<?xml version=\"1.0\"?>\n<!DOCTYPE a>\n<a/>", "2:10 " + disallowed},
		{`<!DOCTYPE a [<!ENTITY t "x">]><a>&t;</a>`, "1:10 " + disallowed},
		{"<!DOCTYPE a [", "1:10 " + disallowed},
		{"<!-- c --><!DOCTYPE", "1:20 " + disallowed},
		{"<a/><!DOCTYPE a>", `1:7 Comment must start with "<!--".`},
		{"<!DOCTYP a><a/>", "1:3 The markup in the document preceding the root element must be well-formed."},
	} {
		_, err := ParseWithOptions(c.source, ParseOptions{NamespaceUnaware: true, DisallowDoctype: true})
		var perr *ParseError
		if !errors.As(err, &perr) {
			t.Errorf("%q: %v", c.source, err)
			continue
		}
		if got := fmt.Sprintf("%d:%d %s", perr.Line, perr.Column, perr.Message); got != c.want {
			t.Errorf("%q: %s, want %s", c.source, got, c.want)
		}
	}
	if _, err := ParseWithOptions(`<!DOCTYPE a [<!ENTITY t "x">]><a>&t;</a>`, ParseOptions{NamespaceUnaware: true}); err != nil {
		t.Errorf("without DisallowDoctype: %v", err)
	}
}

// A text that PMD's DOMLineNumbers does not find in the source gets its
// place in the source; PMD gives it a region ending before it starts,
// which fails when a rule reports the node.
func TestParse_locates_texts_that_pmd_does_not_find(t *testing.T) {
	source := "<a>\n  <url>&#104;ttp://x?a>b</url>\n  <b>it's &apos;q&apos;</b>\n</a>\n"
	root, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	a := root.Children[0]
	url, b := a.Children[1], a.Children[3]
	text := url.Children[0]
	if text.Value != "http://x?a>b" || text.BeginLine != 2 || text.BeginColumn != 8 || text.EndLine != 2 || text.EndColumn != 24 {
		t.Errorf("url text %q at %d:%d-%d:%d", text.Value, text.BeginLine, text.BeginColumn, text.EndLine, text.EndColumn)
	}
	if url.BeginColumn != 3 || url.EndColumn != 30 {
		t.Errorf("url at %d:%d-%d:%d", url.BeginLine, url.BeginColumn, url.EndLine, url.EndColumn)
	}
	text = b.Children[0]
	if text.Value != "it's 'q'" || text.BeginColumn != 6 || text.EndColumn != 23 || b.EndColumn != 27 {
		t.Errorf("b text %q at %d:%d-%d:%d, b ends at %d", text.Value, text.BeginLine, text.BeginColumn, text.EndLine, text.EndColumn, b.EndColumn)
	}
}

func TestParseError_omits_an_unknown_position(t *testing.T) {
	_, err := Parse("<!DOCTYPE a [\n<!ENTITY e \"x\">\n")
	var perr *ParseError
	if !errors.As(err, &perr) || err.Error() != "org.xml.sax.SAXParseException; Premature end of file." {
		t.Errorf("error %v", err)
	}
}
