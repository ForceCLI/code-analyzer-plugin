package pmd

// Tests transcribed from test/pmd-engine.test.ts and
// test/pmd-rule-mappings.test.ts of code-analyzer-pmd-engine 0.48.0, with
// upstream's custom rulesets and jar files (testdata/custom rules). Tests
// of rules that are not ported and of the Java command logs are adapted
// or left out; each test says how.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type expectedRules struct {
	apex, html, javascript, visualforce, xml, all []engineapi.RuleDescription
}

func loadExpectedRules(t *testing.T) expectedRules {
	t.Helper()
	var e expectedRules
	e.apex = expectedRulesFromGoldFile(t, "rules_apexOnly.goldfile.json")
	e.html = expectedRulesFromGoldFile(t, "rules_htmlOnly.goldfile.json")
	e.javascript = expectedRulesFromGoldFile(t, "rules_javascriptOnly.goldfile.json")
	e.visualforce = expectedRulesFromGoldFile(t, "rules_visualforceOnly.goldfile.json")
	e.xml = expectedRulesFromGoldFile(t, "rules_xmlOnly.goldfile.json")
	e.all = sortRulesByName(e.apex, e.html, e.javascript, e.visualforce, e.xml)
	return e
}

func TestEngine_getName_returns_pmd(t *testing.T) {
	if name := NewEngine(DefaultConfig()).Name(); name != "pmd" {
		t.Errorf("name = %s", name)
	}
}

func TestDescribeRules_with_defaults_and_no_workspace_returns_the_rules_of_all_languages(t *testing.T) {
	expected := loadExpectedRules(t)
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	descriptions := describe(t, engine, nil)
	expectDescriptions(t, descriptions, expected.all)

	// Upstream also checks the Fine logs of its java command, which the
	// port does not run.
	if got := events.describeProgress(); !slices.Equal(got, []float64{5, 14, 77, 86, 95, 100}) {
		t.Errorf("progress = %v", got)
	}
	expectDescriptions(t, describe(t, engine, nil), descriptions)
}

func TestDescribeRules_with_a_workspace_targeting_only_apex_code_returns_only_apex_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	workspace := newWorkspaceWithTargets([]string{testDataPath("samplePmdWorkspace")}, []string{testDataPath("samplePmdWorkspace", "dummy.cls")})
	expectDescriptions(t, describe(t, NewEngine(DefaultConfig()), workspace), expected.apex)
}

func TestDescribeRules_with_a_workspace_targeting_apex_and_visualforce_code_returns_their_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	workspace := newWorkspaceWithTargets([]string{testDataPath()}, []string{
		testDataPath("samplePmdWorkspace", "dummy.trigger"),
		testDataPath("samplePmdWorkspace", "dummy.page"),
	})
	expectDescriptions(t, describe(t, NewEngine(DefaultConfig()), workspace), sortRulesByName(expected.apex, expected.visualforce))
}

func TestDescribeRules_with_a_workspace_of_apex_and_text_files_returns_only_apex_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	workspace := newWorkspace(testDataPath("samplePmdWorkspace", "dummy.trigger"), testDataPath("samplePmdWorkspace", "dummy.txt"))
	expectDescriptions(t, describe(t, NewEngine(DefaultConfig()), workspace), expected.apex)
}

func TestDescribeRules_with_a_workspace_of_only_visualforce_code_returns_only_visualforce_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	workspace := newWorkspace(testDataPath("samplePmdWorkspace", "dummy.page"))
	expectDescriptions(t, describe(t, NewEngine(DefaultConfig()), workspace), expected.visualforce)
}

func TestDescribeRules_with_a_workspace_of_no_supported_files_returns_no_rules(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	if got := describe(t, engine, newWorkspace(testDataPath("samplePmdWorkspace", "dummy.txt"))); len(got) != 0 {
		t.Errorf("got %d rules", len(got))
	}
	if got := events.describeProgress(); !slices.Equal(got, []float64{5, 100}) {
		t.Errorf("progress = %v", got)
	}
}

func TestDescribeRules_with_all_available_rule_languages_returns_all_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	config := DefaultConfig()
	config.RuleLanguages = append([]string{}, pmdAvailableLanguages...)
	descriptions := describe(t, NewEngine(config), nil)
	expectDescriptions(t, descriptions, expected.all)

	// No PMD rule has a '-' in its name, since the engine uses it for the
	// names of rules that several languages share.
	languages := regexp.MustCompile(`^(apex|html|javascript|typescript|visualforce|xml)$`)
	seen := map[string]bool{}
	for _, d := range descriptions {
		if i := strings.Index(d.Name, "-"); i >= 0 && !languages.MatchString(d.Name[i+1:]) {
			t.Errorf("%s contains a '-' which is a reserved character for our PMD rules", d.Name)
		}
		if seen[d.Name] {
			t.Errorf("the rule name %s appears more than once", d.Name)
		}
		seen[d.Name] = true
	}
}

func TestDescribeRules_with_zero_rule_languages_returns_no_rules(t *testing.T) {
	config := DefaultConfig()
	config.RuleLanguages = []string{}
	if got := describe(t, NewEngine(config), nil); len(got) != 0 {
		t.Errorf("got %d rules", len(got))
	}
}

func TestDescribeRules_with_several_rule_languages_and_only_javascript_files_returns_javascript_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageJavaScript, LanguageXML}
	workspace := newWorkspace(testDataPath("samplePmdWorkspace", "dummy.js"))
	expectDescriptions(t, describe(t, NewEngine(config), workspace), expected.javascript)
}

func TestDescribeRules_with_txt_files_associated_with_javascript_returns_javascript_rules(t *testing.T) {
	expected := loadExpectedRules(t)
	config := DefaultConfig()
	config.FileExtensions[LanguageJavaScript] = []string{".txt"}
	workspace := newWorkspace(testDataPath("samplePmdWorkspace", "sampleViolations", "WhileLoopsMustUseBraces.txt"))
	expectDescriptions(t, describe(t, NewEngine(config), workspace), expected.javascript)
}

func customRulesPath(parts ...string) string {
	return testDataPath(append([]string{"custom rules"}, parts...)...)
}

func expectTags(t *testing.T, d engineapi.RuleDescription, want ...string) {
	t.Helper()
	if !slices.Equal(d.Tags, want) {
		t.Errorf("%s: tags = %v, want %v", d.Name, d.Tags, want)
	}
}

func expectSeverity(t *testing.T, d engineapi.RuleDescription, want engineapi.SeverityLevel) {
	t.Helper()
	if d.SeverityLevel != want {
		t.Errorf("%s: severity = %v, want %v", d.Name, d.SeverityLevel, want)
	}
}

func TestDescribeRules_with_a_custom_ruleset_overriding_the_priority_of_standard_rules_uses_the_overridden_severity(t *testing.T) {
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageApex}
	config.CustomRulesets = []string{customRulesPath("custom-sevs.xml")}
	descriptions := describe(t, NewEngine(config), nil)

	// Priority 3 overridden with 1.
	d := ruleNamed(t, descriptions, "ApexDangerousMethods")
	expectSeverity(t, d, engineapi.SeverityHigh)
	expectTags(t, d, "Recommended", "Security", "Apex", "SeverityOverrides")
	// Priority 5 overridden with 1, which replaces the severity of
	// RULE_MAPPINGS.
	d = ruleNamed(t, descriptions, "UnusedLocalVariable")
	expectSeverity(t, d, engineapi.SeverityHigh)
	expectTags(t, d, "Recommended", "BestPractices", "Apex", "SeverityOverrides")
	// Referenced without an override: its own priority 1 replaces the
	// severity of RULE_MAPPINGS.
	d = ruleNamed(t, descriptions, "OneDeclarationPerLine")
	expectSeverity(t, d, engineapi.SeverityHigh)
	expectTags(t, d, "Recommended", "CodeStyle", "Apex", "SeverityOverrides")
}

func TestDescribeRules_with_custom_rulesets_from_disk_adds_their_rules(t *testing.T) {
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageApex, LanguageJavaScript}
	config.CustomRulesets = []string{customRulesPath("somecat3.xml"), customRulesPath("subfolder", "somecat4.xml")}
	descriptions := describe(t, NewEngine(config), nil)

	d := ruleNamed(t, descriptions, "fakerule7")
	expectSeverity(t, d, engineapi.SeverityLow)
	expectTags(t, d, "Recommended", "SomeCat3", "Apex", "Custom")
	if !slices.Equal(d.ResourceURLs, []string{"https://docs.pmd-code.org/pmd-doc-7.0.0/pmd_rules_apex_performance.html#avoiddebugstatements"}) {
		t.Errorf("resource URLs = %v", d.ResourceURLs)
	}
	if !strings.Contains(d.Description, "Debug statements contribute") {
		t.Errorf("description = %q", d.Description)
	}
	ruleNamed(t, descriptions, "fakerule8")
	ruleNamed(t, descriptions, "fakerule9")
	d = ruleNamed(t, descriptions, "fakerule10")
	// Without a priority, a description and an externalInfoUrl.
	expectSeverity(t, d, engineapi.SeverityLow)
	if d.Description != "" || len(d.ResourceURLs) != 0 {
		t.Errorf("fakerule10 = %+v", d)
	}
	expectTags(t, d, "Recommended", "SomeCat4", "Javascript", "Custom")
	for _, name := range []string{"fakerule11", "fakerule12", "fakerule13", "fakerule14"} {
		ruleNamed(t, descriptions, name)
	}

	// A standard rule that a custom ruleset references gets the tag of the
	// custom ruleset's name.
	expectTags(t, ruleNamed(t, descriptions, "DebugsShouldUseLoggingLevel"), "Recommended", "BestPractices", "Apex", "SomeCat3")
}

func TestDescribeRules_with_the_example_ruleset_of_sfca_pmd_rules_adds_its_rules(t *testing.T) {
	config := DefaultConfig()
	config.CustomRulesets = []string{"sfca/rulesets/examples.xml"}
	descriptions := describe(t, NewEngine(config), nil)

	d := ruleNamed(t, descriptions, "ExampleJavaBasedRule")
	if d.Description != `Example Java Based Rule - Detects when a variable is called "foo".` {
		t.Errorf("description = %q", d.Description)
	}
	expectSeverity(t, d, engineapi.SeverityModerate)
	expectTags(t, d, "Recommended", "ExampleRules", "Apex", "Custom")
	d = ruleNamed(t, descriptions, "ExampleXPathBasedRule")
	if d.Description != `Example XPath Based Rule - Detects when a variable is called "bar".` {
		t.Errorf("description = %q", d.Description)
	}
	expectSeverity(t, d, engineapi.SeverityLow)
	expectTags(t, d, "Recommended", "ExampleRules", "Apex", "Custom")
}

func TestDescribeRules_with_jar_files_on_the_classpath_and_their_rulesets_adds_their_rules(t *testing.T) {
	config := DefaultConfig()
	config.JavaClasspathEntries = []string{customRulesPath("rulesets_apex_rules1.jar"), customRulesPath("category_joshapex_somecat2.jar")}
	config.CustomRulesets = []string{"rulesets/apex/rules1.xml", "category/joshapex/somecat2.xml"}
	descriptions := describe(t, NewEngine(config), nil)

	d := ruleNamed(t, descriptions, "fakerule1")
	expectSeverity(t, d, engineapi.SeverityModerate)
	expectTags(t, d, "Recommended", "Rulesets1", "Apex", "Custom")
	ruleNamed(t, descriptions, "fakerule2")
	ruleNamed(t, descriptions, "fakerule3")
	d = ruleNamed(t, descriptions, "fakerule4")
	expectSeverity(t, d, engineapi.SeverityModerate)
	expectTags(t, d, "Recommended", "SomeCat2", "Apex", "Custom")
	ruleNamed(t, descriptions, "fakerule5")
	ruleNamed(t, descriptions, "fakerule6")
}

func TestDescribeRules_with_a_jar_file_on_the_classpath_but_not_its_ruleset_does_not_add_its_rules(t *testing.T) {
	config := DefaultConfig()
	config.JavaClasspathEntries = []string{customRulesPath("rulesets_apex_rules1.jar"), customRulesPath("category_joshapex_somecat2.jar")}
	config.CustomRulesets = []string{"category/joshapex/somecat2.xml"}
	descriptions := describe(t, NewEngine(config), nil)
	for _, d := range descriptions {
		if slices.Contains([]string{"fakerule1", "fakerule2", "fakerule3"}, d.Name) {
			t.Errorf("found %s", d.Name)
		}
	}
	for _, name := range []string{"fakerule4", "fakerule5", "fakerule6"} {
		ruleNamed(t, descriptions, name)
	}
}

// Upstream resolves somecat3.xml and subfolder/somecat4.xml against the
// folder of the classpath entry and finds the rulesets of the jar files in
// the folder.
func TestDescribeRules_with_a_folder_on_the_classpath_finds_its_rulesets_and_those_of_its_jar_files(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf(
		"rule_languages", []any{"apex", "javascript"},
		"java_classpath_entries", []any{customRulesPath()},
		"custom_rulesets", []any{"somecat3.xml", "subfolder/somecat4.xml", "rulesets/apex/rules1.xml", "category/joshapex/somecat2.xml"},
	), testFolder)
	descriptions := describe(t, NewEngine(configFromObject(resolved)), nil)
	for i := 1; i <= 14; i++ {
		ruleNamed(t, descriptions, "fakerule"+itoa(i))
	}
}

func TestDescribeRules_with_a_custom_ruleset_that_cannot_be_found_errors(t *testing.T) {
	config := DefaultConfig()
	config.CustomRulesets = []string{"does/not/exist.xml"}
	_, err := NewEngine(config).DescribeRules(context.Background(), describeOptions(t, nil))
	want := "PMD errored when attempting to load a custom ruleset \"does/not/exist.xml\". " +
		"Make sure the resource is a valid ruleset file on disk or on the Java classpath.\n\nPMD Exception:"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("err = %v", err)
	}

	// Without files of any rule language, upstream does not load them.
	if got := describe(t, NewEngine(config), newWorkspace(testDataPath("samplePmdWorkspace", "dummy.txt"))); len(got) != 0 {
		t.Errorf("got %d rules", len(got))
	}
}

// pmd-rule-mappings.test.ts: the rules the engine describes are the rules
// of RULE_MAPPINGS.
func TestRuleMappings_match_the_rules_of_all_languages(t *testing.T) {
	descriptions := describe(t, NewEngine(DefaultConfig()), nil)
	var names []string
	for _, d := range descriptions {
		names = append(names, d.Name)
	}
	for _, m := range ruleMappings {
		if !slices.Contains(names, m.name) {
			t.Errorf("%s is in RULE_MAPPINGS but is not a rule of the bundled rulesets", m.name)
		}
	}
	for _, name := range names {
		if _, ok := ruleMappingsByName()[name]; !ok {
			t.Errorf("%s is missing from RULE_MAPPINGS", name)
		}
	}
}

func TestEngineVersion_resembles_a_semantic_version(t *testing.T) {
	version, err := NewEngine(DefaultConfig()).EngineVersion(context.Background())
	if err != nil || !regexp.MustCompile(`^\d+\.\d+\.\d+`).MatchString(version) {
		t.Errorf("version = %q, %v", version, err)
	}
}

func TestRunRules_with_zero_rule_names_returns_zero_violations(t *testing.T) {
	if got := run(t, NewEngine(DefaultConfig()), nil, newWorkspace(testDataPath("samplePmdWorkspace"))); len(got) != 0 {
		t.Errorf("got %s", formatViolations(got))
	}
}

func TestRunRules_with_a_workspace_of_zero_relevant_files_returns_zero_violations(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	got := run(t, engine, []string{"OperationWithLimitsInLoop", "VfUnescapeEl"}, newWorkspace(testDataPath("samplePmdWorkspace", "dummy.txt")))
	if len(got) != 0 {
		t.Errorf("got %s", formatViolations(got))
	}
	if got := events.runProgress(); !slices.Equal(got, []float64{2, 100}) {
		t.Errorf("progress = %v", got)
	}
}

func TestRunRules_with_rules_not_relevant_to_the_workspace_returns_zero_violations(t *testing.T) {
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageXML}
	got := run(t, NewEngine(config), []string{"OperationWithLimitsInLoop", "VfUnescapeEl"}, newWorkspace(testDataPath("samplePmdWorkspace", "dummy.xml")))
	if len(got) != 0 {
		t.Errorf("got %s", formatViolations(got))
	}
}

func TestRunRules_with_relevant_files_containing_violations_returns_the_violations(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	workspace := newWorkspace(testDataPath("samplePmdWorkspace"))
	got := run(t, engine, []string{"OperationWithLimitsInLoop", "VfUnescapeEl"}, workspace)
	if len(got) != 3 {
		t.Errorf("got %s", formatViolations(got))
	}
	expectContainsViolation(t, got, sampleViolation("OperationWithLimitsInLoop", "Avoid operations in loops that may hit governor limits",
		"OperationWithLimitsInLoop.cls", 4, 38, 4, 62))
	expectContainsViolation(t, got, sampleViolation("VfUnescapeEl", "Avoid unescaped user controlled content in EL",
		"VfUnescapeEl.page", 3, 19, 3, 26))
	expectContainsViolation(t, got, sampleViolation("VfUnescapeEl", "Avoid unescaped user controlled content in EL",
		"VfUnescapeEl.page", 5, 19, 5, 38))

	// PMD cannot parse dummy.cls, which is not Apex. The empty
	// dummy.trigger is anonymous Apex, which PMD 7.29.0 parses. The lists
	// of expected tokens come from apexfmt's grammar and are not compared.
	errorLogs := events.logEvents(engineapi.LogLevelError)
	if len(errorLogs) != 1 {
		t.Fatalf("error logs: %v", errorLogs)
	}
	path := testDataPath("samplePmdWorkspace", "dummy.cls")
	wantError := "PMD issued a processing error for file '" + path + "':\n" +
		"    ParseException: Parse exception: com.google.summit.SummitAST$ParseException: Failed to parse " + path + ":\n" +
		"    Syntax error at 1:5: missing ';' at 'is'\n" +
		"    Syntax error at 1:43: mismatched input '{' expecting {"
	if !strings.HasPrefix(errorLogs[0].Message, wantError) {
		t.Errorf("error log = %q\nwant prefix %q", errorLogs[0].Message, wantError)
	}
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}

	want := []float64{2, 2.3, 4.4, 4.7, 5, 6.86, 10.58, 14.3, 26.7, 39.1, 51.5, 63.9, 76.3, 88.7, 93.35, 98, 100}
	if got := events.runProgress(); !slices.Equal(got, want) {
		t.Errorf("progress = %v\nwant       %v", got, want)
	}
}

func TestRunRules_with_a_single_rule_returns_only_its_violations(t *testing.T) {
	got := run(t, NewEngine(DefaultConfig()), []string{"DebugsShouldUseLoggingLevel"}, newWorkspace(testDataPath("samplePmdWorkspace")))
	if len(got) != 1 {
		t.Errorf("got %s", formatViolations(got))
	}
	expectContainsViolation(t, got, sampleViolation("DebugsShouldUseLoggingLevel", "Calls to System.debug should specify a logging level.",
		"AvoidDebugStatements.cls", 4, 9, 4, 27))
}

func TestRunRules_with_selected_rules_that_are_not_violated_returns_zero_violations(t *testing.T) {
	got := run(t, NewEngine(DefaultConfig()), []string{"WhileLoopsMustUseBraces", "ExcessiveParameterList", "VfCsrf"}, newWorkspace(testDataPath("samplePmdWorkspace")))
	if len(got) != 0 {
		t.Errorf("got %s", formatViolations(got))
	}
}

// MissingEncoding runs on dummy.xml, an empty file, which is a processing
// error. The messages keep the quotes that upstream removes (upstream bug
// 1).
func TestRunRules_with_a_non_default_language_returns_the_violations_of_the_ported_rules(t *testing.T) {
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageJavaScript, LanguageXML, LanguageApex}
	engine := NewEngine(config)
	events := collectEvents(engine)
	got := run(t, engine, []string{"ConsistentReturn", "WhileLoopsMustUseBraces-javascript", "MissingEncoding", "OperationWithLimitsInLoop"},
		newWorkspace(testDataPath("samplePmdWorkspace")))
	if len(got) != 3 {
		t.Errorf("got %s", formatViolations(got))
	}
	expectContainsViolation(t, got, sampleViolation("OperationWithLimitsInLoop", "Avoid operations in loops that may hit governor limits",
		"OperationWithLimitsInLoop.cls", 4, 38, 4, 62))
	expectContainsViolation(t, got, sampleViolation("ConsistentReturn", "A function should not mix 'return' statements with and without a result.",
		"ConsistentReturn.js", 1, 1, 6, 2))
	expectContainsViolation(t, got, sampleViolation("WhileLoopsMustUseBraces-javascript", "Avoid using 'while' statements without curly braces",
		"WhileLoopsMustUseBraces.js", 2, 1, 3, 9))
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}
	xmlError := "PMD issued a processing error for file '" + testDataPath("samplePmdWorkspace", "dummy.xml") + "':\n" +
		"    ParseException: Parse exception: org.xml.sax.SAXParseException; lineNumber: 1; columnNumber: 1; Premature end of file."
	if errs := events.logEvents(engineapi.LogLevelError); !slices.ContainsFunc(errs, func(e engineapi.LogEvent) bool { return e.Message == xmlError }) {
		t.Errorf("errors = %v", errs)
	}
}

func TestRunRules_with_txt_files_associated_with_javascript_runs_the_javascript_rules_on_them(t *testing.T) {
	config := DefaultConfig()
	config.FileExtensions[LanguageJavaScript] = []string{".txt"}
	got := run(t, NewEngine(config), []string{"WhileLoopsMustUseBraces-javascript"},
		newWorkspace(testDataPath("samplePmdWorkspace", "sampleViolations")))
	if len(got) != 1 || got[0].RuleName != "WhileLoopsMustUseBraces-javascript" ||
		got[0].CodeLocations[0].File != testDataPath("samplePmdWorkspace", "sampleViolations", "WhileLoopsMustUseBraces.txt") {
		t.Errorf("got %s", formatViolations(got))
	}
}

func TestRunRules_with_custom_rules_that_report_violations_returns_them(t *testing.T) {
	config := DefaultConfig()
	config.JavaClasspathEntries = []string{customRulesPath("rulesets_apex_rules1.jar")}
	config.CustomRulesets = []string{"rulesets/apex/rules1.xml", customRulesPath("somecat3.xml")}
	got := run(t, NewEngine(config), []string{"fakerule1", "fakerule2", "fakerule7", "fakerule8"}, newWorkspace(testDataPath("samplePmdWorkspace")))
	// fakerule1 and fakerule7 have the expression of AvoidDebugStatements.
	if len(got) != 2 {
		t.Errorf("got %s", formatViolations(got))
	}
	for _, rule := range []string{"fakerule1", "fakerule7"} {
		expectContainsViolation(t, got, sampleViolation(rule, "Avoid debug statements since they impact on performance",
			"AvoidDebugStatements.cls", 4, 9, 4, 27))
	}
}

func TestRunRules_with_a_custom_rule_without_a_message_reports_a_processing_error(t *testing.T) {
	config := DefaultConfig()
	config.RuleLanguages = []string{LanguageJavaScript}
	config.CustomRulesets = []string{customRulesPath("subfolder", "somecat4.xml")}
	engine := NewEngine(config)
	events := collectEvents(engine)
	run(t, engine, []string{"fakerule10"}, newWorkspace(testDataPath("samplePmdWorkspace", "sampleViolations", "fakerule10.js")))
	errorLogs := events.logEvents(engineapi.LogLevelError)
	if len(errorLogs) != 1 || !strings.Contains(errorLogs[0].Message, "Message was null") {
		t.Errorf("error logs = %v", errorLogs)
	}
}

func TestRunRules_with_the_appexchange_rules_on_a_self_referencing_class_finishes(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	var appExchange []string
	for _, d := range describe(t, engine, nil) {
		if slices.Contains(d.Tags, "AppExchange") {
			appExchange = append(appExchange, d.Name)
		}
	}
	if len(appExchange) == 0 {
		t.Fatal("no AppExchange rules")
	}
	if got := run(t, engine, appExchange, newWorkspace(testDataPath("samplePmdWorkspaceFor_W-18808343"))); len(got) != 0 {
		t.Errorf("got %s", formatViolations(got))
	}
}

// PMD 7.29.0's FileCollector leaves out a file that is a symbolic link,
// and keeps a file in a folder that is one, as sf 5.17.0 does.
func TestRunRules_leaves_out_files_that_are_symbolic_links(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	ws := filepath.Join(dir, "ws")
	for _, d := range []string{real, ws} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	source := []byte("public class B {\n  void m() { try { } catch (Exception e) { } }\n}\n")
	for _, f := range []string{filepath.Join(real, "B.cls"), filepath.Join(ws, "C.cls")} {
		if err := os.WriteFile(f, source, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(real, "B.cls"), filepath.Join(ws, "A.cls")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(real, filepath.Join(ws, "linkdir")); err != nil {
		t.Skip(err)
	}
	got := run(t, NewEngine(DefaultConfig()), []string{"EmptyCatchBlock"}, newWorkspace(ws))
	var files []string
	for _, v := range got {
		files = append(files, strings.TrimPrefix(v.CodeLocations[0].File, ws+string(os.PathSeparator)))
	}
	slices.Sort(files)
	if !slices.Equal(files, []string{"C.cls", filepath.Join("linkdir", "B.cls")}) {
		t.Errorf("violations in %v", files)
	}
}
