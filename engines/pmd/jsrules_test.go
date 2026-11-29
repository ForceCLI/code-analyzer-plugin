package pmd

import (
	encxml "encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// jsRuleTests is the part of PMD's rule test format (rule-tests_1_0_0.xsd)
// these tests read.
type jsRuleTests struct {
	Tests []struct {
		Description      string   `xml:"description"`
		ExpectedProblems int      `xml:"expected-problems"`
		LineNumbers      string   `xml:"expected-linenumbers"`
		Messages         []string `xml:"expected-messages>message"`
		Code             string   `xml:"code"`
		Properties       []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:",chardata"`
		} `xml:"rule-property"`
	} `xml:"test-code"`
}

// jsTestsNotApplicable lists the rule test cases whose code is not valid
// JavaScript: Rhino parses it, skyfire reports a syntax error, so the
// port reports a processing error for such a file and runs no rule on
// it. The key is the rule name and the test's description.
var jsTestsNotApplicable = map[string]string{
	"AvoidTrailingComma/Ok, allow object literals":                                     "{,} is not an object literal",
	"GlobalVariable/Ok, all cases":                                                     "a function declaration without a name",
	"GlobalVariable/Bad, all cases":                                                    "a function declaration without a name",
	"ScopeForInVariable/Ok, nested function":                                           "a function declaration without a name",
	"ScopeForInVariable/Bad, function scope":                                           "a function declaration without a name",
	"ScopeForInVariable/Bad, nested function":                                          "a function declaration without a name",
	"UnnecessaryBlock/Ok, destructuring assignments (#2305)":                           "const and let names declared twice",
	"UnnecessaryBlock/Ok, destructuring assignments (#2305) - without semicolons":      "const and let names declared twice",
	"UnnecessaryBlock/#4129 [javascript] UnnecessaryBlock FP for function declaration": "a name declared twice with let",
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

// TestJavaScriptRules_pass_their_rule_tests runs the 19 JavaScript rules
// the engine maps (17 PMD XPath rules, ConsistentReturn and the
// AppExchange rule AvoidLwcBubblesComposedTrue), read from the vendored
// rulesets, on the rule tests of PMD 7.26.0
// (pmd-javascript/src/test/resources/.../ecmascript/rule/*/xml) and of
// sfca-pmd-rules (pmd-rules/src/test/resources/sfca/rulesets/
// appexchange_javascript/xml), copied to js/testdata/rules.
func TestJavaScriptRules_pass_their_rule_tests(t *testing.T) {
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"ecmascript"})
	if err != nil {
		t.Fatal(err)
	}
	ran, skipped := 0, 0
	seen := map[string]bool{}
	for _, info := range infos {
		if info.LanguageID != "ecmascript" || seen[info.Name] {
			continue
		}
		seen[info.Name] = true
		if !isPortedRule(info) {
			t.Errorf("rule %s is not ported", info.Name)
			continue
		}
		t.Run(info.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("js", "testdata", "rules", info.Name+".xml"))
			if err != nil {
				t.Fatal(err)
			}
			var rt jsRuleTests
			if err := encxml.Unmarshal(data, &rt); err != nil {
				t.Fatal(err)
			}
			for _, tc := range rt.Tests {
				if _, ok := jsTestsNotApplicable[info.Name+"/"+tc.Description]; ok {
					skipped++
					continue
				}
				ran++
				r, err := compileRuleForTest(withProperties(info, tc.Properties))
				if err != nil {
					t.Fatal(err)
				}
				file := filepath.Join(t.TempDir(), "Foo.js")
				if err := os.WriteFile(file, []byte(pmdTestCode(tc.Code)), 0o644); err != nil {
					t.Fatal(err)
				}
				violations, perrs := runJSFile(file, []*rule{r})
				if len(perrs) != 0 {
					t.Errorf("%s: %s", tc.Description, perrs[0].Message)
					continue
				}
				if len(violations) != tc.ExpectedProblems {
					t.Errorf("%s: %d violations, want %d", tc.Description, len(violations), tc.ExpectedProblems)
					continue
				}
				if tc.LineNumbers != "" {
					var want, got []int
					for _, s := range strings.Split(tc.LineNumbers, ",") {
						n, _ := strconv.Atoi(strings.TrimSpace(s))
						want = append(want, n)
					}
					for _, v := range violations {
						got = append(got, v.BeginLine)
					}
					slices.Sort(got)
					slices.Sort(want)
					if !slices.Equal(got, want) {
						t.Errorf("%s: lines %v, want %v", tc.Description, got, want)
					}
				}
				for i, m := range tc.Messages {
					if i < len(violations) && violations[i].Message != m {
						t.Errorf("%s: message %q, want %q", tc.Description, violations[i].Message, m)
					}
				}
			}
		})
	}
	if len(seen) != 19 {
		t.Errorf("%d JavaScript rules, want 19", len(seen))
	}
	if ran != 105 || skipped != 9 {
		t.Errorf("ran %d cases and skipped %d, want 105 and 9", ran, skipped)
	}
}

// withProperties returns the rule with the values of the test's
// rule-property elements.
func withProperties(info *ruleInfo, props []struct {
	Name  string `xml:"name,attr"`
	Value string `xml:",chardata"`
}) *ruleInfo {
	if len(props) == 0 {
		return info
	}
	def := *info.Def
	def.Properties = slices.Clone(def.Properties)
	for _, p := range props {
		for i := range def.Properties {
			if def.Properties[i].Name == p.Name {
				def.Properties[i].Value = p.Value
			}
		}
	}
	copied := *info
	copied.Def = &def
	return &copied
}

// Each expression of xpathOverrides replaces the expression of its
// vendored rule; when a refresh of the rulesets changes that expression,
// the override no longer applies and this test fails.
func TestXPathOverrides_apply_to_the_vendored_rules(t *testing.T) {
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"apex", "ecmascript", "html", "visualforce", "xml"})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range xpathOverrides {
		found := false
		for _, info := range infos {
			if info.LanguageID == o.Language && info.Name == o.Rule {
				found = true
				if got := ruleXPath(info.Def); got != o.Replacement {
					t.Errorf("%s: the vendored expression is not the one the override replaces:\n%s", o.Rule, info.Def.XPath)
				}
			}
		}
		if !found {
			t.Errorf("no rule %s of %s", o.Rule, o.Language)
		}
	}
}

func runJSRule(t *testing.T, name, code string) []pmdViolation {
	t.Helper()
	infos, err := describeBuiltIn(nil, []string{"ecmascript"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := compileRuleForTest(fetchRuleInfoByRuleName(infos, name))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "Foo.js")
	if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, perrs := runJSFile(file, []*rule{r})
	if len(perrs) != 0 {
		t.Fatal(perrs[0].Message)
	}
	return violations
}

func violationLines(vs []pmdViolation) []int {
	var lines []int
	for _, v := range vs {
		lines = append(lines, v.BeginLine)
	}
	return lines
}

// Upstream bug 28: GlobalVariable reports an assignment to a global name,
// not one whose right side is a global name such as undefined.
func TestGlobalVariable_reports_assignments_to_global_names_only(t *testing.T) {
	code := "function f(o) {\n" +
		"    o.x = undefined;\n" +
		"    var local = window;\n" +
		"    local = undefined;\n" +
		"    notDeclared = 1;\n" +
		"    notDeclared += o;\n" +
		"    window.other = 2;\n" +
		"}\n"
	if got := violationLines(runJSRule(t, "GlobalVariable", code)); !slices.Equal(got, []int{5, 6}) {
		t.Errorf("lines %v, want [5 6]", got)
	}
}

// Upstream bug 29: a comment after a return, break, continue or throw is
// not unreachable code; a statement is.
func TestUnreachableCode_does_not_count_comments(t *testing.T) {
	code := "function f(a) {\n" +
		"    if (a) {\n" +
		"        return 1;\n" +
		"        // the end\n" +
		"    }\n" +
		"    while (a) {\n" +
		"        break; /* inline */ // and another\n" +
		"    }\n" +
		"    return 2;\n" +
		"    a++;\n" +
		"}\n"
	if got := violationLines(runJSRule(t, "UnreachableCode", code)); !slices.Equal(got, []int{9}) {
		t.Errorf("lines %v, want [9]", got)
	}
}
