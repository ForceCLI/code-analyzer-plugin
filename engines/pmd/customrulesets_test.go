package pmd

// Tests of custom rulesets against code-analyzer 5.16.0: the workspace
// testdata/customRulesetsWorkspace and the cases of
// testdata/customRulesetErrors, with what sf reported for them.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// engineFromWorkspaceConfig creates the engine with the pmd configuration
// of the code-analyzer.yml of a folder, resolved with the folder as
// config root.
func engineFromWorkspaceConfig(t *testing.T, dir string) *Engine {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "code-analyzer.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Engines struct {
			PMD map[string][]string `yaml:"pmd"`
		} `yaml:"engines"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var fields []any
	for _, key := range []string{"java_classpath_entries", "custom_rulesets"} {
		if values, ok := file.Engines.PMD[key]; ok {
			fields = append(fields, key, stringsToAny(values))
		}
	}
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf(fields...), dir)
	return NewEngine(configFromObject(resolved))
}

type capturedRule struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Severity    int      `json:"severity"`
	Tags        []string `json:"tags"`
	Resources   []string `json:"resources"`
}

// expectRulesAsCaptured checks that the engine describes each captured
// rule with sf's severity, tags, description and resources.
func expectRulesAsCaptured(t *testing.T, descriptions []engineapi.RuleDescription, captured []capturedRule) {
	t.Helper()
	for _, c := range captured {
		d := ruleNamed(t, descriptions, c.Name)
		if int(d.SeverityLevel) != c.Severity || !slices.Equal(d.Tags, c.Tags) || d.Description != c.Description ||
			!slices.Equal(nonNil(d.ResourceURLs), nonNil(c.Resources)) {
			t.Errorf("%s:\n got %d %v %q %v\nwant %d %v %q %v", c.Name, d.SeverityLevel, d.Tags, d.Description, d.ResourceURLs,
				c.Severity, c.Tags, c.Description, c.Resources)
		}
	}
}

// customRulesetsWorkspaceRules are the rules the workspace was run with:
// sf code-analyzer run -w force-app -r pmd:CustomApex -r pmd:ReferencedRules
// -r pmd:WholeCategories -r pmd:Patterned -r pmd:OtherLanguages
// -r pmd:JarRules -r pmd:ExampleRules, in the folder of the workspace.
var customRulesetsWorkspaceRules = []string{"AvoidInlineStyles", "AvoidNonRestrictiveQueries", "BrokenXPath",
	"DebugsShouldUseLoggingLevel", "DebugWithLevel", "EagerlyLoadedDescribeSObjectResult", "EmptyCatchBlock",
	"EmptyIfStmt", "ExampleJavaBasedRule", "ExampleXPathBasedRule", "ExcessiveClassLength", "ForbiddenClassName",
	"GlobalVariable", "HighCostOperationInLoop", "InactiveFlowVersion", "JarNamedVariable", "JarSoqlInLoop",
	"MethodNameTooShort", "MissingXPath", "MistypedCDATASection", "NoAlert", "NoCenterElement", "NoMessageRule",
	"OperationWithHighCostInLoop", "OperationWithLimitsInLoop", "PublicField", "TooManyParameters",
	"UseAltAttributeForImages", "VfUnescapeEl"}

// customRulesetsWorkspaceDifferences are the violations of the workspace
// that the port reports differently from sf (Sf) or that only one of them
// reports, with the reason.
var customRulesetsWorkspaceDifferences = []struct{ Sf, Port, Reason string }{
	{"JarNamedVariable force-app/main/default/classes/Util.cls:8:16-8:25 The variable 'baz' has the name this rule reports.", "",
		"a Java rule class from a jar of java_classpath_entries is not run; a warning names it"},
	{"PublicField force-app/main/default/generated/Generated.cls:2:19-2:24 Public field value", "",
		"bug 38: the exclude-pattern of the custom ruleset excludes the file"},
	{"NoAlert force-app/main/default/aura/legacy/legacyHelper.js:4:9-4:14 Avoid calling null",
		"NoAlert force-app/main/default/aura/legacy/legacyHelper.js:4:9-4:14 Avoid calling alert",
		"bug 18: the message argument of a Name node is its identifier"},
	{"UseAltAttributeForImages force-app/main/default/lwc/widget/widget.html:3:5-4:38 The image is missing an alternate text.",
		"UseAltAttributeForImages force-app/main/default/lwc/widget/widget.html:3:5-3:22 The image is missing an alternate text.",
		"bug 31: a void element does not hold the nodes that follow it"},
	{"", "NoAlert force-app/main/default/lwc/widget/widget.js:5:9-5:14 Avoid calling alert",
		"bug 17: Rhino does not parse the class of an LWC component"},
}

// TestRules_match_code_analyzer_on_the_custom_rulesets_workspace compares
// the rules of the custom rulesets of testdata/customRulesetsWorkspace
// with sf's (testdata/sf_rules_customRulesetsWorkspace.json, captured with
// code-analyzer 5.16.0 by sf code-analyzer rules -w force-app with the
// selectors of customRulesetsWorkspaceRules): XPath rules of each
// language with typed properties, references with overrides, whole
// categories with excludes and a priority, a jar ruleset with an XPath
// rule and a Java rule, the example ruleset of sfca-pmd-rules, a custom
// rule with the name of a PMD rule, and a deprecated rule.
func TestRules_match_code_analyzer_on_the_custom_rulesets_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_rules_customRulesetsWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Rules []capturedRule `json:"rules"`
	}
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	dir := testDataPath("customRulesetsWorkspace")
	engine := engineFromWorkspaceConfig(t, dir)
	events := collectEvents(engine)
	descriptions := describe(t, engine, newWorkspace(filepath.Join(dir, "force-app")))
	expectRulesAsCaptured(t, descriptions, captured.Rules)
	var names []string
	for _, c := range captured.Rules {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, customRulesetsWorkspaceRules) {
		t.Errorf("sf's rules: %v", names)
	}
	// PMD rejects references to the rule name InnaccurateNumericLiteral and
	// the rule PomRule is of a language the engine does not describe.
	for _, d := range descriptions {
		if d.Name == "PomRule" {
			t.Errorf("found %s", d.Name)
		}
	}
	warnings := events.logEvents(engineapi.LogLevelWarn)
	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "Discontinue using Rule name category/apex/design.xml/ExcessiveClassLength") {
		t.Errorf("warnings = %v", warnings)
	}
}

// TestRunRules_matches_code_analyzer_on_the_custom_rulesets_workspace
// compares a run of the workspace's custom rules with sf's
// (testdata/sf_run_customRulesetsWorkspace.json, captured with
// code-analyzer 5.17.0 by sf code-analyzer run -w force-app with the
// selectors of customRulesetsWorkspaceRules, with the processing errors
// and warnings of its log). The port differs from sf only as
// customRulesetsWorkspaceDifferences lists, and warns about the rules it
// does not run.
func TestRunRules_matches_code_analyzer_on_the_custom_rulesets_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_customRulesetsWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Violations       []capturedViolation `json:"violations"`
		ProcessingErrors []struct {
			File    string `json:"file"`
			Message string `json:"message"`
		} `json:"processingErrors"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	removed := map[string]bool{}
	replaced := map[string]string{}
	var added []string
	for _, d := range customRulesetsWorkspaceDifferences {
		switch {
		case d.Port == "":
			removed[d.Sf] = true
		case d.Sf == "":
			added = append(added, d.Port)
		default:
			replaced[d.Sf] = d.Port
		}
	}
	var want []string
	for _, v := range captured.Violations {
		line := violationLine(v.Rule, v.File, v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, v.Message)
		if removed[line] {
			delete(removed, line)
			continue
		}
		if r, ok := replaced[line]; ok {
			delete(replaced, line)
			line = r
		}
		want = append(want, line)
	}
	if len(removed) != 0 || len(replaced) != 0 {
		t.Errorf("sf does not report %v %v", removed, replaced)
	}
	want = append(want, added...)

	dir := testDataPath("customRulesetsWorkspace")
	engine := engineFromWorkspaceConfig(t, dir)
	events := collectEvents(engine)
	violations := run(t, engine, customRulesetsWorkspaceRules, newWorkspace(filepath.Join(dir, "force-app")))
	root := dir + string(os.PathSeparator)
	var got []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		got = append(got, violationLine(v.RuleName, strings.TrimPrefix(l.File, root), l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(sortedGot, sortedWant) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(sortedGot, "\n"), strings.Join(sortedWant, "\n"))
	}

	var errs []string
	for _, e := range events.logEvents(engineapi.LogLevelError) {
		errs = append(errs, e.Message)
	}
	var wantErrs []string
	for _, e := range captured.ProcessingErrors {
		wantErrs = append(wantErrs, getMessage("ProcessingErrorForFile", "PMD", filepath.Join(dir, e.File), engineapi.Indent(e.Message, "    ")))
	}
	if !slices.Equal(errs, wantErrs) {
		t.Errorf("errors:\n%s\nwant\n%s", strings.Join(errs, "\n"), strings.Join(wantErrs, "\n"))
	}

	// sf's one warning, without the "[JAVA StdOut]: " of the Java
	// command, and the port's warnings about the rules it does not run.
	var warnings []string
	for _, w := range events.logEvents(engineapi.LogLevelWarn) {
		warnings = append(warnings, w.Message)
	}
	if len(captured.Warnings) != 1 {
		t.Fatalf("sf's warnings: %v", captured.Warnings)
	}
	wantWarnings := []string{
		strings.ReplaceAll(strings.TrimPrefix(captured.Warnings[0], "[JAVA StdOut]: "), "{WORKSPACE}", dir),
		getMessage("RuleNotRunInvalidXPath", "BrokenXPath", `XPST0003: unexpected "" (at offset 9 in "//Method[")`),
		getMessage("JavaRuleNotRun", "JarNamedVariable", "com.example.pmd.NamedVariableRule"),
		getMessage("RuleNotRunMissingXPath", "MissingXPath"),
	}
	if !slices.Equal(warnings, wantWarnings) {
		t.Errorf("warnings:\n%s\nwant\n%s", strings.Join(warnings, "\n"), strings.Join(wantWarnings, "\n"))
	}
}

// customRulesetErrorDifferences are the cases of testdata/customRulesetErrors
// whose error the port reports differently from sf, with the port's
// message after "PMD Exception: \n" ({DIR} for the case's folder).
var customRulesetErrorDifferences = map[string]struct{ Port, Reason string }{
	"invalid-regex": {"  | Cannot load ruleset {DIR}/rs.xml: PMD threw an unexpected exception:\n" +
		"  | error parsing regexp: unterminated [] set in `([`",
		"the message of an invalid regular expression comes from Go's regexp2 package, not from java.util.regex"},
	"unexpected-element":     {"", "bug 41: the message names the element"},
	"processing-instruction": {"", "bug 42: sf fails on a processing instruction before the root element"},
}

// TestDescribeRules_matches_code_analyzer_on_invalid_custom_rulesets checks
// each case of testdata/customRulesetErrors: a folder with a
// code-analyzer.yml, a ruleset and an Apex file, and sf.txt, what
// code-analyzer 5.16.0 logged for sf code-analyzer rules -w . in it (the
// error, the warnings and the rules, with {DIR} for the folder). The
// error is the same, with the lines of PMD's message joined by line
// breaks (bug 39), except for the cases of customRulesetErrorDifferences.
func TestDescribeRules_matches_code_analyzer_on_invalid_custom_rulesets(t *testing.T) {
	cases, err := os.ReadDir(testDataPath("customRulesetErrors"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name(), func(t *testing.T) {
			dir := testDataPath("customRulesetErrors", c.Name())
			data, err := os.ReadFile(filepath.Join(dir, "sf.txt"))
			if err != nil {
				t.Fatal(err)
			}
			sections := parseCapturedSections(strings.ReplaceAll(string(data), "{DIR}", dir))
			engine := engineFromWorkspaceConfig(t, dir)
			events := collectEvents(engine)
			descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, newWorkspace(dir)))
			want, wantsError := sections["error"]
			switch {
			case c.Name() == "no-rules":
				// sf reports the failure of the Java command (bug 40).
				if !strings.Contains(want, "No rules found in ruleset "+filepath.Join(dir, "rs.xml")) {
					t.Errorf("sf: %s", want)
				}
				want = getMessage("NoRulesInRuleset", filepath.Join(dir, "rs.xml"))
			case wantsError:
				want = strings.ReplaceAll(want, "n  | ", "\n  | ")
				if diff, ok := customRulesetErrorDifferences[c.Name()]; ok && diff.Port != "" {
					head, _, _ := strings.Cut(want, "PMD Exception: \n")
					want = head + "PMD Exception: \n" + strings.ReplaceAll(diff.Port, "{DIR}", dir)
				}
			}
			if c.Name() == "processing-instruction" {
				if !strings.Contains(want, "Unhandled node type 7") {
					t.Errorf("sf: %s", want)
				}
				wantsError = false
			}
			if wantsError {
				if err == nil {
					t.Fatalf("no error, want\n%s", want)
				}
				if _, differs := customRulesetErrorDifferences[c.Name()]; !differs || customRulesetErrorDifferences[c.Name()].Port != "" {
					if err.Error() != want {
						t.Errorf("error:\n%s\nwant\n%s", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var rules []capturedRule
			if err := json.Unmarshal([]byte(sections["rules"]), &rules); err != nil {
				t.Fatal(err)
			}
			if c.Name() == "processing-instruction" {
				return
			}
			if c.Name() == "duplicate-rule-names" {
				// sf repeats the tag of the ruleset that lists the rule
				// twice (bug 43).
				for i := range rules {
					rules[i].Tags = slices.Compact(rules[i].Tags)
				}
			}
			expectRulesAsCaptured(t, descriptions, rules)
			var warnings []string
			for _, w := range events.logEvents(engineapi.LogLevelWarn) {
				warnings = append(warnings, "[JAVA StdOut]: "+w.Message)
			}
			if w := sections["warning"]; strings.Join(warnings, "\n") != w {
				t.Errorf("warnings:\n%s\nwant\n%s", strings.Join(warnings, "\n"), w)
			}
		})
	}
}

// parseCapturedSections splits an sf.txt file into its sections:
// "error:", "warning:" and "rules:" lines start them.
func parseCapturedSections(text string) map[string]string {
	sections := map[string]string{}
	name := ""
	var lines []string
	flush := func() {
		if name != "" {
			sections[name] = strings.TrimRight(strings.Join(lines, "\n"), "\n")
		}
	}
	for _, line := range strings.Split(text, "\n") {
		switch line {
		case "error:", "warning:", "rules:":
			flush()
			name, lines = strings.TrimSuffix(line, ":"), nil
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return sections
}

// Upstream's error for an unexpected element of a rule shifts the
// arguments of its message (bug 41); the port names the element.
func TestDescribeRules_names_the_unexpected_element_of_a_rule(t *testing.T) {
	dir := testDataPath("customRulesetErrors", "unexpected-element")
	_, err := engineFromWorkspaceConfig(t, dir).DescribeRules(context.Background(), describeOptions(t, newWorkspace(dir)))
	if err == nil || !strings.Contains(err.Error(), "^^^^^^^ Unexpected element 'banana' in rule Unexp\n") {
		t.Errorf("err = %v", err)
	}
}

// A processing instruction before the root element makes nice-xml-messages
// throw "Unhandled node type 7" for every ruleset (bug 42); the port loads
// the ruleset.
func TestDescribeRules_loads_a_ruleset_with_a_processing_instruction(t *testing.T) {
	dir := testDataPath("customRulesetErrors", "processing-instruction")
	descriptions := describe(t, engineFromWorkspaceConfig(t, dir), newWorkspace(dir))
	expectTags(t, ruleNamed(t, descriptions, "PI"), "Recommended", "Probe", "Apex", "Custom")
}

// The patterns of a ruleset decide which files its rules run on; upstream
// runs every selected rule on every file (bug 38).
func TestRunRules_applies_the_exclude_and_include_patterns_of_a_custom_ruleset(t *testing.T) {
	dir := testDataPath("customRulesetsWorkspace")
	got := run(t, engineFromWorkspaceConfig(t, dir), []string{"PublicField"}, newWorkspace(filepath.Join(dir, "force-app")))
	var files []string
	for _, v := range got {
		files = append(files, filepath.Base(v.CodeLocations[0].File))
	}
	if !slices.Equal(files, []string{"Util.cls", "KeptGenerated.cls"}) {
		t.Errorf("files = %v", files)
	}
}

func TestRuleset_applies_include_patterns_over_exclude_patterns(t *testing.T) {
	res := newResources(nil)
	defer res.close()
	dir := t.TempDir()
	path := filepath.Join(dir, "rs.xml")
	if err := os.WriteFile(path, []byte(`<?xml version="1.0"?>
<ruleset name="P" xmlns="http://pmd.sourceforge.net/ruleset/2.0.0">
<description>d</description>
<exclude-pattern>.*/gen/.*</exclude-pattern>
<exclude-pattern>.*\.trigger</exclude-pattern>
<include-pattern>.*/gen/Keep\.cls</include-pattern>
<rule ref="category/apex/performance.xml/AvoidDebugStatements"/>
</ruleset>
`), 0o644); err != nil {
		t.Fatal(err)
	}
	rs, err := newRulesetLoader(res, nil).loadFromResource(path)
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]bool{
		"/w/src/A.cls":      true,
		"/w/gen/A.cls":      false,
		"/w/gen/Keep.cls":   true,
		`C:\w\gen\B.cls`:    false,
		"/w/src/T.trigger":  false,
		"/w/gen/Keep.cls.x": false,
	} {
		if got := rs.applies(file); got != want {
			t.Errorf("applies(%s) = %v", file, got)
		}
	}
}

// A ruleset can be an http or https URL, as in PMD.
func TestDescribeRules_loads_a_custom_ruleset_from_a_url(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rules.xml" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`<?xml version="1.0"?>
<ruleset name="Remote" xmlns="http://pmd.sourceforge.net/ruleset/2.0.0">
<description>remote</description>
<rule name="RemoteRule" language="apex" message="remote {0}" class="net.sourceforge.pmd.lang.rule.xpath.XPathRule">
<properties><property name="xpath"><value>//MethodCallExpression</value></property></properties>
</rule>
</ruleset>
`))
	}))
	defer server.Close()
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageApex}
	config.CustomRulesets = []string{server.URL + "/rules.xml"}
	expectTags(t, ruleNamed(t, describe(t, NewEngine(config), nil), "RemoteRule"), "Recommended", "Remote", "Apex", "Custom")

	config.CustomRulesets = []string{server.URL + "/missing.xml"}
	_, err := NewEngine(config).DescribeRules(context.Background(), describeOptions(t, nil))
	if err == nil || !strings.Contains(err.Error(), "Cannot resolve rule/ruleset reference '"+server.URL+"/missing.xml'") {
		t.Errorf("err = %v", err)
	}
}

// A relative path that is not found under the config root is not read
// from the current folder: upstream runs Java in the folder of its
// installation.
// PMD 7.29.0 resolves a reference by a relative path against the folder
// of the referencing ruleset (testdata/customRulesetErrors/relative-reference
// has the captured rules), whatever the current folder is.
func TestDescribeRules_resolves_a_relative_reference_against_the_folder_of_the_referencing_ruleset(t *testing.T) {
	dir := testDataPath("customRulesetErrors", "relative-reference")
	t.Chdir(t.TempDir())
	descriptions, err := engineFromWorkspaceConfig(t, dir).DescribeRules(context.Background(), describeOptions(t, newWorkspace(dir)))
	if err != nil {
		t.Fatal(err)
	}
	ruleNamed(t, descriptions, "Other")
}

// Transcribed from pmd-engine.test.ts of code-analyzer-pmd-engine 0.48.0
// ("When a custom ruleset references a rule using a path relative to the
// folder Code Analyzer is run from, then the rule is resolved"), with the
// wrapper ruleset in another folder than the referenced one, so that the
// reference is found by staging and not as a sibling.
func TestDescribeRules_resolves_a_reference_relative_to_the_current_folder(t *testing.T) {
	repo := t.TempDir()
	for _, sub := range []string{"scanner", "config"} {
		if err := os.Mkdir(filepath.Join(repo, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(testDataPath("custom rules", "somecat3.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "scanner", "full.xml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(repo, "config", "wrapper.xml")
	if err := os.WriteFile(wrapper, []byte("<?xml version=\"1.0\"?>\n"+
		"<ruleset name=\"Wrapper\" xmlns=\"http://pmd.sourceforge.net/ruleset/2.0.0\">\n"+
		"  <description>Wrapper</description>\n"+
		"  <rule ref=\"scanner/full.xml/fakerule7\"/>\n"+
		"</ruleset>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.CustomRulesets = []string{wrapper}
	t.Chdir(repo)
	descriptions, err := NewEngine(config).DescribeRules(context.Background(), describeOptions(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	ruleNamed(t, descriptions, "fakerule7")

	// From another folder the reference is not found.
	t.Chdir(t.TempDir())
	_, err = NewEngine(config).DescribeRules(context.Background(), describeOptions(t, nil))
	if err == nil || !strings.Contains(err.Error(), "Cannot resolve rule/ruleset reference 'scanner/full.xml/fakerule7'") {
		t.Errorf("err = %v", err)
	}
}

func TestRefID_parses_references_as_pmd_does(t *testing.T) {
	for _, tc := range []struct {
		ref, ruleSet, rule, normalized string
		absolute                       bool
	}{
		{"category/apex/design.xml", "category/apex/design.xml", "", "category/apex/design.xml", true},
		{"category/apex/design.xml/NcssCount", "category/apex/design.xml", "NcssCount", "category/apex/design.xml/NcssCount", true},
		{" /a/b/rules.XML ", "/a/b/rules.XML", "", "/a/b/rules.XML", true},
		{`C:\rules\r.xml\Rule`, `C:\rules\r.xml`, "Rule", `C:\rules\r.xml/Rule`, true},
		{"NcssCount", "", "NcssCount", "NcssCount", false},
		{"https://example.com/rules", "https://example.com/rules", "", "https://example.com/rules", true},
	} {
		id := newRefID(tc.ref)
		if id.ruleSetReference != tc.ruleSet || id.ruleName != tc.rule || id.absolute != tc.absolute || id.String() != tc.normalized {
			t.Errorf("%q: %+v", tc.ref, id)
		}
	}
	if refs := parseRefs("a.xml/A, b.xml/B"); len(refs) != 2 || refs[1].String() != "b.xml/B" {
		t.Errorf("refs = %+v", refs)
	}
	if refs := parseRefs("  "); len(refs) != 0 {
		t.Errorf("refs = %+v", refs)
	}
}

func TestRuleChainNode_finds_the_node_of_expressions_that_start_with_descendants(t *testing.T) {
	for expr, want := range map[string]string{
		"//UserClass[@SimpleName = 'X']":        "UserClass",
		"\n//Method/ModifierNode\n":             "Method",
		"//Method | //Method[@Static]":          "Method",
		"//Method | //UserClass":                "",
		"/ApexFile//Method":                     "",
		"//Method[count(//A | //B) > 1]":        "Method",
		"(//Method)[1]":                         "",
		"//*[@Image = 'x']":                     "",
		"//ForEachStatement//SoqlExpression[1]": "ForEachStatement",
	} {
		if got := ruleChainNode(expr); got != want {
			t.Errorf("ruleChainNode(%q) = %q, want %q", expr, got, want)
		}
	}
}

func TestPropertyType_parses_values_as_pmds_value_syntax(t *testing.T) {
	for _, tc := range []struct {
		typ, value string
		want       string
		err        string
	}{
		{"String", "  a b  ", "a b", ""},
		{"Integer", " 42 ", "42", ""},
		{"Integer", "+7", "7", ""},
		{"Integer", "4.2", "", `For input string: "4.2"`},
		{"Integer", "", "", `For input string: ""`},
		{"Long", "9000000000", "9000000000", ""},
		{"Double", "1.5", "1.5", ""},
		{"Double", "2", "2.0", ""},
		{"Double", "", "", "empty String"},
		{"Double", "x", "", `For input string: "x"`},
		{"Boolean", " TRUE ", "true", ""},
		{"Boolean", "yes", "false", ""},
		{"List[String]", "a, b ,,c,", "[a, b, , c]", ""},
		{"List[String]", `a\,b,c`, "[a,b, c]", ""},
		{"List[Integer]", "1,2", "[1, 2]", ""},
		{"List[Integer]", "1,x", "", `For input string: "x"`},
		{"Character", "ab", "", "'ab' should be exactly one character in length"},
		{"Regex", "a+b", "a+b", ""},
	} {
		v, err := propertyTypeByName(tc.typ).parse(tc.value)
		switch {
		case tc.err != "":
			if err == nil || err.Error() != tc.err {
				t.Errorf("%s %q: err = %v, want %s", tc.typ, tc.value, err, tc.err)
			}
		case err != nil:
			t.Errorf("%s %q: %v", tc.typ, tc.value, err)
		case propertyString(v) != tc.want:
			t.Errorf("%s %q = %s, want %s", tc.typ, tc.value, propertyString(v), tc.want)
		}
	}
	if msg := propertyTypeByName("Integer").checkBounds(int64(50), "1", "10"); msg != "'50' should be between 1 and 10" {
		t.Errorf("bounds = %q", msg)
	}
	if msg := propertyTypeByName("Double").checkBounds(0.5, "1", ""); msg != "'0.5' should be greater or equal to 1.0" {
		t.Errorf("bounds = %q", msg)
	}
}

// writeRuleset writes a custom ruleset of rules (rule elements) to a
// temporary folder and returns its path.
func writeRuleset(t *testing.T, rules string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rules.xml")
	content := `<?xml version="1.0"?>
<ruleset name="Test Rules" xmlns="http://pmd.sourceforge.net/ruleset/2.0.0">
<description>Rules of a test</description>
` + rules + `
</ruleset>
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func xpathRule(name, language, message, expression, extra string) string {
	return `<rule name="` + name + `" language="` + language + `" message="` + message + `" class="net.sourceforge.pmd.lang.rule.xpath.XPathRule">` +
		`<properties>` + extra + `<property name="xpath"><value><![CDATA[` + expression + `]]></value></property></properties></rule>`
}

// PMD applies a rule only when the default version of its language, which
// code-analyzer gives PMD for every file (Apex 67 in PMD 7.29.0), is within
// the rule's minimumLanguageVersion and maximumLanguageVersion. Checked with
// code-analyzer 5.17.0: of rules with these versions, Min61 and Min67 report
// violations and Max60 does not.
func TestRunRules_applies_rules_by_their_language_versions(t *testing.T) {
	ruleset := writeRuleset(t,
		strings.Replace(xpathRule("Max60", "apex", "m", "//MethodCallExpression", ""), `language="apex"`, `language="apex" maximumLanguageVersion="60"`, 1)+
			strings.Replace(xpathRule("Min52", "apex", "m", "//MethodCallExpression", ""), `language="apex"`, `language="apex" minimumLanguageVersion="52"`, 1)+
			strings.Replace(xpathRule("Min61", "apex", "m", "//MethodCallExpression", ""), `language="apex"`, `language="apex" minimumLanguageVersion="61"`, 1)+
			strings.Replace(xpathRule("Min67", "apex", "m", "//MethodCallExpression", ""), `language="apex"`, `language="apex" minimumLanguageVersion="67"`, 1)+
			strings.Replace(xpathRule("Range", "apex", "m", "//MethodCallExpression", ""), `language="apex"`, `language="apex" minimumLanguageVersion="55" maximumLanguageVersion="66"`, 1))
	config := DefaultConfig()
	config.CustomRulesets = []string{ruleset}
	got := run(t, NewEngine(config), []string{"Max60", "Min52", "Min61", "Min67", "Range"}, newWorkspace(testDataPath("samplePmdWorkspace", "sampleViolations", "AvoidDebugStatements.cls")))
	var names []string
	for _, v := range got {
		names = append(names, v.RuleName)
	}
	if slices.Sort(names); !slices.Equal(names, []string{"Min52", "Min61", "Min67"}) {
		t.Errorf("rules = %v", names)
	}
}

// violationSuppressRegex matches the whole message; violationSuppressXPath
// is evaluated with the node of the violation as context item, for rules
// of every language.
func TestRunRules_suppresses_violations_with_the_suppression_properties(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a.js":   "function keep() { alert(1); }\nfunction quiet() { alert(2); }\nconfirm(3);\n",
		"a.xml":  "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<root><item>keep</item><item>drop</item><other><item>x</item></other></root>\n",
		"a.html": "<div><center>keep</center><p><center>drop</center></p></div>\n",
	}
	var paths []string
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	ruleset := writeRuleset(t,
		xpathRule("JsCalls", "ecmascript", "call of {0}", "//FunctionCall/Name",
			`<property name="violationSuppressXPath" value="./ancestor::FunctionNode[Name/@Identifier = 'quiet']"/>`+
				`<property name="violationSuppressRegex" value="call of conf.*"/>`)+
			xpathRule("XmlItems", "xml", "item", "//item", `<property name="violationSuppressXPath" value="./text[@Text = 'drop'] | ./ancestor::other"/>`)+
			xpathRule("HtmlCenters", "html", "center", "//center", `<property name="violationSuppressXPath" value="./ancestor::p"/>`))
	config := DefaultConfig()
	config.CustomRulesets = []string{ruleset}
	got := run(t, NewEngine(config), []string{"JsCalls", "XmlItems", "HtmlCenters"}, newWorkspace(paths...))
	var lines []string
	for _, v := range got {
		l := v.CodeLocations[0]
		lines = append(lines, v.RuleName+" "+filepath.Base(l.File)+":"+itoa(l.StartLine)+":"+itoa(l.StartColumn)+" "+v.Message)
	}
	slices.Sort(lines)
	want := []string{
		"HtmlCenters a.html:1:6 center",
		"JsCalls a.js:1:19 call of alert",
		"XmlItems a.xml:2:7 item",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}
