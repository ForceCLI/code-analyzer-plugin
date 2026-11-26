package retirejs

import (
	"context"
	"reflect"
	"regexp"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type stubExecutor struct{ t *testing.T }

func (s stubExecutor) Execute(context.Context, []string, string) ([]Finding, error) {
	return findingsFromJSON(s.t, testDataPath(s.t, "sampleRetireJsExecutorFindings.json")), nil
}

type spyExecutor struct {
	calls [][]string
}

func (s *spyExecutor) Execute(_ context.Context, targetFiles []string, _ string) ([]Finding, error) {
	s.calls = append(s.calls, targetFiles)
	return []Finding{}, nil
}

var (
	expectedLocation1 = []engineapi.CodeLocation{{File: "/temp/some-folder/jquery-3.1.0.js", StartLine: 1, StartColumn: 1}}
	expectedLocation2 = []engineapi.CodeLocation{{File: "/temp/someZipFile.zip", StartLine: 1, StartColumn: 1}}

	expectedViolation1 = engineapi.Violation{
		RuleName:      "LibraryWithKnownMediumSeverityVulnerability",
		CodeLocations: expectedLocation1,
		Message: getMessage("LibraryContainsKnownVulnerability", "jquery v3.1.0") + " " + getMessage("UpgradeToLatestVersion") + "\n" +
			getMessage("VulnerabilityDetails", "{\n  \"summary\": \"jQuery before 3.4.0, as used in Drupal, Backdrop CMS, and other products, mishandles jQuery.extend(true, {}, ...) because of Object.prototype pollution\",\n  \"CVE\": [\n    \"CVE-2019-11358\"\n  ],\n  \"PR\": \"4333\",\n  \"githubID\": \"GHSA-6c3j-c64m-qhgq\"\n}"),
		ResourceURLs: []string{
			"https://blog.jquery.com/2019/04/10/jquery-3-4-0-released/",
			"https://github.com/jquery/jquery/commit/753d591aea698e57d6db58c9f722cd0808619b1b",
			"https://nvd.nist.gov/vuln/detail/CVE-2019-11358",
		},
	}
	expectedViolation2 = engineapi.Violation{
		RuleName:      "LibraryWithKnownMediumSeverityVulnerability",
		CodeLocations: expectedLocation1,
		Message: getMessage("LibraryContainsKnownVulnerability", "jquery v3.1.0") + " " + getMessage("UpgradeToLatestVersion") + "\n" +
			getMessage("VulnerabilityDetails", "{\n  \"summary\": \"passing HTML containing <option> elements from untrusted sources - even after sanitizing it - to one of jQuery's DOM manipulation methods (i.e. .html(), .append(), and others) may execute untrusted code.\",\n  \"CVE\": [\n    \"CVE-2020-11023\"\n  ],\n  \"issue\": \"4647\",\n  \"githubID\": \"GHSA-jpcq-cgw6-v4j6\"\n}"),
		ResourceURLs: []string{"https://blog.jquery.com/2020/04/10/jquery-3-5-0-released/"},
	}
	expectedViolation3 = engineapi.Violation{
		RuleName:      "LibraryWithKnownHighSeverityVulnerability",
		CodeLocations: expectedLocation1,
		Message: getMessage("LibraryContainsKnownVulnerability", "jquery v3.1.0") + " " + getMessage("UpgradeToLatestVersion") + "\n" +
			getMessage("VulnerabilityDetails", "{\n  \"summary\": \"Regex in its jQuery.htmlPrefilter sometimes may introduce XSS\",\n  \"CVE\": [\n    \"CVE-2020-11022\"\n  ],\n  \"issue\": \"4642\",\n  \"githubID\": \"GHSA-gxr4-xjj5-5px2\"\n}"),
		ResourceURLs: []string{"https://blog.jquery.com/2020/04/10/jquery-3-5-0-released/"},
	}
	expectedViolation4 = engineapi.Violation{
		RuleName:      "LibraryWithKnownLowSeverityVulnerability",
		CodeLocations: expectedLocation2,
		Message: getMessage("VulnerableLibraryFoundInZipArchive", "sessvars v1.0.0", "innerFolder/sessvars-1.0.0.min.js") + " " + getMessage("UpgradeToLatestVersion") + "\n" +
			getMessage("VulnerabilityDetails", "{\n  \"summary\": \"Unsanitized data passed to eval()\",\n  \"CVE\": [\n    \"CWE-79\"\n  ]\n}"),
		ResourceURLs: []string{"http://www.thomasfrank.se/sessionvars.html"},
	}
)

func dummyWorkspace(t *testing.T) *engineapi.Workspace {
	return workspace("dummy", []string{testDataPath(t, "scenarios", "1_hasJsLibraryWithVulnerability")}, nil)
}

func newStubEngine(t *testing.T) (*Engine, []string) {
	engine := NewEngine(stubExecutor{t})
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, dummyWorkspace(t)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range descriptions {
		names = append(names, d.Name)
	}
	return engine, names
}

func runRules(t *testing.T, engine *Engine, ruleNames []string, ws *engineapi.Workspace) []engineapi.Violation {
	t.Helper()
	results, err := engine.RunRules(context.Background(), ruleNames, runOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	return results.Violations
}

func TestEngineName(t *testing.T) {
	engine, _ := newStubEngine(t)
	if engine.Name() != "retire-js" {
		t.Errorf("Name() = %q", engine.Name())
	}
}

func TestEngineVersionResemblesSemanticVersion(t *testing.T) {
	engine, _ := newStubEngine(t)
	version, err := engine.EngineVersion(context.Background())
	if err != nil || !regexp.MustCompile(`\d+\.\d+\.\d+.*`).MatchString(version) {
		t.Errorf("EngineVersion() = %q, %v", version, err)
	}
}

func TestDescribeRules(t *testing.T) {
	engine, _ := newStubEngine(t)
	got, err := engine.DescribeRules(context.Background(), describeOptions(t, dummyWorkspace(t)))
	if err != nil {
		t.Fatal(err)
	}
	tags := []string{"Recommended", "Security", "JavaScript"}
	urls := []string{"https://retirejs.github.io/retire.js/"}
	expected := []engineapi.RuleDescription{
		{Name: "LibraryWithKnownCriticalSeverityVulnerability", SeverityLevel: engineapi.SeverityCritical, Tags: tags, Description: getMessage("RetireJsRuleDescription", "critical"), ResourceURLs: urls},
		{Name: "LibraryWithKnownHighSeverityVulnerability", SeverityLevel: engineapi.SeverityHigh, Tags: tags, Description: getMessage("RetireJsRuleDescription", "high"), ResourceURLs: urls},
		{Name: "LibraryWithKnownMediumSeverityVulnerability", SeverityLevel: engineapi.SeverityModerate, Tags: tags, Description: getMessage("RetireJsRuleDescription", "medium"), ResourceURLs: urls},
		{Name: "LibraryWithKnownLowSeverityVulnerability", SeverityLevel: engineapi.SeverityLow, Tags: tags, Description: getMessage("RetireJsRuleDescription", "low"), ResourceURLs: urls},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("DescribeRules() = %#v", got)
	}
}

func TestRunRulesCallsTheExecutorWithTheRelevantFiles(t *testing.T) {
	_, allRuleNames := newStubEngine(t)
	spy := &spyExecutor{}
	engine := NewEngine(spy)
	// Upstream uses its build-tools folder, where only an .mjs file is
	// relevant; here a .txt file without a -meta.xml file is not relevant.
	ws := workspace("id", []string{testDataPath(t, "extra", "dojoReplace.txt"), testDataPath(t, "scenarios", "1_hasJsLibraryWithVulnerability", "SomeGenericFile.js")}, nil)
	results, err := engine.RunRules(context.Background(), allRuleNames, runOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	expected := [][]string{{testDataPath(t, "scenarios", "1_hasJsLibraryWithVulnerability", "SomeGenericFile.js")}}
	if !reflect.DeepEqual(spy.calls, expected) {
		t.Errorf("executor calls = %v", spy.calls)
	}
	if len(results.Violations) != 0 || results.Violations == nil {
		t.Errorf("violations = %#v", results.Violations)
	}
}

func TestRunRulesWithAllRules(t *testing.T) {
	engine, allRuleNames := newStubEngine(t)
	got := runRules(t, engine, allRuleNames, dummyWorkspace(t))
	expected := []engineapi.Violation{expectedViolation1, expectedViolation2, expectedViolation3, expectedViolation4}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("violations = %#v", got)
	}
}

func TestRunRulesWithSomeRules(t *testing.T) {
	engine, _ := newStubEngine(t)
	cases := []struct {
		rules    []string
		expected []engineapi.Violation
	}{
		{[]string{"LibraryWithKnownHighSeverityVulnerability", "LibraryWithKnownLowSeverityVulnerability"}, []engineapi.Violation{expectedViolation3, expectedViolation4}},
		{[]string{"LibraryWithKnownMediumSeverityVulnerability", "LibraryWithKnownCriticalSeverityVulnerability"}, []engineapi.Violation{expectedViolation1, expectedViolation2}},
		{[]string{"LibraryWithKnownCriticalSeverityVulnerability"}, []engineapi.Violation{}},
	}
	for _, tc := range cases {
		if got := runRules(t, engine, tc.rules, dummyWorkspace(t)); !reflect.DeepEqual(got, tc.expected) {
			t.Errorf("%v: violations = %#v", tc.rules, got)
		}
	}
}

func TestFilesUnderFoldersToSkipAreNotScanned(t *testing.T) {
	_, allRuleNames := newStubEngine(t)
	spy := &spyExecutor{}
	ws := workspace("id", []string{testDataPath(t)}, []string{testDataPath(t, "scenarios", "8_hasVulnerabilitiesUnderFoldersToSkip")})
	runRules(t, NewEngine(spy), allRuleNames, ws)
	if !reflect.DeepEqual(spy.calls, [][]string{{}}) {
		t.Errorf("executor calls = %v", spy.calls)
	}
}

func TestNonRelevantTextFilesAreNotScanned(t *testing.T) {
	_, allRuleNames := newStubEngine(t)
	spy := &spyExecutor{}
	ws := workspace("id", []string{testDataPath(t, "scenarios", "9_hasVulnerabilityInNonTargetedTextFile")}, nil)
	runRules(t, NewEngine(spy), allRuleNames, ws)
	if !reflect.DeepEqual(spy.calls, [][]string{{}}) {
		t.Errorf("executor calls = %v", spy.calls)
	}
}

func TestDescribeRulesWithoutRelevantFilesReturnsNoRules(t *testing.T) {
	engine, _ := newStubEngine(t)
	ws := workspace("id", []string{testDataPath(t)}, []string{testDataPath(t, "scenarios", "9_hasVulnerabilityInNonTargetedTextFile")})
	got, err := engine.DescribeRules(context.Background(), describeOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("DescribeRules() = %v", got)
	}
}
