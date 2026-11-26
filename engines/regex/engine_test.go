package regex

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func sampleCustomRules() map[string]*Rule {
	return map[string]*Rule{
		"NoTodos": {
			Regex:            "/TODO:/gi",
			Description:      "Detects TODO comments in code base.",
			FileExtensions:   []string{".js", ".cls"},
			ViolationMessage: "sample violation message",
			Severity:         DefaultSeverityLevel,
			Tags:             []string{"Recommended"},
		},
		"NoHellos": {
			Regex:            "/hello/gi",
			Description:      "Detects hellos in project.",
			ViolationMessage: "sample violation message",
			Severity:         DefaultSeverityLevel,
			Tags:             []string{"Recommended", "Dummy"},
		},
		"NoTalkingAboutFightClub": {
			Regex:            "/fight club/gi",
			Description:      "The first rule of Fight Club is do not talk about Fight Club",
			FileExtensions:   []string{".abc-def.xyz", ".lf.cls", ".crlf.cls"},
			ViolationMessage: "The second rule of Fight Club is DO NOT. TALK. ABOUT FIGHT CLUB.",
			Severity:         DefaultSeverityLevel,
			Tags:             []string{"PopCulture"},
		},
	}
}

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	rules, err := CreateBaseRules(sampleDate)
	if err != nil {
		t.Fatal(err)
	}
	custom := sampleCustomRules()
	for _, name := range []string{"NoTodos", "NoHellos", "NoTalkingAboutFightClub"} {
		rules.Set(name, custom[name])
	}
	return NewEngine(rules, RuleResourceURLs)
}

var (
	expectedNoTrailingWhitespace = engineapi.RuleDescription{
		Name: "NoTrailingWhitespace", SeverityLevel: engineapi.SeverityInfo,
		Tags: []string{"Recommended", "CodeStyle", "Apex"}, Description: getMessage("TrailingWhitespaceRuleDescription"), ResourceURLs: []string{},
	}
	expectedNoMixedIndentation = engineapi.RuleDescription{
		Name: "NoMixedIndentation", SeverityLevel: engineapi.SeverityModerate,
		Tags: []string{"Recommended", "CodeStyle", "Apex"}, Description: getMessage("MixedIndentationRuleDescription"), ResourceURLs: []string{},
	}
	expectedNoTodos = engineapi.RuleDescription{
		Name: "NoTodos", SeverityLevel: DefaultSeverityLevel,
		Tags: []string{"Recommended"}, Description: "Detects TODO comments in code base.", ResourceURLs: []string{},
	}
	expectedNoHellos = engineapi.RuleDescription{
		Name: "NoHellos", SeverityLevel: DefaultSeverityLevel,
		Tags: []string{"Recommended", "Dummy"}, Description: "Detects hellos in project.", ResourceURLs: []string{},
	}
	expectedNoTalkingAboutFightClub = engineapi.RuleDescription{
		Name: "NoTalkingAboutFightClub", SeverityLevel: DefaultSeverityLevel,
		Tags: []string{"PopCulture"}, Description: "The first rule of Fight Club is do not talk about Fight Club", ResourceURLs: []string{},
	}
	expectedAvoidTermsWithImplicitBias = engineapi.RuleDescription{
		Name: "AvoidTermsWithImplicitBias", SeverityLevel: engineapi.SeverityInfo,
		Tags: []string{"Recommended", "BestPractices"}, Description: getMessage("AvoidTermsWithImplicitBiasRuleDescription"),
		ResourceURLs: []string{"https://www.salesforce.com/news/stories/salesforce-updates-technical-language-in-ongoing-effort-to-address-implicit-bias/"},
	}
	expectedAvoidOldSalesforceApiVersions = engineapi.RuleDescription{
		Name: "AvoidOldSalesforceApiVersions", SeverityLevel: engineapi.SeverityHigh,
		Tags: []string{"Recommended", "Security", "XML"}, Description: getMessage("AvoidOldSalesforceApiVersionsRuleDescription"), ResourceURLs: []string{},
	}
	expectedAvoidGetHeapSizeInLoop = engineapi.RuleDescription{
		Name: "AvoidGetHeapSizeInLoop", SeverityLevel: engineapi.SeverityHigh,
		Tags: []string{"Recommended", "Performance", "Apex"}, Description: getMessage("AvoidGetHeapSizeInLoopRuleDescription"), ResourceURLs: []string{},
	}
	expectedMinVersionForAbstractVirtualClassesWithPrivateMethod = engineapi.RuleDescription{
		Name: "MinVersionForAbstractVirtualClassesWithPrivateMethod", SeverityLevel: engineapi.SeverityHigh,
		Tags: []string{"Recommended", "BestPractices", "Apex"}, Description: getMessage("MinVersionForAbstractVirtualClassesWithPrivateMethodRuleDescription"), ResourceURLs: []string{},
	}
)

func TestEngineName(t *testing.T) {
	if name := newTestEngine(t).Name(); name != "regex" {
		t.Errorf("Name() = %q", name)
	}
}

func expectDescriptions(t *testing.T, got, expected []engineapi.RuleDescription) {
	t.Helper()
	if !reflect.DeepEqual(got, expected) {
		names := []string{}
		for _, d := range got {
			names = append(names, d.Name)
		}
		t.Errorf("descriptions differ; got %v", names)
	}
}

func TestDescribeRulesWithoutWorkspaceReturnsAllRules(t *testing.T) {
	got, err := newTestEngine(t).DescribeRules(context.Background(), describeOptions(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	expectDescriptions(t, got, []engineapi.RuleDescription{
		expectedNoTrailingWhitespace, expectedNoMixedIndentation, expectedAvoidTermsWithImplicitBias,
		expectedAvoidOldSalesforceApiVersions, expectedAvoidGetHeapSizeInLoop,
		expectedMinVersionForAbstractVirtualClassesWithPrivateMethod, expectedNoTodos, expectedNoHellos,
		expectedNoTalkingAboutFightClub,
	})
}

func TestDescribeRulesWithNoApplicableFilesReturnsNoRules(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t)}, []string{testDataPath(t, "workspaceWithNoTextFiles")})
	got, err := newTestEngine(t).DescribeRules(context.Background(), describeOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	expectDescriptions(t, got, []engineapi.RuleDescription{})
}

func TestDescribeRulesReturnsOnlyApplicableRules(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t, "sampleWorkspace", "dummy3.js")}, nil)
	got, err := newTestEngine(t).DescribeRules(context.Background(), describeOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	expectDescriptions(t, got, []engineapi.RuleDescription{expectedAvoidTermsWithImplicitBias, expectedNoTodos, expectedNoHellos})
}

func TestDescribeRulesWithFilesApplicableToAllRules(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t, "sampleWorkspace")}, nil)
	got, err := newTestEngine(t).DescribeRules(context.Background(), describeOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	expectDescriptions(t, got, []engineapi.RuleDescription{
		expectedNoTrailingWhitespace, expectedNoMixedIndentation, expectedAvoidTermsWithImplicitBias,
		expectedAvoidOldSalesforceApiVersions, expectedAvoidGetHeapSizeInLoop,
		expectedMinVersionForAbstractVirtualClassesWithPrivateMethod, expectedNoTodos, expectedNoHellos,
	})
}

func runRules(t *testing.T, engine *Engine, ruleNames []string, ws *engineapi.Workspace) []engineapi.Violation {
	t.Helper()
	results, err := engine.RunRules(context.Background(), ruleNames, runOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	return results.Violations
}

func TestRunRulesOnFolderWithoutApexFiles(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t, "apexClassWhitespace", "1_notApexClassWithWhitespace")}, nil)
	if v := runRules(t, newTestEngine(t), []string{"NoTrailingWhitespace"}, ws); len(v) != 0 {
		t.Errorf("violations: %s", describeViolations(v))
	}
}

func TestRunRulesOnApexClasses(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t)}, []string{testDataPath(t, "apexClassWhitespace")})
	got := runRules(t, newTestEngine(t), []string{"NoTrailingWhitespace", "NoTodos", "AvoidOldSalesforceApiVersions"}, ws)
	ws1 := getMessage("TrailingWhitespaceRuleMessage")
	api := getMessage("AvoidOldSalesforceApiVersionsRuleMessage", 52)
	expectContainsEach(t, got, []engineapi.Violation{
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "2_apexClasses", "myClass.cls"), 6, 2, 6, 4)),
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "2_apexClasses", "myClass.cls"), 6, 2, 6, 4)),
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "2_apexClasses", "myClass.cls"), 1, 21, 1, 23)),
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "2_apexClasses", "myOuterClass.cls"), 7, 2, 7, 4)),
		violation("AvoidOldSalesforceApiVersions", api, location(testDataPath(t, "apexClassWhitespace", "2_apexClasses", "myClass.cls-meta.xml"), 4, 17, 4, 21)),
		violation("AvoidOldSalesforceApiVersions", api, location(testDataPath(t, "apexClassWhitespace", "3_apexClassWithoutWhitespace", "myOuterClass.cls-meta.xml"), 3, 17, 3, 21)),
		violation("AvoidOldSalesforceApiVersions", api, location(testDataPath(t, "apexClassWhitespace", "lwc_component.js-meta.xml"), 3, 17, 3, 21)),
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "EmptyLinesAtEof.cls"), 7, 1, 8, 1)),
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "MultipleEmptyLines.cls"), 6, 1, 7, 1)),
		violation("NoTrailingWhitespace", ws1, location(testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "EmptyLinesWithWhitespace.cls"), 6, 1, 7, 1)),
	})
}

func TestNoTrailingWhitespaceFlagsMultipleConsecutiveEmptyLines(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines")}, nil)
	got := runRules(t, newTestEngine(t), []string{"NoTrailingWhitespace"}, ws)
	message := getMessage("TrailingWhitespaceRuleMessage")
	expectContainsEach(t, got, []engineapi.Violation{
		violation("NoTrailingWhitespace", message, location(testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "MultipleEmptyLines.cls"), 6, 1, 7, 1)),
		violation("NoTrailingWhitespace", message, location(testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "EmptyLinesAtEof.cls"), 7, 1, 8, 1)),
		violation("NoTrailingWhitespace", message, location(testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "EmptyLinesWithWhitespace.cls"), 6, 1, 7, 1)),
	})
}

func TestNoTrailingWhitespaceDoesNotFlagSingleEmptyLines(t *testing.T) {
	ws := workspace("id", []string{testDataPath(t, "apexClassWhitespace", "5_singleEmptyLinesValid")}, nil)
	if v := runRules(t, newTestEngine(t), []string{"NoTrailingWhitespace"}, ws); len(v) != 0 {
		t.Errorf("violations: %s", describeViolations(v))
	}
}

func TestNoTrailingWhitespaceFlagsEmptyLinesWithOnlyWhitespace(t *testing.T) {
	file := testDataPath(t, "apexClassWhitespace", "4_multipleEmptyLines", "EmptyLinesWithWhitespace.cls")
	got := runRules(t, newTestEngine(t), []string{"NoTrailingWhitespace"}, workspace("id", []string{file}, nil))
	expectContainsEach(t, got, []engineapi.Violation{
		violation("NoTrailingWhitespace", getMessage("TrailingWhitespaceRuleMessage"), location(file, 6, 1, 7, 1)),
	})
}

func TestAvoidGetHeapSizeInLoop(t *testing.T) {
	file := testDataPath(t, "apexClassGetLimitsInLoop", "testClass.cls")
	got := runRules(t, newTestEngine(t), []string{"AvoidGetHeapSizeInLoop"}, workspace("id", []string{testDataPath(t, "apexClassGetLimitsInLoop")}, nil))
	message := getMessage("AvoidGetHeapSizeInLoopRuleMessage")
	expectContainsEach(t, got, []engineapi.Violation{
		violation("AvoidGetHeapSizeInLoop", message, location(file, 5, 13, 5, 33)),
		violation("AvoidGetHeapSizeInLoop", message, location(file, 9, 13, 9, 33)),
		violation("AvoidGetHeapSizeInLoop", message, location(file, 17, 25, 17, 45)),
		violation("AvoidGetHeapSizeInLoop", message, location(file, 23, 23, 23, 43)),
		violation("AvoidGetHeapSizeInLoop", message, location(file, 31, 26, 31, 46)),
		violation("AvoidGetHeapSizeInLoop", message, location(file, 36, 27, 36, 47)),
	})
}

func TestMinVersionForAbstractVirtualClassesWithPrivateMethod(t *testing.T) {
	dir := func(file string) string { return testDataPath(t, "apexClassWithPrivateMethod", file) }
	got := runRules(t, newTestEngine(t), []string{"MinVersionForAbstractVirtualClassesWithPrivateMethod"},
		workspace("id", []string{testDataPath(t, "apexClassWithPrivateMethod")}, nil))
	message := getMessage("MinVersionForAbstractVirtualClassesWithPrivateMethodRuleMessage")
	rule := "MinVersionForAbstractVirtualClassesWithPrivateMethod"
	expectContainsEach(t, got, []engineapi.Violation{
		violation(rule, message, location(dir("testAbstractClassWithPrivateMethod.cls"), 8, 5, 8, 36)),
		violation(rule, message, location(dir("testVirtualClassWithPrivateMethod.cls"), 2, 5, 2, 36)),
		violation(rule, message, location(dir("testAbstractClassWithPrivateMethod2.cls"), 6, 5, 6, 44)),
		violation(rule, message, location(dir("testVirtualClassWithPrivateMethod2.cls"), 6, 5, 6, 56)),
	})
}

func TestAvoidTermsWithImplicitBias(t *testing.T) {
	file := func(name string) string { return testDataPath(t, "inclusivityRuleWorkspace", name) }
	got := runRules(t, newTestEngine(t), []string{"AvoidTermsWithImplicitBias"},
		workspace("id", []string{testDataPath(t, "inclusivityRuleWorkspace")}, nil))
	terms, _ := engineapi.MarshalJSONNoEscape(TermsWithImplicitBias)
	message := getMessage("AvoidTermsWithImplicitBiasRuleMessage", string(terms))
	rule := "AvoidTermsWithImplicitBias"
	expectContainsEach(t, got, []engineapi.Violation{
		violation(rule, message, location(file("dummy1.cls"), 8, 4, 8, 13)),
		violation(rule, message, location(file("dummy1.cls"), 8, 15, 8, 26)),
		violation(rule, message, location(file("dummy1.cls"), 6, 6, 6, 11)),
		violation(rule, message, location(file("dummy2.ts"), 2, 17, 2, 28)),
		violation(rule, message, location(file("dummy2.ts"), 4, 7, 4, 21)),
		violation(rule, message, location(file("dummy2.ts"), 5, 13, 5, 27)),
		violation(rule, message, location(file("dummy2.ts"), 5, 32, 5, 41)),
		violation(rule, message, location(file("dummy2.ts"), 5, 43, 5, 52)),
		violation(rule, message, location(file("dummy3.js"), 1, 17, 1, 25)),
		violation(rule, message, location(file("dummy3.js"), 3, 18, 3, 23)),
		violation(rule, message, location(file("dummy4.txt"), 1, 1, 1, 9)),
		violation(rule, message, location(file("dummy4.txt"), 5, 1, 5, 11)),
		violation(rule, message, location(file("dummy6.mjs"), 3, 18, 3, 23)),
		violation(rule, message, location(file("dummy7.trigger"), 1, 4, 1, 16)),
		violation(rule, message, location(file("dummy8.tsx"), 3, 7, 3, 21)),
		violation(rule, message, location(file("dummy9.jsx"), 3, 22, 3, 28)),
	})
}

func TestCustomRuleViolations(t *testing.T) {
	file := func(name string) string { return testDataPath(t, "sampleWorkspace", name) }
	got := runRules(t, newTestEngine(t), []string{"NoTodos", "NoHellos"}, workspace("id", []string{testDataPath(t, "sampleWorkspace")}, nil))
	expectContainsEach(t, got, []engineapi.Violation{
		violation("NoTodos", "sample violation message", location(file("dummy3.js"), 1, 3, 1, 8)),
		violation("NoTodos", "sample violation message", location(file("dummy3.js"), 3, 17, 3, 22)),
		violation("NoHellos", "sample violation message", location(file("dummy3.js"), 3, 29, 3, 34)),
		violation("NoHellos", "sample violation message", location(file("dummy4.txt"), 1, 1, 1, 6)),
	})
}

func TestCustomRuleWithMultiDotFileExtensions(t *testing.T) {
	got := runRules(t, newTestEngine(t), []string{"NoTalkingAboutFightClub"}, workspace("id", []string{testDataPath(t, "workspaceWithMultidotFiles")}, nil))
	expectContainsEach(t, got, []engineapi.Violation{
		violation("NoTalkingAboutFightClub", "The second rule of Fight Club is DO NOT. TALK. ABOUT FIGHT CLUB.",
			location(testDataPath(t, "workspaceWithMultidotFiles", "somefile.abc-def.xyz"), 1, 26, 1, 36)),
	})
}

func TestFilesWithEolsDifferentFromTheOperatingSystem(t *testing.T) {
	got := runRules(t, newTestEngine(t), []string{"NoTalkingAboutFightClub"}, workspace("id", []string{testDataPath(t, "workspaceWithOddNewlines")}, nil))
	message := "The second rule of Fight Club is DO NOT. TALK. ABOUT FIGHT CLUB."
	expectContainsEach(t, got, []engineapi.Violation{
		violation("NoTalkingAboutFightClub", message, location(testDataPath(t, "workspaceWithOddNewlines", "testClass.lf.cls"), 3, 87, 3, 97)),
		violation("NoTalkingAboutFightClub", message, location(testDataPath(t, "workspaceWithOddNewlines", "testClass.crlf.cls"), 3, 87, 3, 97)),
	})
}

func TestRunningRulesTogetherGivesTheViolationsOfRunningThemSeparately(t *testing.T) {
	engine := newTestEngine(t)
	ws := workspace("id", []string{testDataPath(t, "sampleWorkspace")}, nil)
	ruleNames := []string{"NoTrailingWhitespace", "AvoidTermsWithImplicitBias", "AvoidOldSalesforceApiVersions", "NoHellos", "NoTodos"}
	var individual []engineapi.Violation
	for _, rule := range ruleNames {
		individual = append(individual, runRules(t, engine, []string{rule}, ws)...)
	}
	expectContainsEach(t, runRules(t, engine, ruleNames, ws), individual)
}

func TestNoMixedIndentation(t *testing.T) {
	cases := []struct {
		file          string
		hasViolations bool
	}{
		{"mixedIndentation_TabThenSpaces.cls", true},
		{"mixedIndentation_SpacesThenTab.cls", true},
		{"validIndentation_OnlySpaces.cls", false},
		{"validIndentation_OnlyTabs.cls", false},
		{"validIndentation_NoFalseFlags.cls", false},
		{"mixedIndentation_EdgeCases.cls", true},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			got := runRules(t, newTestEngine(t), []string{"NoMixedIndentation"},
				workspace("id", []string{testDataPath(t, "apexClassMixedIndentation", tc.file)}, nil))
			if (len(got) > 0) != tc.hasViolations {
				t.Fatalf("violations: %s", describeViolations(got))
			}
			for _, v := range got {
				if v.RuleName != "NoMixedIndentation" || v.Message != getMessage("MixedIndentationRuleMessage") {
					t.Errorf("unexpected violation %#v", v)
				}
			}
		})
	}
}

func emailHeaderRule(regex, ignore string) *Rules {
	rules := NewRules()
	rules.Set("EmailHeaderInjection", &Rule{
		Regex:            regex,
		RegexIgnore:      ignore,
		Description:      "Detects user input in email headers",
		FileExtensions:   []string{".dwl"},
		ViolationMessage: "User input detected in email header",
		Severity:         engineapi.SeverityCritical,
		Tags:             []string{"Security"},
	})
	return rules
}

func countByFile(violations []engineapi.Violation, name string) int {
	n := 0
	for _, v := range violations {
		if strings.Contains(v.CodeLocations[0].File, name) {
			n++
		}
	}
	return n
}

func TestRegexIgnore(t *testing.T) {
	cases := []struct {
		name              string
		regex, ignore     string
		validatedIDHasAny bool
		unsanitizedHasAny bool
		checkUnsanitized  bool
	}{
		{"excludes matches of the negative pattern", `/(To|From|Subject|In-Reply-To|References):\s*\$\([^)]+\)/gi`, `/\$\(\s*validatedMessageId\s*\)/gi`, false, true, true},
		{"rule without regex_ignore", `/(To|From|Subject|In-Reply-To|References):\s*\$\([^)]+\)/gi`, "", true, true, true},
		{"multiple exclusion patterns", `/(To|From|Subject):\s*\$\([^)]+\)/gi`, `/\$\((validatedMessageId|sanitizeHeader|getSafeEmailHeader)\s*[^)]*\)/gi`, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := NewEngine(emailHeaderRule(tc.regex, tc.ignore), RuleResourceURLs)
			got := runRules(t, engine, []string{"EmailHeaderInjection"}, workspace("id", []string{testDataPath(t, "patternNotRegex")}, nil))
			if (countByFile(got, "emailHeaders_WithValidatedId.dwl") > 0) != tc.validatedIDHasAny {
				t.Errorf("violations in emailHeaders_WithValidatedId.dwl: %s", describeViolations(got))
			}
			if tc.checkUnsanitized && (countByFile(got, "emailHeaders_WithUnsanitizedPayload.dwl") > 0) != tc.unsanitizedHasAny {
				t.Errorf("violations in emailHeaders_WithUnsanitizedPayload.dwl: %s", describeViolations(got))
			}
		})
	}
}

func TestEngineVersionResemblesSemanticVersion(t *testing.T) {
	version, err := newTestEngine(t).EngineVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\d+\.\d+\.\d+.*`).MatchString(version) {
		t.Errorf("EngineVersion() = %q", version)
	}
}
