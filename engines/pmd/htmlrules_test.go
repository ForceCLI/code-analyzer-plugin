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

// TestHTMLRules_pass_their_rule_tests runs the 5 HTML rules the engine
// maps, read from the vendored rulesets, on the rule tests of PMD 7.26.0
// (pmd-html/src/test/resources/net/sourceforge/pmd/lang/html/rule/
// bestpractices/xml) and of sfca-pmd-rules
// (pmd-rules/src/test/resources/sfca/rulesets/appexchange_html/xml),
// copied to html/testdata/rules: 10 cases. An expected line "2-2" gives
// the begin and end line.
func TestHTMLRules_pass_their_rule_tests(t *testing.T) {
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"html"})
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	seen := map[string]bool{}
	for _, info := range infos {
		if info.LanguageID != "html" || seen[info.Name] {
			continue
		}
		seen[info.Name] = true
		if !isPortedRule(info) {
			t.Errorf("rule %s is not ported", info.Name)
			continue
		}
		t.Run(info.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("html", "testdata", "rules", info.Name+".xml"))
			if err != nil {
				t.Fatal(err)
			}
			var rt jsRuleTests
			if err := encxml.Unmarshal(data, &rt); err != nil {
				t.Fatal(err)
			}
			for _, tc := range rt.Tests {
				ran++
				r, err := compileRuleForTest(info)
				if err != nil {
					t.Fatal(err)
				}
				file := filepath.Join(t.TempDir(), "Foo.html")
				if err := os.WriteFile(file, []byte(pmdTestCode(tc.Code)), 0o644); err != nil {
					t.Fatal(err)
				}
				violations, perrs := runHTMLFile(file, []*rule{r})
				if len(perrs) != 0 {
					t.Errorf("%s: %s", tc.Description, perrs[0].Message)
					continue
				}
				if len(violations) != tc.ExpectedProblems {
					t.Errorf("%s: %d violations, want %d", tc.Description, len(violations), tc.ExpectedProblems)
					continue
				}
				if tc.LineNumbers == "" {
					continue
				}
				var want, got []string
				for _, s := range strings.Split(tc.LineNumbers, ",") {
					want = append(want, strings.TrimSpace(s))
				}
				sortPMDViolations(violations)
				for i, v := range violations {
					line := strconv.Itoa(v.BeginLine)
					if i < len(want) && strings.Contains(want[i], "-") {
						line += "-" + strconv.Itoa(v.EndLine)
					}
					got = append(got, line)
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s: lines %v, want %v", tc.Description, got, want)
				}
			}
		})
	}
	if len(seen) != 5 {
		t.Errorf("%d HTML rules, want 5", len(seen))
	}
	if ran != 10 {
		t.Errorf("ran %d cases, want 10", ran)
	}
}

func runHTMLRule(t *testing.T, name, code string) []pmdViolation {
	t.Helper()
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"html"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := compileRuleForTest(fetchRuleInfoByRuleName(infos, name))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "Foo.html")
	if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, perrs := runHTMLFile(file, []*rule{r})
	if len(perrs) != 0 {
		t.Fatal(perrs[0].Message)
	}
	sortPMDViolations(violations)
	return violations
}

func htmlViolationLines(vs []pmdViolation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, violationLine(v.Rule, "", v.BeginLine, v.BeginColumn, v.EndLine, v.EndColumn, v.Message))
	}
	return out
}

// Upstream bug 35: an aura:attribute without a name is not a secret, and
// the other violations of the file are reported.
func TestAvoidHardCodedCredentialsInAura_goes_on_after_an_attribute_without_a_name(t *testing.T) {
	code := "<aura:component>\n" +
		"    <aura:attribute type=\"String\" default=\"x\"/>\n" +
		"    <aura:attribute name=\"apiKey\" type=\"String\" default=\"x\"/>\n" +
		"</aura:component>\n"
	got := htmlViolationLines(runHTMLRule(t, "AvoidHardCodedCredentialsInAura", code))
	want := []string{`AvoidHardCodedCredentialsInAura :3:5-3:61 Detected a potential hard coded secret in aura:attribute "apiKey"`}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Upstream bug 36: the rules match element and attribute names without
// regard to case.
func TestHTMLRules_match_names_in_any_case(t *testing.T) {
	code := "<HTML>\n<IMG SRC=\"a.png\"/>\n<P STYLE=\"x\">t</P>\n<Img Alt=\"b\" src=\"b.png\"/>\n" +
		"<SCRIPT TYPE=\"text/javascript\"></SCRIPT>\n<LINK REL=\"StyleSheet\" Type=\"text/css\"/>\n" +
		"<AURA:UNESCAPEDHTML value=\"x\"/>\n<C:Foo ApiKey=\"k\"/>\n</HTML>\n"
	for rule, want := range map[string][]string{
		"UseAltAttributeForImages":        {"UseAltAttributeForImages :2:1-2:18 The image is missing an alternate text."},
		"AvoidInlineStyles":               {"AvoidInlineStyles :3:1-3:18 Avoid inline styles"},
		"UnnecessaryTypeAttribute":        {"UnnecessaryTypeAttribute :5:1-5:40 Type attribute for link and script elements is not needed.", "UnnecessaryTypeAttribute :6:1-6:40 Type attribute for link and script elements is not needed."},
		"AvoidUnescapedHtmlInAura":        {"AvoidUnescapedHtmlInAura :7:1-7:31 Detected use of aura:unescapedHtml"},
		"AvoidHardCodedCredentialsInAura": {`AvoidHardCodedCredentialsInAura :8:1-8:19 Detected a potential hard coded secret in aura:attribute "ApiKey"`},
	} {
		if got := htmlViolationLines(runHTMLRule(t, rule, code)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", rule, got, want)
		}
	}
}

// Upstream bugs 30, 31, 32, 33 and 37: the regions of the reported
// elements are those of their source, and the content of a script is not
// markup.
func TestHTMLRules_report_the_regions_of_the_source(t *testing.T) {
	code := "<div>\n" +
		"<img src=\"a.png\">\n" + // void element, followed by siblings
		"<p style=\"x\">a &amp; b</p>\n" + // decoded text length
		"<span class=\"{!v.n > 3}\" style=\"y\"/>\n" + // > in a value
		"<i style=\"z\">c</i\n>\n" + // end tag with a line break
		"<script>var s = '<img src=q>';</script>\n" + // markup in a script
		"</div>\n"
	got := append(htmlViolationLines(runHTMLRule(t, "UseAltAttributeForImages", code)), htmlViolationLines(runHTMLRule(t, "AvoidInlineStyles", code))...)
	want := []string{
		"UseAltAttributeForImages :2:1-2:17 The image is missing an alternate text.",
		"AvoidInlineStyles :3:1-3:26 Avoid inline styles",
		"AvoidInlineStyles :4:1-4:36 Avoid inline styles",
		"AvoidInlineStyles :5:1-6:1 Avoid inline styles",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// PMD's HTML parser records no NOPMD comments, so no violation of an HTML
// rule is suppressed (checked with sf).
func TestHTMLRules_do_not_suppress_NOPMD(t *testing.T) {
	if got := runHTMLRule(t, "AvoidInlineStyles", "<!-- NOPMD --><p style=\"x\">t</p> <!-- NOPMD -->\n"); len(got) != 1 {
		t.Errorf("got %v", got)
	}
}
