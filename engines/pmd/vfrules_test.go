package pmd

import (
	encxml "encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// TestVisualforceRules_pass_their_rule_tests runs the 11 Visualforce rules
// the engine maps, read from the vendored rulesets, on the rule tests of
// PMD 7.26.0 (pmd-visualforce/src/test/resources/net/sourceforge/pmd/lang/
// visualforce/rule/security/xml) and of sfca-pmd-rules
// (pmd-rules/src/test/resources/sfca/rulesets/appexchange_visualforce/xml),
// copied to vf/testdata/rules: 75 cases.
func TestVisualforceRules_pass_their_rule_tests(t *testing.T) {
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"visualforce"})
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	seen := map[string]bool{}
	for _, info := range infos {
		if info.LanguageID != "visualforce" || seen[info.Name] {
			continue
		}
		seen[info.Name] = true
		if !isPortedRule(info) {
			t.Errorf("rule %s is not ported", info.Name)
			continue
		}
		t.Run(info.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("vf", "testdata", "rules", info.Name+".xml"))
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
				file := filepath.Join(t.TempDir(), "pages", "Foo.page")
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(pmdTestCode(tc.Code)), 0o644); err != nil {
					t.Fatal(err)
				}
				violations, perrs := runVFFile(file, []*rule{r}, nil)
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
				for _, v := range violations {
					got = append(got, strconv.Itoa(v.BeginLine))
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s: lines %v, want %v", tc.Description, got, want)
				}
			}
		})
	}
	if len(seen) != 11 {
		t.Errorf("%d Visualforce rules, want 11", len(seen))
	}
	if ran != 75 {
		t.Errorf("ran %d cases, want 75", ran)
	}
}

// vfRules are the 11 rules of Visualforce code-analyzer maps.
var vfRules = []string{"AvoidCreateElementScriptLinkTag", "AvoidHardcodedSecretsInVFAttrs",
	"AvoidUnauthorizedApiSessionIdInVisualforce", "AvoidUnauthorizedGetSessionIdInVisualforce", "LoadCSSApexStylesheet",
	"LoadCSSLinkHref", "LoadJavaScriptHtmlScript", "LoadJavaScriptIncludeScript", "VfCsrf", "VfHtmlStyleTagXss", "VfUnescapeEl"}

func runVFRule(t *testing.T, name, code string) []pmdViolation {
	t.Helper()
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"visualforce"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := compileRuleForTest(fetchRuleInfoByRuleName(infos, name))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "pages", "Foo.page")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, perrs := runVFFile(file, []*rule{r}, nil)
	if len(perrs) != 0 {
		t.Fatal(perrs[0].Message)
	}
	sortPMDViolations(violations)
	return violations
}

func vfViolationLines(vs []pmdViolation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, violationLine(v.Rule, "", v.BeginLine, v.BeginColumn, v.EndLine, v.EndColumn, v.Message))
	}
	return out
}

// The cases of PMD's VfUnescapeElTest: the data types of the fields of the
// standard controller's object (source and metadata API formats) and of
// the Apex controller and extensions make expressions of safe types safe.
func TestVfUnescapeEl_uses_the_data_types_of_the_metadata(t *testing.T) {
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"visualforce"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := compileRuleForTest(fetchRuleInfoByRuleName(infos, "VfUnescapeEl"))
	if err != nil {
		t.Fatal(err)
	}
	pages := filepath.Join("vf", "testdata", "metadata", "VfUnescapeEl", "metadata")
	lines := func(first, count int) []int {
		var out []int
		for i := 0; i < count; i++ {
			out = append(out, first+i)
		}
		return out
	}
	// In StandardAccount.page of the source format the last line has two
	// violations.
	sfdxLines := append(lines(14, 19), 32)
	for _, tc := range []struct {
		page  string
		lines []int
	}{
		{filepath.Join("sfdx", "pages", "StandardAccount.page"), sfdxLines},
		{filepath.Join("mdapi", "pages", "StandardAccount.page"), lines(8, 6)},
		{filepath.Join("sfdx", "pages", "ApexController.page"), lines(9, 2)},
		{filepath.Join("sfdx", "pages", "StandardAccountWithExtensions.page"), lines(9, 8)},
	} {
		file, err := filepath.Abs(filepath.Join(pages, tc.page))
		if err != nil {
			t.Fatal(err)
		}
		violations, perrs := runVFFile(file, []*rule{r}, nil)
		if len(perrs) != 0 {
			t.Fatalf("%s: %s", tc.page, perrs[0].Message)
		}
		sortPMDViolations(violations)
		var got []int
		for _, v := range violations {
			got = append(got, v.BeginLine)
			if v.Message != "Avoid unescaped user controlled content in EL" {
				t.Errorf("%s: message %q", tc.page, v.Message)
			}
		}
		if !slices.Equal(got, tc.lines) {
			t.Errorf("%s: lines %v, want %v", tc.page, got, tc.lines)
		}
	}
}

// The language properties apexDirectories and objectsDirectories come from
// the environment variables PMD_VISUALFORCE_APEX_DIRECTORIES and
// PMD_VISUALFORCE_OBJECTS_DIRECTORIES, lists separated by commas.
func TestVfUnescapeEl_reads_the_directories_of_the_environment_variables(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"src/pages/P.page":     "<apex:page controller=\"Ctl\">\n<apex:outputText value=\"{!count}\" escape=\"false\"/>\n</apex:page>\n",
		"apex/other/Ctl.cls":   "public class Ctl { public Integer count { get; set; } }\n",
		"apex/classes/Ctl.cls": "public class Ctl { public String count { get; set; } }\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	page := filepath.Join(dir, "src", "pages", "P.page")
	count := func() int {
		infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"visualforce"})
		if err != nil {
			t.Fatal(err)
		}
		r, err := compileRuleForTest(fetchRuleInfoByRuleName(infos, "VfUnescapeEl"))
		if err != nil {
			t.Fatal(err)
		}
		violations, perrs := runVFFile(page, []*rule{r}, nil)
		if len(perrs) != 0 {
			t.Fatal(perrs[0].Message)
		}
		return len(violations)
	}
	// The default, ../classes, has no class: the type is unknown.
	if got := count(); got != 1 {
		t.Errorf("default: %d violations", got)
	}
	// The first directory that has the class gives the Integer property.
	t.Setenv("PMD_VISUALFORCE_APEX_DIRECTORIES", filepath.Join(dir, "apex", "other")+", ../../apex/classes")
	if got := count(); got != 0 {
		t.Errorf("other first: %d violations", got)
	}
	t.Setenv("PMD_VISUALFORCE_APEX_DIRECTORIES", "../../apex/classes,"+filepath.Join(dir, "apex", "other"))
	if got := count(); got != 1 {
		t.Errorf("classes first: %d violations", got)
	}
	// Both empty: no type resolution.
	t.Setenv("PMD_VISUALFORCE_APEX_DIRECTORIES", "")
	t.Setenv("PMD_VISUALFORCE_OBJECTS_DIRECTORIES", "")
	if got := count(); got != 1 {
		t.Errorf("empty: %d violations", got)
	}
}

// Upstream bug 47: IF with fewer than three arguments is checked as far as
// it goes; upstream's rule fails on the file with an
// ArrayIndexOutOfBoundsException and loses its violations.
func TestVfUnescapeEl_checks_IF_with_fewer_than_three_arguments(t *testing.T) {
	got := vfViolationLines(runVFRule(t, "VfUnescapeEl", "<apex:page>\n<script>var a = \"{!IF(x, y)}\"; var b = \"{!IF(x, JSENCODE(y))}\";</script>\n<script>var c = \"{!c}\";</script>\n</apex:page>\n"))
	want := []string{
		"VfUnescapeEl :2:18-2:29 Avoid unescaped user controlled content in EL",
		"VfUnescapeEl :3:18-3:22 Avoid unescaped user controlled content in EL",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Upstream bug 48: an apex:attribute without a name attribute, or whose
// name value is empty or an EL expression, is not a secret; upstream's
// rule fails on the file with a NullPointerException and loses its
// violations.
func TestAvoidHardcodedSecretsInVFAttrs_goes_on_after_an_attribute_without_a_name(t *testing.T) {
	code := "<apex:component>\n" +
		"  <apex:attribute default=\"abc\" type=\"String\"/>\n" +
		"  <apex:attribute name=\"{!x}\" default=\"abc\"/>\n" +
		"  <apex:attribute name=\"\" default=\"abc\"/>\n" +
		"  <apex:attribute name=\"apiKey\" default=\"abc\"/>\n" +
		"  <apex:attribute name=\"secretKey\" type='String' default=\"abc\"/>\n" +
		"  <c:comp passwordValue=\"x\" Token=\"y\" other=\"z\"/>\n" +
		"</apex:component>\n"
	got := vfViolationLines(runVFRule(t, "AvoidHardcodedSecretsInVFAttrs", code))
	want := []string{
		"AvoidHardcodedSecretsInVFAttrs :5:33-5:46 Potential hardcoded secrets detected in component attributes",
		"AvoidHardcodedSecretsInVFAttrs :7:11-7:28 Potential hardcoded secrets detected in component attributes",
		"AvoidHardcodedSecretsInVFAttrs :7:29-7:38 Potential hardcoded secrets detected in component attributes",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Upstream bug 49: an EL expression that holds only a comment names no
// resource; upstream's four rules fail on such an element with a
// NullPointerException.
func TestStaticResourceRules_skip_an_EL_expression_that_holds_only_a_comment(t *testing.T) {
	code := "<apex:page>\n" +
		"  <apex:stylesheet value=\"{!/* c */}\"/>\n" +
		"  <apex:includeScript value=\"{!/* c */}\"/>\n" +
		"  <script src=\"{!/* c */}\"></script>\n" +
		"  <link rel=\"stylesheet\" href=\"{!/* c */}\"/>\n" +
		"  <apex:includeScript value=\"{!x}\"/>\n" +
		"</apex:page>\n"
	for rule, want := range map[string][]string{
		"LoadCSSApexStylesheet":       nil,
		"LoadCSSLinkHref":             nil,
		"LoadJavaScriptHtmlScript":    nil,
		"LoadJavaScriptIncludeScript": {"LoadJavaScriptIncludeScript :6:29-6:35 Javascript should always be loaded from static resources"},
	} {
		if got := vfViolationLines(runVFRule(t, rule, code)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", rule, got, want)
		}
	}
}

// PMD's Visualforce parser records no NOPMD comments, so no violation of a
// Visualforce rule is suppressed (checked with sf).
func TestVisualforceRules_do_not_suppress_NOPMD(t *testing.T) {
	if got := runVFRule(t, "AvoidUnauthorizedGetSessionIdInVisualforce", "<apex:page>{!GETSESSIONID()} <!-- NOPMD --></apex:page>\n"); len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

// An XPath rule of Visualforce in a custom ruleset runs on the tree of
// engines/pmd/vf with its properties, its message arguments and the
// violationSuppressXPath of PMD.
func TestRunRules_runs_the_xpath_rules_of_visualforce_in_custom_rulesets(t *testing.T) {
	dir := t.TempDir()
	ruleset := filepath.Join(dir, "vf.xml")
	if err := os.WriteFile(ruleset, []byte(`<?xml version="1.0"?>
<ruleset name="VfCustom" xmlns="http://pmd.sourceforge.net/ruleset/2.0.0">
    <description>Visualforce rules</description>
    <rule name="NoMergeField" language="visualforce" message="Merge field {0} of type ${type}" class="net.sourceforge.pmd.lang.rule.xpath.XPathRule">
        <description>d</description>
        <priority>2</priority>
        <properties>
            <property name="type" type="String" value="NUMBER" description="t"/>
            <property name="violationSuppressXPath" value="./ancestor::Element[@LocalName = 'outputLabel']"/>
            <property name="xpath">
                <value><![CDATA[//Identifier[@DataType = $type or @Image = 'name']]]></value>
            </property>
        </properties>
    </rule>
</ruleset>
`), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"src/pages/P.page":    "<apex:page controller=\"Ctl\">\n{!count} {!name} <apex:outputLabel value=\"{!count}\"/>\n</apex:page>\n",
		"src/classes/Ctl.cls": "public class Ctl { public Integer count { get; set; } }\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := DefaultConfig()
	config.CustomRulesets = []string{ruleset}
	engine := NewEngine(config)
	events := collectEvents(engine)
	got := run(t, engine, []string{"NoMergeField"}, newWorkspace(filepath.Join(dir, "src")))
	var lines []string
	for _, v := range got {
		l := v.CodeLocations[0]
		lines = append(lines, violationLine(v.RuleName, filepath.Base(l.File), l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	want := []string{
		"NoMergeField P.page:2:3-2:8 Merge field count of type NUMBER",
		"NoMergeField P.page:2:12-2:16 Merge field name of type NUMBER",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got %q, want %q", lines, want)
	}
	if w := events.logEvents(engineapi.LogLevelWarn); len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}
}
