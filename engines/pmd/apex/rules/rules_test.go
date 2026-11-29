package rules

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/msgfmt"
)

// ruleTests is the part of PMD's rule test format (rule-tests_1_0_0.xsd)
// the tests read.
type ruleTests struct {
	Fragments []struct {
		ID   string `xml:"id,attr"`
		Text string `xml:",chardata"`
	} `xml:"code-fragment"`
	Tests []ruleTest `xml:"test-code"`
}

type ruleTest struct {
	Disabled    bool   `xml:"disabled,attr"`
	Regression  string `xml:"regressionTest,attr"`
	Description string `xml:"description"`
	Properties  []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:",chardata"`
	} `xml:"rule-property"`
	ExpectedProblems int      `xml:"expected-problems"`
	LineNumbers      string   `xml:"expected-linenumbers"`
	Messages         []string `xml:"expected-messages>message"`
	Code             *struct {
		Text string `xml:",chardata"`
	} `xml:"code"`
	CodeRef *struct {
		ID string `xml:"id,attr"`
	} `xml:"code-ref"`
}

// rulesetRule is a rule of a ruleset file as the tests need it.
type rulesetRule struct {
	Name       string `xml:"name,attr"`
	Class      string `xml:"class,attr"`
	Message    string `xml:"message,attr"`
	Properties []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
		Text  string `xml:"value"`
	} `xml:"properties>property"`
}

// loadRulesetRules reads the Java rules of PMD's Apex category rulesets
// and of the AppExchange Apex ruleset and sfca/rulesets/examples.xml, as
// the engine loads them.
func loadRulesetRules(t *testing.T) map[string]rulesetRule {
	t.Helper()
	files, err := filepath.Glob("../../rulesets/category/apex/*.xml")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, "../../rulesets/sfca/rulesets/AppExchange_apex.xml", "../../rulesets/sfca/rulesets/examples.xml")
	out := map[string]rulesetRule{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var rs struct {
			Rules []rulesetRule `xml:"rule"`
		}
		if err := xml.Unmarshal(data, &rs); err != nil {
			t.Fatal(err)
		}
		for _, r := range rs.Rules {
			if r.Class == "" || r.Class == "net.sourceforge.pmd.lang.rule.xpath.XPathRule" {
				continue
			}
			out[r.Name] = r
		}
	}
	return out
}

// knownDifferences lists the rule test cases whose expected results the
// port does not give, by rule name and description, with the reason.
// PORT_NOTES.md lists them too.
var knownDifferences = map[string]map[string]string{}

// testFileName is the file name the rule tests parse their code as, unless
// a rule's tests need another (see testFileNames).
const testFileName = "Foo.cls"

// testFileNames gives the file a rule's tests parse their code as, for
// rules that read files next to the analyzed file.
var testFileNames = map[string]string{}

// TestPMDJavaRules runs each ported rule on its PMD or pmd-rules test
// cases (testdata/<rule>.xml) and compares the number of violations, their
// lines and their messages.
func TestPMDJavaRules(t *testing.T) {
	ruleset := loadRulesetRules(t)
	for name, rr := range ruleset {
		def := Lookup(rr.Class)
		if def == nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			runRuleTests(t, name, rr, def)
		})
	}
}

func runRuleTests(t *testing.T, name string, rr rulesetRule, def *Definition) {
	path := "testdata/" + name + ".xml"
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("no rule tests in %s", path)
	}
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
	rulesetValues := map[string]string{}
	for _, p := range rr.Properties {
		v := p.Value
		if p.Text != "" {
			v = p.Text
		}
		rulesetValues[p.Name] = v
	}
	file := testFileName
	if f, ok := testFileNames[name]; ok {
		file = f
	}
	for _, tc := range rt.Tests {
		if tc.Disabled {
			continue
		}
		if reason, ok := knownDifferences[name][tc.Description]; ok {
			t.Logf("%s: not checked: %s", tc.Description, reason)
			continue
		}
		var code string
		switch {
		case tc.Code != nil:
			code = tc.Code.Text
		case tc.CodeRef != nil:
			code = fragments[tc.CodeRef.ID]
		}
		values := map[string]string{}
		for k, v := range rulesetValues {
			values[k] = v
		}
		for _, p := range tc.Properties {
			values[p.Name] = p.Value
		}
		props, strs, err := def.ResolveProperties(values)
		if err != nil {
			t.Errorf("%s: %v", tc.Description, err)
			continue
		}
		r, err := def.New(props)
		if err != nil {
			t.Errorf("%s: %v", tc.Description, err)
			continue
		}
		root, err := apex.ParseWithOptions(PMDTestCode(code), file, apex.ParseOptions{})
		if err != nil {
			t.Errorf("%s: %v", tc.Description, err)
			continue
		}
		violations := Run(root, r, file, name)
		SortViolations(violations)
		if len(violations) != tc.ExpectedProblems {
			t.Errorf("%s: %d violations, PMD expects %d (lines %v)", tc.Description, len(violations), tc.ExpectedProblems, lines(violations))
			continue
		}
		if tc.LineNumbers != "" {
			// An item is a begin line or, written "begin-end", a begin
			// and an end line.
			var want, got []string
			for i, s := range strings.Split(tc.LineNumbers, ",") {
				s = strings.TrimSpace(s)
				want = append(want, s)
				if strings.Contains(s, "-") {
					got = append(got, strconv.Itoa(violations[i].BeginLine)+"-"+strconv.Itoa(violations[i].EndLine))
				} else {
					got = append(got, strconv.Itoa(violations[i].BeginLine))
				}
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("%s: lines %v, PMD expects %v", tc.Description, got, want)
			}
		}
		if len(tc.Messages) > 0 {
			for i, v := range violations {
				if i >= len(tc.Messages) {
					break
				}
				pattern := v.Message
				if pattern == "" {
					pattern = rr.Message
				}
				got, err := msgfmt.MakeMessage(pattern, v.Args, func(n string) (string, bool) {
					s, ok := strs[n]
					return s, ok
				})
				if err != nil {
					t.Errorf("%s: message %d: %v", tc.Description, i, err)
					continue
				}
				if want := strings.TrimSpace(tc.Messages[i]); got != want {
					t.Errorf("%s: message %d %q, PMD expects %q", tc.Description, i, got, want)
				}
			}
		}
	}
}

func itoaSlice(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, " ")
}

func lines(vs []Violation) []int {
	out := make([]int, len(vs))
	for i, v := range vs {
		out[i] = v.BeginLine
	}
	return out
}

// PMDTestCode mirrors how PMD's test loader prepares the code of a test:
// blank lines at the start and end are removed, then the common
// indentation.
func PMDTestCode(code string) string {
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

// TestFormatArg_formats_as_message_format_does checks the argument
// formatting of java.text.MessageFormat with Locale.ROOT.
func TestFormatArg_formats_as_message_format_does(t *testing.T) {
	cases := []struct {
		arg  any
		want string
	}{
		{"x", "x"},
		{nil, "null"},
		{7, "7"},
		{1234, "1,234"},
		{-1234567, "-1,234,567"},
		{1.5, "1.5"},
		{2.0, "2"},
		{1234.56789, "1,234.568"},
		{0.0005, "0.001"},
		{0.125, "0.125"},
		{0.0625, "0.062"},
		{0.0015, "0.002"},
		{true, "true"},
	}
	for _, c := range cases {
		if got := FormatArg(c.arg); got != c.want {
			t.Errorf("FormatArg(%v) = %q, want %q", c.arg, got, c.want)
		}
	}
}
