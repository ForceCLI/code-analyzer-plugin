package cpd

// Tests transcribed from test/cpd-engine.test.ts of
// code-analyzer-pmd-engine 0.46.0.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// packageFolder is the folder of the package, where go test starts.
var packageFolder, _ = os.Getwd()

func testDataPath(parts ...string) string {
	return filepath.Join(append([]string{packageFolder, "testdata"}, parts...)...)
}

func sampleFile(name ...string) string {
	return testDataPath(append([]string{"sampleCpdWorkspace"}, name...)...)
}

func newWorkspace(files ...string) *engineapi.Workspace {
	return engineapi.NewWorkspace("id", files, nil, nil)
}

func describeRules(t *testing.T, engine *Engine, workspace *engineapi.Workspace) []engineapi.RuleDescription {
	t.Helper()
	descriptions, err := engine.DescribeRules(context.Background(), engineapi.DescribeOptions{
		LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	return descriptions
}

func runRules(t *testing.T, engine *Engine, ruleNames []string, workspace *engineapi.Workspace) ([]engineapi.Violation, error) {
	t.Helper()
	results, err := engine.RunRules(context.Background(), ruleNames, engineapi.RunOptions{
		LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace})
	return results.Violations, err
}

func mustRunRules(t *testing.T, engine *Engine, ruleNames []string, workspace *engineapi.Workspace) []engineapi.Violation {
	t.Helper()
	violations, err := runRules(t, engine, ruleNames, workspace)
	if err != nil {
		t.Fatal(err)
	}
	return violations
}

type goldRule struct {
	Name          string   `json:"name"`
	SeverityLevel int      `json:"severityLevel"`
	Tags          []string `json:"tags"`
	Description   string   `json:"description"`
	ResourceURLs  []string `json:"resourceUrls"`
}

// expectRulesToMatchGoldFile compares the rules, written as
// JSON.stringify(rules, undefined, 2) writes them, with a goldfile.
func expectRulesToMatchGoldFile(t *testing.T, descriptions []engineapi.RuleDescription, goldFile string) {
	t.Helper()
	gold := make([]goldRule, len(descriptions))
	for i, d := range descriptions {
		gold[i] = goldRule{Name: d.Name, SeverityLevel: int(d.SeverityLevel), Tags: d.Tags,
			Description: d.Description, ResourceURLs: d.ResourceURLs}
	}
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(gold); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(testDataPath("cpdGoldfiles", goldFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSuffix(b.String(), "\n"); got != string(want) {
		t.Errorf("rules differ from %s:\n%s", goldFile, got)
	}
}

func configWith(change func(*Config)) Config {
	config := DefaultConfig()
	change(&config)
	return config
}

func progressRecorder(engine *Engine) *[]float64 {
	var percents []float64
	engine.OnEvent(func(event engineapi.Event) {
		switch e := event.(type) {
		case engineapi.DescribeRulesProgressEvent:
			percents = append(percents, e.PercentComplete)
		case engineapi.RunRulesProgressEvent:
			percents = append(percents, e.PercentComplete)
		}
	})
	return &percents
}

func TestCpdEngine_getName_returns_cpd(t *testing.T) {
	if name := NewEngine(DefaultConfig()).Name(); name != "cpd" {
		t.Errorf("name = %q", name)
	}
}

func TestCpdEngine_describeRules_with_defaults_and_no_workspace_returns_the_rules_of_all_languages(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	progress := progressRecorder(engine)
	expectRulesToMatchGoldFile(t, describeRules(t, engine, nil), "rules_allDefaultLanguages.goldfile.json")
	if !reflect.DeepEqual(*progress, []float64{33, 100}) {
		t.Errorf("progress = %v", *progress)
	}
}

func TestCpdEngine_describeRules_with_a_workspace_of_apex_code_returns_the_apex_rule(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	workspace := engineapi.NewWorkspace("id", []string{testDataPath()},
		[]string{sampleFile("ApexClass1_ItselfContainsDuplicateBlocksOfMoreThan100Tokens.cls")}, nil)
	expectRulesToMatchGoldFile(t, describeRules(t, engine, workspace), "rules_apexOnly.goldfile.json")
}

func TestCpdEngine_describeRules_with_txt_associated_to_apex_returns_the_apex_rule(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) { c.FileExtensions[LanguageApex] = []string{".txt"} }))
	expectRulesToMatchGoldFile(t, describeRules(t, engine, newWorkspace(sampleFile("dummy.txt"))), "rules_apexOnly.goldfile.json")
}

func TestCpdEngine_describeRules_with_no_languages_returns_no_rules(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) { c.RuleLanguages = []string{} }))
	if descriptions := describeRules(t, engine, nil); len(descriptions) != 0 {
		t.Errorf("descriptions = %v", descriptions)
	}
}

func TestCpdEngine_describeRules_with_only_apex_and_no_workspace_returns_the_apex_rule(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) { c.RuleLanguages = []string{LanguageApex} }))
	expectRulesToMatchGoldFile(t, describeRules(t, engine, nil), "rules_apexOnly.goldfile.json")
}

func TestCpdEngine_describeRules_returns_only_the_selected_languages_with_files(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) {
		c.RuleLanguages = []string{LanguageApex, LanguageHTML, LanguageXML}
	}))
	workspace := newWorkspace(sampleFile("ApexClass1_ItselfContainsDuplicateBlocksOfMoreThan100Tokens.cls"),
		sampleFile("someReplicatedFileWithOver100Tokens.html"))
	expectRulesToMatchGoldFile(t, describeRules(t, engine, workspace), "rules_apexAndHtmlOnly.goldfile.json")
}

func TestCpdEngine_runRules_with_no_rules_returns_no_violations(t *testing.T) {
	violations := mustRunRules(t, NewEngine(DefaultConfig()), []string{}, newWorkspace(packageFolder))
	if len(violations) != 0 {
		t.Errorf("violations = %v", violations)
	}
}

func TestCpdEngine_runRules_with_a_rule_of_an_unknown_language_errors(t *testing.T) {
	_, err := runRules(t, NewEngine(DefaultConfig()), []string{"DetectCopyPasteForOops"}, newWorkspace(packageFolder))
	want := `Unexpected error: The rule 'DetectCopyPasteForOops' does not map to a supported CPD language: ["apex","html","javascript","typescript","visualforce","xml"]`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
}

func TestCpdEngine_runRules_with_rules_not_relevant_to_the_workspace_returns_no_violations(t *testing.T) {
	workspace := newWorkspace(sampleFile("ApexClass1_ItselfContainsDuplicateBlocksOfMoreThan100Tokens.cls"))
	if violations := mustRunRules(t, NewEngine(DefaultConfig()), []string{"DetectCopyPasteForHtml"}, workspace); len(violations) != 0 {
		t.Errorf("violations = %v", violations)
	}
}

func TestCpdEngine_runRules_with_duplicates_smaller_than_the_minimum_returns_no_violations(t *testing.T) {
	workspace := newWorkspace(sampleFile("sampleJavascript1_ItselfContainsDuplicateBlocksButWithVeryFewTokens.js"),
		sampleFile("sampleJavascript2_ContainsNearlyAllTheSameTokensAsSampleJavascript1.js"))
	if violations := mustRunRules(t, NewEngine(DefaultConfig()), []string{"DetectCopyPasteForJavascript"}, workspace); len(violations) != 0 {
		t.Errorf("violations = %v", violations)
	}
}

func location(file string, startLine, startColumn, endLine, endColumn int) engineapi.CodeLocation {
	return engineapi.CodeLocation{File: file, StartLine: startLine, StartColumn: startColumn,
		EndLine: engineapi.Int(endLine), EndColumn: engineapi.Int(endColumn)}
}

func expectViolations(t *testing.T, got, want []engineapi.Violation) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		wantJSON, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("violations differ\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func TestCpdEngine_runRules_with_defaults_returns_the_duplicate_blocks(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	progress := progressRecorder(engine)
	violations := mustRunRules(t, engine, []string{"DetectCopyPasteForApex", "DetectCopyPasteForHtml", "DetectCopyPasteForJavascript"},
		newWorkspace(testDataPath("sampleCpdWorkspace")))

	// Upstream checks that the three violations are present; the port
	// also checks their order, which is upstream's: the languages in the
	// order of the wrapper's HashMap, then the matches in CPD's order.
	cls1 := sampleFile("ApexClass1_ItselfContainsDuplicateBlocksOfMoreThan100Tokens.cls")
	cls2 := sampleFile("ApexClass2_ContainsMoreThan100SameTokensAsApexClass1.cls")
	expectViolations(t, violations, []engineapi.Violation{
		{
			RuleName: "DetectCopyPasteForHtml",
			Message:  "Duplicate code detected for language 'html'. Found 2 code locations containing the same block of code consisting of 164 tokens across 44 lines.",
			CodeLocations: []engineapi.CodeLocation{
				location(sampleFile("someReplicatedFileWithOver100Tokens.html"), 1, 1, 44, 8),
				location(sampleFile("subFolder", "someReplicatedFileWithOver100Tokens.html"), 1, 1, 44, 8),
			},
		},
		{
			RuleName: "DetectCopyPasteForApex",
			Message:  "Duplicate code detected for language 'apex'. Found 2 code locations containing the same block of code consisting of 113 tokens across 27 lines.",
			CodeLocations: []engineapi.CodeLocation{
				location(cls1, 2, 34, 28, 6),
				location(cls2, 2, 24, 29, 4),
			},
		},
		{
			RuleName: "DetectCopyPasteForApex",
			Message:  "Duplicate code detected for language 'apex'. Found 3 code locations containing the same block of code consisting of 104 tokens across 24 lines.",
			CodeLocations: []engineapi.CodeLocation{
				location(cls1, 5, 5, 28, 6),
				location(cls1, 31, 9, 54, 10),
				location(cls2, 6, 3, 29, 4),
			},
		},
	})

	want := []float64{2, 5, 9.65, 14.3, 17.4, 20.5, 26.7, 32.9, 39.1, 42.2, 45.3, 51.5, 57.7, 63.9, 67, 70.1, 76.3,
		82.5, 88.7, 93.35, 98, 100}
	if !reflect.DeepEqual(*progress, want) {
		t.Errorf("progress = %v\nwant       %v", *progress, want)
	}
}

func TestCpdEngine_runRules_with_a_small_minimum_returns_the_smaller_duplicate_blocks(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) { c.MinimumTokens[LanguageJavaScript] = 10 }))
	violations := mustRunRules(t, engine, []string{"DetectCopyPasteForJavascript"}, newWorkspace(testDataPath("sampleCpdWorkspace")))
	js1 := sampleFile("sampleJavascript1_ItselfContainsDuplicateBlocksButWithVeryFewTokens.js")
	js2 := sampleFile("sampleJavascript2_ContainsNearlyAllTheSameTokensAsSampleJavascript1.js")
	expectViolations(t, violations, []engineapi.Violation{
		{
			RuleName: "DetectCopyPasteForJavascript",
			Message:  "Duplicate code detected for language 'javascript'. Found 2 code locations containing the same block of code consisting of 36 tokens across 10 lines.",
			CodeLocations: []engineapi.CodeLocation{
				location(js1, 1, 14, 10, 2),
				location(js2, 1, 14, 10, 2),
			},
		},
		{
			RuleName: "DetectCopyPasteForJavascript",
			Message:  "Duplicate code detected for language 'javascript'. Found 4 code locations containing the same block of code consisting of 13 tokens across 4 lines.",
			CodeLocations: []engineapi.CodeLocation{
				location(js1, 1, 15, 4, 2),
				location(js1, 6, 10, 9, 4),
				location(js2, 1, 15, 4, 2),
				location(js2, 6, 10, 9, 4),
			},
		},
	})
}

func TestCpdEngine_runRules_skipping_duplicate_files_leaves_out_files_of_the_same_name_and_size(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) { c.SkipDuplicateFiles = true }))
	violations := mustRunRules(t, engine, []string{"DetectCopyPasteForHtml"}, newWorkspace(testDataPath("sampleCpdWorkspace")))
	if len(violations) != 0 {
		t.Errorf("violations = %v", violations)
	}
}

func TestCpdEngine_runRules_with_txt_associated_to_apex_reads_the_txt_file(t *testing.T) {
	engine := NewEngine(configWith(func(c *Config) { c.FileExtensions[LanguageApex] = []string{".txt"} }))
	violations := mustRunRules(t, engine, []string{"DetectCopyPasteForApex"}, newWorkspace(testDataPath("sampleCpdWorkspace")))
	if len(violations) != 1 || violations[0].RuleName != "DetectCopyPasteForApex" || violations[0].CodeLocations[0].File != sampleFile("dummy.txt") {
		t.Errorf("violations = %+v", violations)
	}
}

func TestCpdEngine_getEngineVersion_returns_a_semantic_version(t *testing.T) {
	version, err := NewEngine(DefaultConfig()).EngineVersion(context.Background())
	if err != nil || version != EngineVersion {
		t.Errorf("version = %q, %v", version, err)
	}
}

func TestCpdEngine_runRules_with_an_html_file_that_pmd_cannot_locate_reports_the_other_languages(t *testing.T) {
	// Upstream's run fails for every language when the workspace has an
	// HTML file for which PMD's LineNumbers computes a region outside the
	// text, as for text after a comment ended by "--!>" (PORT_NOTES.md,
	// "Upstream bugs not reproduced", bug 2).
	dir := t.TempDir()
	for name, from := range map[string]string{
		"a.cls": sampleFile("ApexClass1_ItselfContainsDuplicateBlocksOfMoreThan100Tokens.cls"),
		"b.cls": sampleFile("ApexClass2_ContainsMoreThan100SameTokensAsApexClass1.cls"),
	} {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "bang.html"), []byte("<p>a</p><!-- x --!>text"), 0o644); err != nil {
		t.Fatal(err)
	}
	violations := mustRunRules(t, NewEngine(DefaultConfig()), []string{"DetectCopyPasteForApex", "DetectCopyPasteForHtml"}, newWorkspace(dir))
	if len(violations) != 2 {
		t.Errorf("violations = %+v", violations)
	}
}

// The Visualforce rule runs like the others: two pages that share a block
// give a violation, and nothing is logged as a warning.
func TestCpdEngine_runRules_runs_the_visualforce_rule(t *testing.T) {
	dir := t.TempDir()
	page := "<apex:page controller=\"C\">\n<apex:form><apex:outputText value=\"{!a.b}\"/></apex:form>\n</apex:page>\n"
	for _, name := range []string{"a.page", "b.component"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	engine := NewEngine(configWith(func(c *Config) { c.MinimumTokens[LanguageVisualforce] = 10 }))
	var warnings []string
	engine.OnEvent(func(event engineapi.Event) {
		if e, ok := event.(engineapi.LogEvent); ok && e.LogLevel == engineapi.LogLevelWarn {
			warnings = append(warnings, e.Message)
		}
	})
	violations := mustRunRules(t, engine, []string{"DetectCopyPasteForApex", "DetectCopyPasteForVisualforce"}, newWorkspace(dir))
	if len(violations) != 1 || len(warnings) != 0 {
		t.Fatalf("violations = %v, warnings = %q", violations, warnings)
	}
	want := "Duplicate code detected for language 'visualforce'. Found 2 code locations containing the same block of code consisting of 29 tokens across 3 lines."
	if v := violations[0]; v.RuleName != "DetectCopyPasteForVisualforce" || v.Message != want || len(v.CodeLocations) != 2 {
		t.Errorf("violation = %+v", v)
	}
}
