package rules

import (
	"encoding/xml"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/msgfmt"
)

// TestPMDApexMetrics runs PMD's metric tests (AllMetricsTest, with the test
// rules CycloTestRule, CognitiveComplexityTestRule, NcssTestRule and
// WmcTestRule of pmd-apex) on the metrics the design rules use. Each test
// rule reports every node it measures whose value reaches the property
// reportLevel (default 0) with the message "'<qualified name>' has value
// <n>.".
func TestPMDApexMetrics(t *testing.T) {
	isType := func(n *apex.Node) bool { return n.IsUserClassOrInterface() }
	metrics := []struct {
		name     string
		reportOn func(*apex.Node) bool
		metric   func(*apex.Node) int
	}{
		{"CycloTest", func(n *apex.Node) bool { return isType(n) || n.Kind == "Method" }, cycloMetric},
		{"CognitiveComplexityTest", func(n *apex.Node) bool { return n.Kind == "Method" }, cognitiveMetric},
		{"NcssTest", func(n *apex.Node) bool { return isType(n) || n.Kind == "Method" }, ncssMetric},
		{"WmcTest", func(n *apex.Node) bool { return n.Kind == "UserClass" }, wmcMetric},
	}
	for _, m := range metrics {
		t.Run(m.name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/metrics/" + m.name + ".xml")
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
				code := ""
				if tc.Code != nil {
					code = tc.Code.Text
				} else if tc.CodeRef != nil {
					code = fragments[tc.CodeRef.ID]
				}
				level := 0
				for _, p := range tc.Properties {
					if p.Name == "reportLevel" {
						level, _ = strconv.Atoi(strings.TrimSpace(p.Value))
					}
				}
				root, err := apex.Parse(PMDTestCode(code), "Foo.cls")
				if err != nil {
					t.Errorf("%s: %v", tc.Description, err)
					continue
				}
				// The violations are compared in PMD's report order.
				var found []Violation
				root.Walk(func(n *apex.Node) bool {
					if m.reportOn(n) {
						if v := m.metric(n); v >= level {
							found = append(found, Violation{Node: n, Message: "'" + qualifiedName(n) + "' has value " + strconv.Itoa(v) + ".",
								BeginLine: n.BeginLine, BeginColumn: n.BeginColumn, EndLine: n.EndLine, EndColumn: n.EndColumn})
						}
					}
					return true
				})
				SortViolations(found)
				var got []string
				for _, v := range found {
					got = append(got, v.Message)
				}
				if len(got) != tc.ExpectedProblems {
					t.Errorf("%s: %d violations %q, PMD expects %d", tc.Description, len(got), got, tc.ExpectedProblems)
					continue
				}
				for i, want := range tc.Messages {
					if got[i] != strings.TrimSpace(want) {
						t.Errorf("%s: message %d %q, PMD expects %q", tc.Description, i, got[i], want)
					}
				}
			}
		})
	}
}

func qualifiedName(n *apex.Node) string {
	if n.Kind == "Method" {
		return methodQualifiedName(n)
	}
	return typeQualifiedName(n)
}

// runRule parses the source and runs the registered rule of the class with
// its default properties and the given values.
func runRule(t *testing.T, class, ruleName, source string, values map[string]string) []string {
	t.Helper()
	def := Lookup(class)
	if def == nil {
		t.Fatalf("%s is not registered", class)
	}
	props, strs, err := def.ResolveProperties(values)
	if err != nil {
		t.Fatal(err)
	}
	r, err := def.New(props)
	if err != nil {
		t.Fatal(err)
	}
	root, err := apex.Parse(source, "Foo.cls")
	if err != nil {
		t.Fatal(err)
	}
	ruleset := loadRulesetRules(t)
	violations := Run(root, r, "Foo.cls", ruleName)
	SortViolations(violations)
	var out []string
	for _, v := range violations {
		pattern := v.Message
		if pattern == "" {
			pattern = ruleset[ruleName].Message
		}
		msg, err := msgfmt.MakeMessage(pattern, v.Args, func(n string) (string, bool) {
			s, ok := strs[n]
			return s, ok
		})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, strconv.Itoa(v.BeginLine)+": "+msg)
	}
	return out
}

func expectMessages(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const designRules = "net.sourceforge.pmd.lang.apex.rule.design."

// A type without methods has no highest method value: PMD casts the
// maximum of an empty DoubleSummaryStatistics (negative infinity) to int
// and reports "highest -2147483648"; the port reports 0.
func TestComplexityRules_report_highest_0_for_a_class_without_methods(t *testing.T) {
	source := `public class Outer {
    public class Inner {
        public void m(Integer a) {
            if (a > 0) { if (a > 1) { if (a > 2) { if (a > 3) { a = 4; } } } }
        }
    }
}`
	got := runRule(t, designRules+"CognitiveComplexityRule", "CognitiveComplexity", source,
		map[string]string{"classReportLevel": "5", "methodReportLevel": "100"})
	expectMessages(t, got,
		"1: The class 'Outer' has a total cognitive complexity of 10 (highest 0), current threshold is 5",
		"2: The class 'Inner' has a total cognitive complexity of 10 (highest 10), current threshold is 5")
	got = runRule(t, designRules+"NcssCountRule", "NcssCount", source,
		map[string]string{"classReportLevel": "3", "methodReportLevel": "100"})
	expectMessages(t, got,
		"1: The class 'Outer' has a NCSS line count of 8 (limit: 3, highest: 0).",
		"2: The class 'Inner' has a NCSS line count of 7 (limit: 3, highest: 6).")
}

// StandardCycloVisitor counts the && and || of the first StandardCondition
// below a for loop. When the loop has no condition, that is the condition
// of a statement in its body, and without any PMD throws a
// NullPointerException, which sf reports as a processing error; when the
// initializer has a ternary expression, its condition is counted for the
// loop and again for the ternary expression. The port counts the loop's
// own condition.
func TestCyclomaticComplexity_counts_the_condition_of_the_for_loop_itself(t *testing.T) {
	cases := []struct {
		source string
		want   int
	}{
		// 1 + for loop 1 + if 1 + && 1.
		{`for (;;) { if (a > 1 && a < 5) { break; } }`, 4},
		// 1 + for loop 1; PMD throws a NullPointerException.
		{`for (;;) { break; }`, 2},
		// 1 + for loop (1 + 0 for i < a) + ternary (1 + 2).
		{`for (Integer i = (b && c || b) ? 1 : 2; i < a; i++) { a--; }`, 5},
		// 1 + for loop (1 + 1 for &&).
		{`for (Integer i = 0; i < a && b; i++) { a--; }`, 3},
	}
	for _, c := range cases {
		root, err := apex.Parse("public class Foo { void m(Integer a, Boolean b, Boolean c) { "+c.source+" } }", "Foo.cls")
		if err != nil {
			t.Fatal(err)
		}
		m := root.DescendantsCrossing("Method")[0]
		if got := cycloMetric(m); got != c.want {
			t.Errorf("%s: cyclo %d, want %d", c.source, got, c.want)
		}
	}
}

// MessageFormat formats Integer arguments with grouping separators.
func TestExcessiveClassLength_formats_line_counts_with_grouping_separators(t *testing.T) {
	source := "public class Foo {\n" + strings.Repeat("    Integer x;\n", 1100) + "}"
	got := runRule(t, designRules+"ExcessiveClassLengthRule", "ExcessiveClassLength", source, nil)
	expectMessages(t, got, "1: Avoid really long classes (1,101 lines - threshold is 1,000).")
}

// The method kinds CyclomaticComplexityRule names: "trigger" for the body
// of a trigger, "constructor" for a method named after the innermost
// class, else "method", also for the methods of an interface.
func TestCyclomaticComplexity_names_triggers_constructors_and_methods(t *testing.T) {
	values := map[string]string{"methodReportLevel": "1"}
	got := runRule(t, designRules+"CyclomaticComplexityRule", "CyclomaticComplexity",
		"trigger T on Account (before insert) { Integer i = 0; }", values)
	expectMessages(t, got, "1: The trigger 'T' has a cyclomatic complexity of 1.")
	got = runRule(t, designRules+"CyclomaticComplexityRule", "CyclomaticComplexity",
		"public class Foo { public Foo(String s) {} interface I { void m(Integer a); } }", values)
	expectMessages(t, got,
		"1: The constructor 'Foo(String)' has a cyclomatic complexity of 1.",
		"1: The method 'm(Integer)' has a cyclomatic complexity of 1.")
}

// StdCyclomaticComplexityRule does not visit interfaces, enums and boolean
// expressions, and counts a ternary expression of a field initializer for
// the class: the class has 1 + 1 (field) + 2 (method) decision points
// for one method.
func TestStdCyclomaticComplexity_skips_interfaces_enums_and_boolean_expressions(t *testing.T) {
	source := `public class Foo {
    Integer f = 1 > 0 ? 1 : 2;
    interface I { void m(); }
    public void m(Boolean a) {
        Boolean b = a && (a ? true : false);
        Integer c = a ? 1 : 2;
    }
}`
	got := runRule(t, designRules+"StdCyclomaticComplexityRule", "StdCyclomaticComplexity", source,
		map[string]string{"reportLevel": "2"})
	expectMessages(t, got,
		"1: The class 'Foo' has a Standard Cyclomatic Complexity of 4 (Highest = 2).",
		"4: The method 'm' has a Standard Cyclomatic Complexity of 2.")
}

// UnusedMethodRule takes its violations from ApexLink, which PMD runs only
// when the language property rootDirectory (PMD_APEX_ROOT_DIRECTORY) names
// an SFDX project. Code Analyzer does not set it, so the rule reports
// nothing. The source is PMD's UnusedMethod test project (project1/Foo.cls),
// where PMD with the property reports line 10.
func TestUnusedMethod_reports_nothing_without_multifile_analysis(t *testing.T) {
	source := `public class Foo {
    private void other() {}

    public void unusedMethod() {
        other();
    }
}`
	if got := runRule(t, designRules+"UnusedMethodRule", "UnusedMethod", source, nil); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

// ApexDocRule: the main description is the text before the first tag
// without comment markers; a class with an @IsTest member is not reported.
func TestApexDoc_main_description_and_test_members(t *testing.T) {
	cases := map[string]bool{
		"/** Text */":                     true,
		"/***/":                           false,
		"/**\n * \n * @param x y\n */":    false,
		"/**\n * Text\n * @return x\n */": true,
		"/**\n *@since 1\n */":            false,
		"/** */":                          false,
		"/**\n ** two stars\n */":         true,
	}
	for comment, want := range cases {
		if got := hasMainDescription(comment); got != want {
			t.Errorf("hasMainDescription(%q) = %v, want %v", comment, got, want)
		}
	}
	got := runRule(t, "net.sourceforge.pmd.lang.apex.rule.documentation.ApexDocRule", "ApexDoc",
		"public class Foo {\n    @IsTest\n    static void t() {}\n}", nil)
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}
