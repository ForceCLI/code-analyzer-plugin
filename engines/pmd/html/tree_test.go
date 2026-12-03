package html

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// TestParse_builds_the_trees_of_pmd compares the trees of testdata/trees,
// built with Options.Quirks, with PMD's (<name>.pmd.txt, written by
// internal/refdump/HtmlRefDump.java with code-analyzer 5.17.0's PMD
// jars): every node, its coordinates (LOCERR where PMD cannot compute
// them) and its XPath attributes. The files are self-written sources for
// the tokenizer's states (attributes, character references, comments,
// bogus comments, declarations, document types, CDATA sections, end
// tags, the end of the text inside a construct, null characters, a byte
// order mark with CRLF line endings), for jsoup's limit of 512 open
// elements and end tags of elements opened more than 256 elements
// before (depth.html), and PMD's tree test files
// (pmd_*.html, from pmd-html/src/test/resources/net/sourceforge/pmd/lang/
// html/ast/testdata).
func TestParse_builds_the_trees_of_pmd(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "trees", "*.pmd.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 20 {
		t.Fatalf("%d trees", len(files))
	}
	for _, want := range files {
		base := strings.TrimSuffix(want, ".pmd.txt")
		src := base + ".html"
		if _, err := os.Stat(src); err != nil {
			src = base + ".cmp"
		}
		t.Run(filepath.Base(src), func(t *testing.T) {
			data, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := os.ReadFile(want)
			if err != nil {
				t.Fatal(err)
			}
			if got := Dump(ParseWithOptions(string(data), Options{Quirks: true})); got != string(expected) {
				t.Errorf("tree:\n%s\nwant\n%s", got, expected)
			}
		})
	}
}

// printTree is PMD's TextTreeRenderer with the attribute printers of
// pmd-lang-test (NodePrinters.kt): RelevantAttributePrinter (every XPath
// attribute but the coordinates and a null Image, sorted by name) or,
// with coordinates, CoordinatesPrinter.
func printTree(root *Node, coordinates bool) string {
	var b strings.Builder
	var walk func(n *Node, prefix string, tail bool)
	walk = func(n *Node, prefix string, tail bool) {
		b.WriteString(prefix + "+- " + n.XPathName())
		var attrs []string
		for _, a := range n.XPathAttributes() {
			isCoord := a.Name == "BeginLine" || a.Name == "EndLine" || a.Name == "BeginColumn" || a.Name == "EndColumn"
			if coordinates != isCoord || a.Name == "Image" && a.Type == xpath.Untyped {
				continue
			}
			v := a.Value
			if a.Type == xpath.String {
				v = `"` + escapeJava(v) + `"`
			}
			attrs = append(attrs, "@"+a.Name+" = "+v)
		}
		sort.SliceStable(attrs, func(i, j int) bool {
			return strings.SplitN(attrs[i], " ", 2)[0] < strings.SplitN(attrs[j], " ", 2)[0]
		})
		b.WriteString("[" + strings.Join(attrs, ", ") + "]\n")
		child := prefix + "|  "
		if tail {
			child = prefix + "   "
		}
		for i, c := range n.Children {
			walk(c, child, i == len(n.Children)-1)
		}
	}
	walk(root, "", true)
	return b.String()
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
				fmt.Fprintf(&b, `\u%04x`, c)
			} else {
				b.WriteRune(rune(c))
			}
		}
	}
	return b.String()
}

// PMD's HtmlTreeDumpTest (simpleHtmlFile, templateFragment, simpleXmlFile)
// and PositionTest (testPositions) with their expected dumps
// (testdata/ast). The trees are the same with and without Options.Quirks.
func TestParse_passes_pmds_tree_dump_tests(t *testing.T) {
	for _, tc := range []struct {
		name        string
		coordinates bool
	}{
		{"SimpleHtmlFile", false},
		{"TemplateFragment", false},
		{"SimpleXmlFile", false},
		{"SimpleHtmlFile2", true},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "ast", tc.name+".html"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata", "ast", tc.name+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, quirks := range []bool{false, true} {
			if got := printTree(ParseWithOptions(string(data), Options{Quirks: quirks}), tc.coordinates); got != string(want) {
				t.Errorf("%s (quirks %v):\n%s\nwant\n%s", tc.name, quirks, got, want)
			}
		}
	}
}

// lwcTemplate is the template of PMD's HtmlXPathRuleTest.
const lwcTemplate = "<!-- helloExpressions.html -->\n" +
	"<template>\n" +
	"    <p>Hello, { greeting}!</p>\n" +
	"    <lightning-input label=\"Name\" value={ greeting} onchange={handleChange}></lightning-input>\n" +
	"    <div class=\"slds-m-around_medium\">\n" +
	"        <lightning-input name='firstName' label=\"First Name\" onchange={ handleChange}></lightning-input>\n" +
	"        <lightning-input name='lastName' label=\"Last Name\" onchange={handleChange}></lightning-input>\n" +
	"        <p class=\"slds-m-top_medium\">Uppercased Full Name: {uppercasedFullName}</p>\n" +
	"    </div>\n" +
	"    <template if:true={visible}>\n" +
	"      <p>Test</p>\n" +
	"    </template>\n" +
	"</template>"

func selectLines(t *testing.T, code, expr string) []int {
	t.Helper()
	q, err := xpath.Compile(expr, nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := xpath.Select(q, NewXPathDocument(Parse(code), "Foo.html"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, n := range nodes {
		lines = append(lines, n.BeginLine)
	}
	return lines
}

// PMD's HtmlXPathRuleTest: text nodes are XPath text nodes, elements have
// their attributes, comments and text nodes are named #comment and #text.
func TestXPath_passes_pmds_html_xpath_rule_tests(t *testing.T) {
	for _, tc := range []struct {
		expr string
		want []int
	}{
		{`//text()[contains(., '{ ')]`, []int{3}},
		{`//*[local-name() = '#text']`, nil},
		{`//*[@value = '{']`, []int{4}},
		{`//*[@*[local-name() = ('value', 'onchange')] = '{']`, []int{4, 6}},
		{`//*[@*[local-name() = 'if:true']]`, []int{10}},
	} {
		if got := selectLines(t, lwcTemplate, tc.expr); !slices.Equal(got, tc.want) {
			t.Errorf("%s: lines %v, want %v", tc.expr, got, tc.want)
		}
	}
	p := Parse("<p>foobar</p>")
	if n := p.Children[0].Children[0]; n.XPathName() != "#text" || n.Type != TextNode {
		t.Errorf("text node %q", n.XPathName())
	}
	c := Parse("<p><!-- a comment --></p>")
	if n := c.Children[0].Children[0]; n.XPathName() != "#comment" || n.Type != CommentNode {
		t.Errorf("comment %q", n.XPathName())
	}
}

// PMD's HtmlJavaRuleTest: the attributes whose value is "{" (an
// expression written with a space, { greeting}) are on lines 4 and 6.
func TestParse_passes_pmds_html_java_rule_test(t *testing.T) {
	code := strings.Replace(lwcTemplate, "onchange={handleChange}></lightning-input>\n    <div", "onchange=\"{ handleChange }\"></lightning-input>\n    <div", 1)
	var lines []int
	for _, n := range Elements(Parse(code)) {
		for _, a := range n.Attrs {
			if a.Value == "{" {
				lines = append(lines, n.BeginLine)
			}
		}
	}
	if !slices.Equal(lines, []int{4, 6}) {
		t.Errorf("lines %v, want [4 6]", lines)
	}
}

func location(n *Node) string {
	return fmt.Sprintf("%s %d:%d-%d:%d", n.Name, n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn)
}

func elementLocations(root *Node) []string {
	var out []string
	for _, n := range Elements(root) {
		out = append(out, location(n))
	}
	return out
}

// Upstream bugs 30 to 34 and 37: without Options.Quirks each element has
// the region of its source, script and style hold text, and void elements
// have no content; with it, PMD's regions and tree.
func TestParse_gives_nodes_the_regions_of_their_source(t *testing.T) {
	code := "<div>\n" +
		"<img src=\"a.png\">\n" +
		"<p>a &amp; b</p>\n" +
		"<span class=\"{!v.n > 3}\"/>\n" +
		"<i>c</i\n>\n" +
		"<!-- x --!><b>d</b>\n" +
		"<script>var s = '<img src=q>';</script>\n" +
		"<img src=\"b.png\"></img>\n" +
		"<u>e</x></u>\n" +
		"</div>\n"
	got := elementLocations(Parse(code))
	want := []string{
		"div 1:1-11:7",
		"img 2:1-2:18",
		"p 3:1-3:17",
		"span 4:1-4:27",
		"i 5:1-6:2",
		"b 7:12-7:20",
		"script 8:1-8:40",
		"img 9:1-9:24",
		"u 10:1-10:13",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("regions:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	quirks := elementLocations(ParseWithOptions(code, Options{Quirks: true}))
	// PMD 7.29.0's regions, checked with internal/refdump/HtmlRefDump.java.
	// LineNumbers looks for the "-->" of the comment before <b>, finds
	// none and continues at the end of the text, so b has no region.
	wantQuirks := []string{
		"div 1:1-10:6",
		"img 2:1-10:6",
		"p 3:1-3:9",
		"span 4:1-4:21",
		"i 5:1-5:5",
		"b 0:0-0:0",
		"script 8:1-8:40",
		"img 8:18-8:31",
		"img 9:1-9:24",
		"u 10:1-10:5",
	}
	if strings.Join(quirks, "\n") != strings.Join(wantQuirks, "\n") {
		t.Errorf("quirks regions:\n%s\nwant\n%s", strings.Join(quirks, "\n"), strings.Join(wantQuirks, "\n"))
	}
}

// Character references are decoded as jsoup decodes them: in text with
// jsoup's prefix matching of the base entities, in attribute values only
// when not followed by a letter, a digit, "=", "-" or "_".
func TestParse_decodes_character_references_as_jsoup(t *testing.T) {
	doc := Parse(`<a t="&amp;&copy=&copyx&notin;&#65;&#x1F600;&#150;&#0;">&amp &copyx &notit; &notin; &#65 &#99999999999; &zz;</a>`)
	a := doc.Children[0]
	if v, _ := a.Attribute("t"); v != "&&copy=&copyx∉A😀–\x00" {
		t.Errorf("attribute %q", v)
	}
	if text := a.Children[0].Text; text != "& ©x ¬it; ∉ A � &zz;" {
		t.Errorf("text %q", text)
	}
}
