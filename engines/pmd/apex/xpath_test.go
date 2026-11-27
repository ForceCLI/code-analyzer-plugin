package apex

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// ruleTests is the part of PMD's rule test format (rule-tests_1_0_0.xsd)
// these tests read.
type ruleTests struct {
	Fragments []struct {
		ID   string `xml:"id,attr"`
		Text string `xml:",chardata"`
	} `xml:"code-fragment"`
	Tests []struct {
		Description string `xml:"description"`
		Properties  []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:",chardata"`
		} `xml:"rule-property"`
		ExpectedProblems int `xml:"expected-problems"`
		Suppressions     []struct {
			Line int `xml:"line,attr"`
		} `xml:"expected-suppressions>suppressor"`
		LineNumbers string `xml:"expected-linenumbers"`
		Code        *struct {
			Text string `xml:",chardata"`
		} `xml:"code"`
		CodeRef *struct {
			ID string `xml:"id,attr"`
		} `xml:"code-ref"`
	} `xml:"test-code"`
}

// ruleset is the part of PMD's ruleset format these tests read.
type ruleset struct {
	Rules []struct {
		Name       string `xml:"name,attr"`
		Class      string `xml:"class,attr"`
		Properties []struct {
			Name  string `xml:"name,attr"`
			Type  string `xml:"type,attr"`
			Value string `xml:"value,attr"`
			Text  string `xml:"value"`
		} `xml:"properties>property"`
	} `xml:"rule"`
}

type pmdProperty struct {
	typ, value string
}

type pmdXPathRule struct {
	name  string
	xpath string
	props map[string]pmdProperty
}

// loadXPathRules reads the XPath rules of PMD 7.26.0's Apex rulesets
// (testdata/xpath/rulesets, copied from pmd-apex/src/main/resources/category/apex).
func loadXPathRules(t *testing.T) []pmdXPathRule {
	t.Helper()
	files, err := filepath.Glob("testdata/xpath/rulesets/*.xml")
	if err != nil {
		t.Fatal(err)
	}
	var rules []pmdXPathRule
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var rs ruleset
		if err := xml.Unmarshal(data, &rs); err != nil {
			t.Fatal(err)
		}
		for _, r := range rs.Rules {
			if r.Class != "net.sourceforge.pmd.lang.rule.xpath.XPathRule" {
				continue
			}
			rule := pmdXPathRule{name: r.Name, props: map[string]pmdProperty{}}
			for _, p := range r.Properties {
				v := p.Value
				if p.Text != "" {
					v = p.Text
				}
				if p.Name == "xpath" {
					rule.xpath = v
					continue
				}
				rule.props[p.Name] = pmdProperty{typ: p.Type, value: v}
			}
			rules = append(rules, rule)
		}
	}
	return rules
}

// propertyValue converts a property value from a ruleset or rule test to the
// Go value of its PMD type.
func propertyValue(t *testing.T, typ, v string) any {
	switch typ {
	case "Boolean":
		return strings.TrimSpace(v) == "true"
	case "Integer", "Long":
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			t.Fatal(err)
		}
		return n
	case "String", "Regex", "":
		return v
	case "List[String]":
		return strings.Split(v, ",")
	}
	t.Fatalf("unhandled property type %s", typ)
	return nil
}

// TestPMDXPathRules runs the XPath rules of PMD's Apex rulesets, unchanged,
// on their PMD rule tests.
func TestPMDXPathRules(t *testing.T) {
	rules := loadXPathRules(t)
	if len(rules) != 17 {
		t.Errorf("%d XPath rules in PMD's Apex rulesets, want 17", len(rules))
	}
	for _, rule := range rules {
		t.Run(rule.name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/xpath/" + rule.name + ".xml")
			if err != nil {
				t.Fatal(err)
			}
			var rt ruleTests
			if err := xml.Unmarshal(data, &rt); err != nil {
				t.Fatal(err)
			}
			fragments := map[string]string{}
			for _, f := range rt.Fragments {
				fragments[f.ID] = f.Text
			}
			for _, tc := range rt.Tests {
				var code string
				switch {
				case tc.Code != nil:
					code = tc.Code.Text
				case tc.CodeRef != nil:
					code = fragments[tc.CodeRef.ID]
				}
				props := map[string]any{}
				for name, p := range rule.props {
					props[name] = propertyValue(t, p.typ, p.value)
				}
				for _, p := range tc.Properties {
					def, ok := rule.props[p.Name]
					if !ok {
						t.Fatalf("%s: unknown property %s", tc.Description, p.Name)
					}
					props[p.Name] = propertyValue(t, def.typ, p.Value)
				}
				q, err := xpath.Compile(rule.xpath, props)
				if err != nil {
					t.Fatalf("compile %q: %v", rule.xpath, err)
				}
				root, err := Parse(pmdTestCode(code), "Foo.cls")
				if err != nil {
					t.Errorf("%s: %v", tc.Description, err)
					continue
				}
				nodes, err := Select(root, q, "Foo.cls")
				if err != nil {
					t.Errorf("%s: %v", tc.Description, err)
					continue
				}
				// Suppressed violations are matches that PMD does not report.
				if len(nodes) != tc.ExpectedProblems+len(tc.Suppressions) {
					t.Errorf("%s: %d matches, PMD expects %d and %d suppressed", tc.Description, len(nodes), tc.ExpectedProblems, len(tc.Suppressions))
					continue
				}
				if tc.LineNumbers != "" {
					var want, got []int
					for _, s := range strings.Split(tc.LineNumbers, ",") {
						n, _ := strconv.Atoi(strings.TrimSpace(s))
						want = append(want, n)
					}
					for _, n := range nodes {
						got = append(got, n.BeginLine)
					}
					sort.Ints(got)
					sort.Ints(want)
					if itoaSlice(got) != itoaSlice(want) {
						t.Errorf("%s: lines %v, PMD expects %v", tc.Description, got, want)
					}
				}
			}
		})
	}
}

// pmdTestCode mirrors how PMD's test loader prepares the code of a test:
// blank lines at the start and end are removed, then the common indentation.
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

func itoaSlice(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, " ")
}

func TestXPathDocument(t *testing.T) {
	root := parseFile(t, "testdata/ast/AllKinds.cls")
	doc := NewXPathDocument(root, "AllKinds.cls")
	cases := []struct {
		expr string
		want []string
	}{
		{`/ApexFile/UserClass/@SimpleName`, []string{"All"}},
		// An attribute is present whatever its value.
		{`count(//UserClass[@Nested]) = count(//UserClass)`, []string{"true"}},
		{`//UserClass[@Nested = false()]/@Image`, []string{"All"}},
		{`//UserClass[@Nested = true()]/@Image`, nil},
		{`//UserEnum/Field/@Name`, []string{"RED", "GREEN"}},
		{`//Method[@Constructor = true()]/@Arity`, []string{"0", "1"}},
		{`//Method[@Constructor = true()][@Arity > 0]/@CanonicalName`, []string{"<init>"}},
		{`//Property/Method/@CanonicalName`, []string{"__sfdc_counter", "__sfdc_counter"}},
		{`//UserClass/FormalComment/following-sibling::ModifierNode/Annotation/@Name`, []string{"IsTest"}},
		{`//SoqlExpression/BindExpressions[1]/VariableExpression/@Image`, []string{"ids"}},
		{`//ModifierNode[@Static = true() and @Final = true()]/../@Name`, []string{"M"}},
		{`//CatchBlockStatement[@ContainsComment = true()]/@ExceptionType`, []string{"DmlException"}},
		{`//MethodCallExpression[@FullMethodName = 'Trigger.new.size']/@BeginLine`, []string{"51"}},
		// The context item is the ApexFile node, as in PMD.
		{`name(.)`, []string{"ApexFile"}},
		{`UserClass/@SimpleName`, []string{"All"}},
		{`count(//Method)`, []string{"7"}},
		{`data((//Method)[1]/@BeginLine) instance of xs:integer`, []string{"true"}},
		{`data((//UserClass)[1]/@Nested) instance of xs:boolean`, []string{"true"}},
		{`data((//UserClass)[1]/@SimpleName) instance of xs:string`, []string{"true"}},
		{`(//Method)[1] ! (pmd:startLine(.) = @BeginLine and pmd:endColumn(.) = @EndColumn)`, []string{"true"}},
		{`pmd:fileName()`, []string{"AllKinds.cls"}},
	}
	for _, c := range cases {
		q, err := xpath.Compile(c.expr, nil)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got, err := xpath.Strings(q, doc)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
}

func TestXPathListAttributes(t *testing.T) {
	trigger := `trigger T on Account (before insert, after update) {}`
	class := `public class Foo implements Comparable, Database.Batchable<SObject> {
	Map<String, Map<String, Integer>> m;
}`
	cases := []struct {
		source string
		expr   string
		want   []string
	}{
		{trigger, `count(//UserTrigger/@Usages)`, []string{"1"}},
		{trigger, `count(data(//UserTrigger/@Usages))`, []string{"2"}},
		{trigger, `//UserTrigger[@Usages = 'AFTER_UPDATE']/@TargetName`, []string{"Account"}},
		{trigger, `data(//UserTrigger/@Usages)`, []string{"AFTER_UPDATE", "BEFORE_INSERT"}},
		// The string value is PMD's, the List's toString().
		{trigger, `string(//UserTrigger/@Usages)`, []string{"[AFTER_UPDATE, BEFORE_INSERT]"}},
		{class, `data(//UserClass/@InterfaceNames)`, []string{"Comparable", "Database.Batchable"}},
		// A type argument containing a space is one item.
		{class, `count(data(//FieldDeclarationStatements/@TypeArguments))`, []string{"2"}},
		{class, `//FieldDeclarationStatements[@TypeArguments = 'Map<String, Integer>']/@TypeName`,
			[]string{"Map<String, Map<String, Integer>>"}},
		{class, `string(//FieldDeclarationStatements/@TypeArguments)`, []string{"[String, Map<String, Integer>]"}},
	}
	for _, c := range cases {
		root, err := Parse(c.source, "Foo.cls")
		if err != nil {
			t.Fatal(err)
		}
		q, err := xpath.Compile(c.expr, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := xpath.Strings(q, NewXPathDocument(root, "Foo.cls"))
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
}

func TestSelectRejectsNonNodes(t *testing.T) {
	root, err := Parse("public class Foo {}", "Foo.cls")
	if err != nil {
		t.Fatal(err)
	}
	for _, expr := range []string{`//UserClass/@SimpleName`, `count(//UserClass)`} {
		q, err := xpath.Compile(expr, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Select(root, q, "Foo.cls"); err == nil {
			t.Errorf("%s: no error", expr)
		}
	}
}
