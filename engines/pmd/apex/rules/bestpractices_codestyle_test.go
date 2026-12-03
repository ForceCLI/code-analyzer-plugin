package rules

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/msgfmt"
)

// runG1Rule runs a rule of the rulesets, by name, on Apex code with
// property values set as a ruleset sets them, and returns the line and
// formatted message of each violation PMD reports.
func runG1Rule(t *testing.T, name, code string, values map[string]string) []string {
	t.Helper()
	rr, ok := loadRulesetRules(t)[name]
	if !ok {
		t.Fatalf("no rule %s", name)
	}
	def := Lookup(rr.Class)
	props, strs, err := def.ResolveProperties(values)
	if err != nil {
		t.Fatal(err)
	}
	r, err := def.New(props)
	if err != nil {
		t.Fatal(err)
	}
	root, err := apex.Parse(code, "Foo.cls")
	if err != nil {
		t.Fatal(err)
	}
	vs := Run(root, r, "Foo.cls", name)
	SortViolations(vs)
	var out []string
	for _, v := range vs {
		pattern := v.Message
		if pattern == "" {
			pattern = rr.Message
		}
		m, err := msgfmt.MakeMessage(pattern, v.Args, func(n string) (string, bool) { s, ok := strs[n]; return s, ok })
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, itoaSlice([]int{v.BeginLine})+": "+m)
	}
	return out
}

func checkViolations(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("violation %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

// The visitor of ApexAssertionsShouldIncludeMessageRule does not visit the
// children of a method call, visits no class that is not a test class
// (also below a test class), and visits trigger bodies, which are not
// classes.
func TestApexAssertionsShouldIncludeMessage_visits_as_pmd_visits(t *testing.T) {
	code := `@IsTest
class Foo {
    @IsTest static void t() {
        System.assert(check(System.assertEquals(1, 2)));
        ASSERT.FAIL();
    }
    class Helper {
        void h() { System.assert(true); }
    }
    @IsTest class NestedTest {
        void h() { Assert.isTrue(true); }
    }
}`
	checkViolations(t, runG1Rule(t, "ApexAssertionsShouldIncludeMessage", code, nil),
		"4: 'System.assert' should have 2 parameters.",
		"5: 'Assert.fail' should have 1 parameters.",
		"11: 'Assert.isTrue' should have 2 parameters.")
	trigger := `trigger T on Account (before insert) {
    System.assertEquals(1, 2);
}`
	checkViolations(t, runG1Rule(t, "ApexAssertionsShouldIncludeMessage", trigger, nil),
		"2: 'System.assertEquals' should have 3 parameters.")
}

// additionalAssertMethodPattern is a String property that the Java rule
// compiles with Pattern.CASE_INSENSITIVE and matches against the whole
// method name.
func TestApexUnitTestClassShouldHaveAsserts_matches_the_additional_pattern_ignoring_case(t *testing.T) {
	code := `@IsTest
class Foo {
    @IsTest static void a() { MyAsserts.check(true); }
    @IsTest static void b() { MyAsserts.checkLater(true); }
}`
	checkViolations(t, runG1Rule(t, "ApexUnitTestClassShouldHaveAsserts", code, map[string]string{"additionalAssertMethodPattern": "myasserts\\.CHECK"}),
		"4: Apex unit tests should System.assert() or assertEquals() or assertNotEquals()")
	checkViolations(t, runG1Rule(t, "ApexUnitTestClassShouldHaveAsserts", code, map[string]string{"additionalAssertMethodPattern": "   "}),
		"3: Apex unit tests should System.assert() or assertEquals() or assertNotEquals()",
		"4: Apex unit tests should System.assert() or assertEquals() or assertNotEquals()")
}

// The Java rule reads seeAllData from any annotation of the modifiers,
// with a boolean literal or a string value equal to "true" in any case,
// and reports the violation on the annotation parameter (PMD 7.29.0).
func TestApexUnitTestShouldNotUseSeeAllDataTrue_reads_boolean_and_string_values(t *testing.T) {
	code := `@IsTest(SEEALLDATA='True')
class Foo {
    @IsTest(seeAllData=true) static void a() {}
    @IsTest(seeAllData=false) static void b() {}
    @IsTest(seeAllData='yes') static void c() {}
}`
	checkViolations(t, runG1Rule(t, "ApexUnitTestShouldNotUseSeeAllDataTrue", code, nil),
		"1: Apex unit tests should not use @isTest(seeAllData = true)",
		"3: Apex unit tests should not use @isTest(seeAllData = true)")
}

// Bind variables are read from the strings passed to Database.query and
// from the strings assigned to the variables passed to it, with white
// space after the colon, and from SOSL queries.
func TestUnusedLocalVariable_finds_bind_variables_in_query_strings(t *testing.T) {
	code := `class Foo {
    void m() {
        Integer a = 1;
        Integer b = 2;
        Integer c = 3;
        String q = 'SELECT Id FROM Account WHERE X = :  A';
        Database.query(q);
        Database.countQuery('SELECT COUNT() FROM Account WHERE Y = :b');
        List<List<SObject>> r = [FIND 'x' RETURNING Account];
    }
}`
	checkViolations(t, runG1Rule(t, "UnusedLocalVariable", code, nil),
		"5: Variable 'c' defined but not used",
		"9: Variable 'r' defined but not used")
}

// The naming rules report the display name of the property, the name and
// the pattern as Pattern.toString gives it.
func TestNamingConventions_report_the_pattern(t *testing.T) {
	code := `public class Foo {
    public static final Integer lowerConstant = 1;
    public enum Color { red }
    public Integer Bad_Property { get; set; }
    void Bad_Method(final Integer Bad_Param) {}
}`
	checkViolations(t, runG1Rule(t, "FieldNamingConventions", code, nil),
		"2: The constant field name 'lowerConstant' doesn't match '[A-Z][A-Z0-9_]*'",
		"3: The enum constant field name 'red' doesn't match '[A-Z][A-Z0-9_]*'")
	checkViolations(t, runG1Rule(t, "PropertyNamingConventions", code, map[string]string{"instancePattern": "[A-Z].*"}))
	checkViolations(t, runG1Rule(t, "MethodNamingConventions", code, nil),
		"5: The instance method name 'Bad_Method' doesn't match '[a-z][a-zA-Z0-9]*'")
	checkViolations(t, runG1Rule(t, "FormalParameterNamingConventions", code, nil),
		"5: The final method parameter name 'Bad_Param' doesn't match '[a-z][a-zA-Z0-9]*'")
}

// FieldDeclarationsShouldBeAtStartRule compares a field with the first
// method (not a property accessor), nested class or initializer block of
// its class.
func TestFieldDeclarationsShouldBeAtStart_ignores_property_accessors(t *testing.T) {
	code := `public class Foo {
    public Integer p { get; set; }
    Integer a;
    void m() {}
    Integer b;
}`
	checkViolations(t, runG1Rule(t, "FieldDeclarationsShouldBeAtStart", code, nil),
		"5: Field declaration for 'b' should be before method declarations in its class")
}

// ApexUnitTestClassShouldHaveRunRelevantTestsAnnotationApiVersionTest of
// PMD 7.29.0, and the cases of ASTApexFile.getApiVersion: a test class
// without critical or testFor is not reported when the apiVersion of the
// class's -meta.xml file is below 66.0; it is reported when the version is
// 66.0 or more, or when it cannot be read.
func TestApexUnitTestClassShouldHaveRunRelevantTestsAnnotation_reads_the_api_version_of_the_meta_xml_file(t *testing.T) {
	source := "@isTest\nprivate class SampleTest {\n\n    @isTest\n    static void validatesOrgWideBehavior() {\n        System.assert(true);\n    }\n}\n"
	meta := func(body string) string {
		return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ApexClass xmlns=\"http://soap.sforce.com/2006/04/metadata\">\n" + body + "\n</ApexClass>\n"
	}
	cases := []struct {
		name string
		meta string // "" for no -meta.xml file
		want int
	}{
		{"low api version", meta("    <apiVersion>65.0</apiVersion>\n    <status>Active</status>"), 0},
		{"high api version", meta("    <apiVersion>67.0</apiVersion>\n    <status>Active</status>"), 1},
		{"api version 66.0", meta("<apiVersion>66.0</apiVersion>"), 1},
		{"integer version with white space", meta("<apiVersion>\n  58\n</apiVersion>"), 0},
		{"java double suffix", meta("<apiVersion>58d</apiVersion>"), 0},
		{"no meta file", "", 1},
		{"no apiVersion element", meta("<status>Active</status>"), 1},
		{"not a number", meta("<apiVersion>v58</apiVersion>"), 1},
		{"prefixed element name", "<m:ApexClass xmlns:m=\"x\"><m:apiVersion>58.0</m:apiVersion></m:ApexClass>", 1},
		{"first of two elements", meta("<apiVersion>58.0</apiVersion><apiVersion>67.0</apiVersion>"), 0},
		{"nested element text", meta("<x><apiVersion>5<!-- c -->8<b>.0</b></apiVersion></x>"), 0},
		{"malformed xml", meta("<apiVersion>58.0</apiVersio>"), 1},
		{"unclosed root element", "<ApexClass><apiVersion>58.0</apiVersion>", 1},
		{"two root elements", "<ApexClass><apiVersion>58.0</apiVersion></ApexClass><b/>", 1},
		{"doctype", "<?xml version=\"1.0\"?>\n<!DOCTYPE ApexClass>\n" + meta("<apiVersion>58.0</apiVersion>")[len("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"):], 1},
		{"byte order mark", "\ufeff" + meta("<apiVersion>58.0</apiVersion>"), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "SampleTest.cls")
			if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.meta != "" {
				if err := os.WriteFile(file+"-meta.xml", []byte(tc.meta), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			root, err := apex.Parse(source, file)
			if err != nil {
				t.Fatal(err)
			}
			r, err := Lookup("net.sourceforge.pmd.lang.apex.rule.bestpractices.ApexUnitTestClassShouldHaveRunRelevantTestsAnnotationRule").New(nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(Run(root, r, file, "ApexUnitTestClassShouldHaveRunRelevantTestsAnnotation")); got != tc.want {
				t.Errorf("%d violations, want %d", got, tc.want)
			}
		})
	}
}

func TestJavaDouble_parses_as_Double_parseDouble_does(t *testing.T) {
	for s, want := range map[string]float64{"66": 66, "66.0": 66, "+66.5": 66.5, "6.6e1": 66, ".5": 0.5, "5.": 5, "66f": 66, "0x1p6": 64, "0x1.08p6d": 66, "-Infinity": math.Inf(-1)} {
		if got, ok := javaDouble(s); !ok || got != want {
			t.Errorf("javaDouble(%q) = %v, %v; want %v", s, got, ok, want)
		}
	}
	if got, ok := javaDouble("NaN"); !ok || !math.IsNaN(got) {
		t.Errorf("javaDouble(NaN) = %v, %v", got, ok)
	}
	for _, s := range []string{"", "inf", "infinity", "nan", "1_000", "0x10", "6 6", "f", "--1", "1e"} {
		if got, ok := javaDouble(s); ok {
			t.Errorf("javaDouble(%q) = %v, want an error", s, got)
		}
	}
}
