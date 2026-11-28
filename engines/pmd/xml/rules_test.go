package xml

import (
	encxml "encoding/xml"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// ruleTests is the part of PMD's rule test format (rule-tests_1_0_0.xsd)
// these tests read.
type ruleTests struct {
	Tests []struct {
		Description      string `xml:"description"`
		ExpectedProblems int    `xml:"expected-problems"`
		LineNumbers      string `xml:"expected-linenumbers"`
		Code             string `xml:"code"`
	} `xml:"test-code"`
}

// ruleset is the part of PMD's ruleset format these tests read.
type ruleset struct {
	Rules []struct {
		Name       string `xml:"name,attr"`
		Language   string `xml:"language,attr"`
		Class      string `xml:"class,attr"`
		Properties []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value"`
		} `xml:"properties>property"`
	} `xml:"rule"`
}

// loadXPathRules reads the XPath rules of XML from the rulesets the engine
// uses: PMD 7.26.0's category rulesets of XML and the AppExchange XML
// ruleset.
func loadXPathRules(t *testing.T) map[string]string {
	t.Helper()
	rules := map[string]string{}
	for _, f := range []string{
		"../rulesets/category/xml/bestpractices.xml",
		"../rulesets/category/xml/errorprone.xml",
		"../rulesets/sfca/rulesets/AppExchange_xml.xml",
	} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var rs ruleset
		if err := encxml.Unmarshal(data, &rs); err != nil {
			t.Fatal(err)
		}
		for _, r := range rs.Rules {
			if r.Class != "net.sourceforge.pmd.lang.rule.xpath.XPathRule" {
				continue
			}
			if r.Language != "xml" || len(r.Properties) != 1 || r.Properties[0].Name != "xpath" {
				t.Fatalf("rule %s: language %s, properties %v", r.Name, r.Language, r.Properties)
			}
			rules[r.Name] = r.Properties[0].Value
		}
	}
	return rules
}

// pmdTestCode mirrors how PMD's test loader prepares the code of a test:
// blank lines at the start and end are removed, then the common
// indentation.
func pmdTestCode(code string) string {
	lines := strings.Split(code, "\n")
	blank := func(l string) bool { return strings.TrimSpace(l) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	indent := -1
	for _, l := range lines {
		if blank(l) {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	for i, l := range lines {
		if len(l) >= indent && indent > 0 {
			lines[i] = l[indent:]
		} else if blank(l) {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// TestXPathRules_pass_their_rule_tests runs the 2 XPath rules of PMD's XML
// rulesets and the 12 XPath rules of the AppExchange XML ruleset,
// unchanged, on their rule tests: PMD's tests of MissingEncoding and
// MistypedCDATASection (pmd-xml/src/test/resources/.../lang/xml/rule) and
// the tests of sfca-pmd-rules (pmd-rules/src/test/resources/sfca/
// rulesets/appexchange_xml/xml).
func TestXPathRules_pass_their_rule_tests(t *testing.T) {
	rules := loadXPathRules(t)
	if len(rules) != 14 {
		t.Errorf("%d XPath rules of XML, want 14", len(rules))
	}
	cases := 0
	for name, expr := range rules {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/rules/" + name + ".xml")
			if err != nil {
				t.Fatal(err)
			}
			var rt ruleTests
			if err := encxml.Unmarshal(data, &rt); err != nil {
				t.Fatal(err)
			}
			q, err := xpath.Compile(expr, nil)
			if err != nil {
				t.Fatalf("compile %q: %v", expr, err)
			}
			for _, tc := range rt.Tests {
				cases++
				root, err := Parse(pmdTestCode(tc.Code))
				if err != nil {
					t.Errorf("%s: %v", tc.Description, err)
					continue
				}
				nodes, err := Select(root, q, "Foo.xml")
				if err != nil {
					t.Errorf("%s: %v", tc.Description, err)
					continue
				}
				if len(nodes) != tc.ExpectedProblems {
					t.Errorf("%s: %d violations, want %d", tc.Description, len(nodes), tc.ExpectedProblems)
					continue
				}
				if tc.LineNumbers == "" {
					continue
				}
				var want, got []int
				for _, s := range strings.Split(tc.LineNumbers, ",") {
					n, _ := strconv.Atoi(strings.TrimSpace(s))
					want = append(want, n)
				}
				for _, n := range nodes {
					got = append(got, n.BeginLine)
				}
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("%s: lines %v, want %v", tc.Description, got, want)
				}
			}
		})
	}
	if cases < 30 {
		t.Errorf("%d test cases", cases)
	}
}

// The view XPath gets: elements named as PMD names them, the attributes of
// the document, the Text of text and CDATA nodes, and PMD's coordinate
// functions.
func TestXPathDocument_exposes_pmds_names_and_attributes(t *testing.T) {
	source := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE r>
<?pi data?>
<p:r xmlns:p="u" a="1"><!-- c --><![CDATA[x]]>y<p:s/></p:r>`
	root, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	doc := NewXPathDocument(root, "Foo.xml")
	cases := []struct {
		expr string
		want []string
	}{
		{`for $n in /document/* return name($n)`, []string{"r", "pi", "p:r"}},
		{`for $n in /document/*[3]/* return name($n)`, []string{"comment", "cdata-section", "text", "p:s"}},
		{`/document/@XmlEncoding`, []string{"UTF-8"}},
		{`/document/@XmlStandalone = false()`, []string{"true"}},
		{`/document/@XmlVersion`, []string{"1.0"}},
		{`string(/document/@Image)`, []string{""}},
		{`for $a in /document/*[3]/@* return name($a)`, []string{"a", "xmlns:p"}},
		{`//cdata-section/@Text`, []string{"x"}},
		{`//text/@Text`, []string{"y"}},
		{`string(/document/*[3])`, []string{""}},
		{`pmd:startLine(//text) || ':' || pmd:startColumn(//text) || '-' || pmd:endColumn(//text)`, []string{"4:47-47"}},
		{`pmd:fileName()`, []string{"Foo.xml"}},
	}
	for _, c := range cases {
		q, err := xpath.Compile(c.expr, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		got, err := xpath.Strings(q, doc)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
	q, _ := xpath.Compile(`/document[@XmlEncoding = ""]`, nil)
	if nodes, _ := Select(root, q, "Foo.xml"); len(nodes) != 0 {
		t.Errorf("MissingEncoding's expression selects %d nodes", len(nodes))
	}
	noDecl, _ := Parse("<a/>")
	if nodes, _ := Select(noDecl, q, "Foo.xml"); len(nodes) != 1 || nodes[0] != noDecl {
		t.Errorf("MissingEncoding's expression selects %v", nodes)
	}
}
