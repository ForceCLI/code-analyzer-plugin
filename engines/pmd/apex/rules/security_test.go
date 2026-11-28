package rules

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// runRuleOn parses the source and runs the rule of the class on it with
// the class's default properties.
func runRuleOn(t *testing.T, class, ruleName, source string) []Violation {
	t.Helper()
	def := Lookup(class)
	if def == nil {
		t.Fatalf("class %s is not registered", class)
	}
	props, _, err := def.ResolveProperties(nil)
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
	vs := Run(root, r, "Foo.cls", ruleName)
	SortViolations(vs)
	return vs
}

const securityPackage = "net.sourceforge.pmd.lang.apex.rule.security."

// TestApexSharingViolations_reports_nested_classes ports PMD's
// ApexSharingViolationsNestedClassTest: every combination of sharing
// declarations and data operations in an outer and an inner class.
func TestApexSharingViolations_reports_nested_classes(t *testing.T) {
	operations := []struct{ name, code string }{
		{"NONE", ""},
		{"DML_DELETE", "Contact c = new Contact(); delete c;"},
		{"DML_INSERT", "Contact c = new Contact(); insert c;"},
		{"DML_MERGE", "Contact c1 = new Contact(); Contact c2 = new Contact(); merge c1 c2;"},
		{"DML_UNDELETE", "Contact c = new Contact(); undelete c;"},
		{"DML_UPDATE", "Contact c = new Contact(); update c;"},
		{"DML_UPSERT", "Contact c = new Contact(); upsert c;"},
		{"METHOD_DATABASE", "Database.query('Select Id from Contact LIMIT 100');"},
		{"SOQL", "[SELECT Name FROM Contact];"},
		{"SOSL", "[FIND 'Foo' IN ALL FIELDS RETURNING Account(Name)];"},
	}
	cases := 0
	for _, outerSharing := range []bool{false, true} {
		for _, outer := range operations {
			for _, innerSharing := range []bool{false, true} {
				for _, inner := range operations {
					var b strings.Builder
					b.WriteString("public ")
					if outerSharing {
						b.WriteString("with sharing ")
					}
					b.WriteString("class Outer {\n")
					if outer.code != "" {
						fmt.Fprintf(&b, "\t\tpublic void outer%s(){ %s }\n", outer.name, outer.code)
					}
					b.WriteString("\tpublic ")
					if innerSharing {
						b.WriteString("with sharing ")
					}
					b.WriteString("class Inner {\n")
					if inner.code != "" {
						fmt.Fprintf(&b, "\t\tpublic void inner%s(){ %s }\n", inner.name, inner.code)
					}
					b.WriteString("\t}\n}\n")
					var want []int
					if outer.code != "" && !outerSharing {
						want = append(want, 1)
					}
					if inner.code != "" && !innerSharing {
						if outer.code != "" {
							want = append(want, 3)
						} else {
							want = append(want, 2)
						}
					}
					got := lines(runRuleOn(t, securityPackage+"ApexSharingViolationsRule", "ApexSharingViolations", b.String()))
					if len(got) == 0 {
						got = nil
					}
					if !slices.Equal(got, want) {
						t.Errorf("lines %v, want %v\n%s", got, want, b.String())
					}
					cases++
				}
			}
		}
	}
	if cases != 400 {
		t.Errorf("%d cases, want 400", cases)
	}
}

// The Java classes of ApexInsecureEndpoint and ApexXSSFromURLParam keep
// the variables they found in a field that is never cleared, so a
// variable of one file counts in the next files that PMD's thread
// analyzes when a class of the same name declares a variable of the same
// name. The port keeps the variables for one file: a second file whose
// variable has no http:// value or URL parameter has no violation.
func TestApexInsecureEndpoint_does_not_carry_variables_to_the_next_file(t *testing.T) {
	first := `public class Foo {
	void a() {
		String url = 'http://example.com';
		req.setEndpoint(url);
	}
}`
	second := `public class Foo {
	void a() {
		String url = getUrl();
		req.setEndpoint(url);
	}
}`
	class := securityPackage + "ApexInsecureEndpointRule"
	if got := runRuleOn(t, class, "ApexInsecureEndpoint", first); len(got) != 1 {
		t.Fatalf("first file: %d violations, want 1", len(got))
	}
	if got := runRuleOn(t, class, "ApexInsecureEndpoint", second); len(got) != 0 {
		t.Errorf("second file: %d violations, want 0", len(got))
	}
}

func TestApexXSSFromURLParam_does_not_carry_variables_to_the_next_file(t *testing.T) {
	first := `public class Foo {
	public String a() {
		String p = ApexPages.currentPage().getParameters().get('p');
		return p;
	}
}`
	second := `public class Foo {
	public String a() {
		String p = getP();
		return p;
	}
}`
	class := securityPackage + "ApexXSSFromURLParamRule"
	if got := runRuleOn(t, class, "ApexXSSFromURLParam", first); len(got) != 1 {
		t.Fatalf("first file: %d violations, want 1", len(got))
	}
	if got := runRuleOn(t, class, "ApexXSSFromURLParam", second); len(got) != 0 {
		t.Errorf("second file: %d violations, want 0", len(got))
	}
}

// The patterns of the rules are Java patterns with CASE_INSENSITIVE: only
// ASCII letters compare without case, and "." does not match a line
// terminator.
func TestSecurityPatterns_match_as_java_patterns(t *testing.T) {
	secrets := map[string]bool{
		"password": true, "myPwd": true, "AUTHTOKEN": true, "sessionId": false, "sessionIdx": false,
		"passUser": false, "passuserToken": true, "sessionid2": false, "samlAssertion": true, "name": false,
		"pass\nword": false, "crypto": true,
	}
	for s, want := range secrets {
		if got := looksLikeSecret(s); got != want {
			t.Errorf("looksLikeSecret(%q) = %v, want %v", s, got, want)
		}
	}
	urls := map[string]bool{
		"http://a": true, "HTTP://A": true, "http://": false, "https://a": false, " http://a": false,
		"http://a\nb": false, "http://a\rb": false, "http://a ": false, "http://a\tb": true,
	}
	for s, want := range urls {
		if got := isHTTPURL(s); got != want {
			t.Errorf("isHTTPURL(%q) = %v, want %v", s, got, want)
		}
	}
	selects := map[string]bool{
		"SELECT Id FROM Account": true, "select\nId": true, "select Id\nFROM x": false, "selectId": false,
		"select ": true, "Select\t\n Id": true, " select Id": false, "select x": false,
	}
	for s, want := range selects {
		if got := isSelectStatement(s); got != want {
			t.Errorf("isSelectStatement(%q) = %v, want %v", s, got, want)
		}
	}
}

// ApexDangerousMethods reports a System.debug call once for each
// variable that looks like a secret, as the Java class does.
func TestApexDangerousMethods_reports_a_call_once_per_secret_variable(t *testing.T) {
	source := `public class Foo {
	void a(String password, String token) {
		System.debug(password + token);
	}
}`
	got := runRuleOn(t, securityPackage+"ApexDangerousMethodsRule", "ApexDangerousMethods", source)
	if len(got) != 2 {
		t.Errorf("%d violations, want 2", len(got))
	}
}

// ASTField.getValue is null for a field without a literal initializer and
// "" for an empty string literal; ApexOpenRedirect treats a String field
// with an empty literal as safe.
func TestApexOpenRedirect_treats_a_field_with_an_empty_literal_as_safe(t *testing.T) {
	source := `public class Foo {
	String empty = '';
	String computed = getUrl();
	PageReference a() { return new PageReference(empty); }
	PageReference b() { return new PageReference(computed); }
}`
	got := runRuleOn(t, securityPackage+"ApexOpenRedirectRule", "ApexOpenRedirect", source)
	if l := lines(got); !slices.Equal(l, []int{5}) {
		t.Errorf("lines %v, want [5]", l)
	}
}
