package treedump

import (
	"strings"
	"testing"
)

func TestWriteXML_escapes_attributes_as_pmd(t *testing.T) {
	root := &Node{Name: "Root", Attributes: [][2]string{{"A", `<&>'"`}}, Children: []*Node{{Name: "Leaf"}}}
	var sb strings.Builder
	if err := WriteXML(&sb, root, XMLOptions{}); err != nil {
		t.Fatal(err)
	}
	want := "<?xml version='1.0' encoding='UTF-8' ?>\n<Root A='&amp;lt;&amp;>&apos;\"'>\n    <Leaf />\n</Root>\n"
	if sb.String() != want {
		t.Errorf("got %q, want %q", sb.String(), want)
	}
}

// fast-xml-parser normalizes the line endings of the whole XML text before
// it parses it, keeps "&lt;" from PMD's double escaping of "<", and trims
// attribute values.
func TestWriteJSON_converts_attribute_values_as_fast_xml_parser(t *testing.T) {
	root := &Node{Name: "Root", Attributes: [][2]string{{"A", " a\r\nb\rc<d \t"}}}
	var sb strings.Builder
	if err := WriteJSON(&sb, root, "/f.js", "javascript"); err != nil {
		t.Fatal(err)
	}
	if want := `"A": "a\nb\nc&lt;d"`; !strings.Contains(sb.String(), want) {
		t.Errorf("got %s, want it to contain %s", sb.String(), want)
	}
}

// PMD's renderer rejects these names (PORT_NOTES.md, "AST dump", bugs 2
// and 3); the port writes names that start with "xml" as they are, removes
// "#" from node names and encodes the characters a name cannot have.
func TestXMLName_writes_the_names_pmd_rejects(t *testing.T) {
	nodes := map[string]string{
		"#document": "document", "#text": "text", "XmlLiteral": "XmlLiteral", "xml": "xml",
		"a@b": "a_x0040_b", "1a": "_x0031_a", "x:y.z-1": "x:y.z-1", "#": "_x0023_",
	}
	for in, want := range nodes {
		if got := XMLName(in); got != want {
			t.Errorf("XMLName(%q) = %q, want %q", in, got, want)
		}
	}
	attrs := map[string]string{
		"XmlEncoding": "XmlEncoding", "xmlns": "xmlns", "xml:lang": "xml:lang", "(click)": "_x0028_click_x0029_",
		"[value]": "_x005B_value_x005D_", "#ref": "_x0023_ref", "-a": "_x002D_a", "_x": "_x", "a b_x": "a_x0020_b_x005F_x",
	}
	for in, want := range attrs {
		if got := XMLAttributeName(in); got != want {
			t.Errorf("XMLAttributeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// code-analyzer's conversion drops an element without attributes and
// children (fast-xml-parser gives it as an empty string); the port lists
// it with no attributes (bug 5 in PORT_NOTES.md).
func TestWriteJSON_lists_nodes_without_attributes(t *testing.T) {
	root := &Node{Name: "document", Children: []*Node{{Name: "comment"}, {Name: "a", Attributes: [][2]string{{"b", "c"}}}}}
	var sb strings.Builder
	if err := WriteJSON(&sb, root, "/f.xml", "xml"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), `"totalNodes": 4,`) || !strings.Contains(sb.String(), `"nodeName": "comment",`+"\n"+`      "attributes": {},`) {
		t.Errorf("got %s", sb.String())
	}
}

func TestSortAttributes_keeps_the_last_of_a_name_and_drops_coordinates(t *testing.T) {
	got := SortAttributes([][2]string{{"b", "1"}, {"BeginLine", "2"}, {"a", "3"}, {"b", "4"}, {"�", "5"}, {"\U0001F600", "6"}})
	want := [][2]string{{"a", "3"}, {"b", "4"}, {"\U0001F600", "6"}, {"�", "5"}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}
