package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/output-format.test.ts.

var outputFormatFixedTime = time.Date(2024, 7, 3, 9, 14, 34, 567000000, time.Local)

func newAnalyzerForOutputTests(t *testing.T) *CodeAnalyzer {
	t.Helper()
	analyzer := NewCodeAnalyzer(ConfigWithDefaults())
	analyzer.SetClock(engineapi.FixedClock{Time: outputFormatFixedTime})
	t.Cleanup(func() { _ = analyzer.Close() })
	return analyzer
}

// createOutputTestResults builds the results and rule selection of the
// upstream beforeAll.
func createOutputTestResults(t *testing.T) (*RunResults, *RuleSelection) {
	t.Helper()
	ctx := context.Background()
	analyzer := newAnalyzerForOutputTests(t)
	plugin := newStubEnginePlugin()
	mustNoErr(t, analyzer.AddEnginePlugin(ctx, plugin))
	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{
			sampleViolationForStub1RuleA(), sampleViolationForStub1RuleAFromDirectoryWithSpaces(),
			sampleViolationForStub1RuleC(), sampleViolationForStub1RuleE(),
		},
	}
	plugin.getCreatedEngine("stubEngine2").(*stubEngine2).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{sampleViolationForStub2RuleC()},
	}
	plugin.getCreatedEngine("stubEngine3").(*stubEngine3).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{sampleViolationForStub3RuleA()},
	}
	selection, err := analyzer.SelectRules(ctx, []string{"all"}, SelectOptions{})
	mustNoErr(t, err)
	workspace, err := analyzer.CreateWorkspace(ctx, []string{"test"}, nil)
	mustNoErr(t, err)
	results, err := analyzer.Run(ctx, selection, RunOptions{Workspace: workspace})
	mustNoErr(t, err)
	return results, selection
}

func createResultsWithUnexpectedError(t *testing.T) *RunResults {
	t.Helper()
	ctx := context.Background()
	analyzer := newAnalyzerForOutputTests(t)
	mustNoErr(t, analyzer.AddEnginePlugin(ctx, newThrowingEnginePlugin()))
	selection, err := analyzer.SelectRules(ctx, nil, SelectOptions{})
	mustNoErr(t, err)
	workspace, err := analyzer.CreateWorkspace(ctx, []string{"test"}, nil)
	mustNoErr(t, err)
	results, err := analyzer.Run(ctx, selection, RunOptions{Workspace: workspace})
	mustNoErr(t, err)
	return results
}

func createRulesWithEmptyTags(t *testing.T) *RuleSelection {
	t.Helper()
	ctx := context.Background()
	analyzer := newAnalyzerForOutputTests(t)
	mustNoErr(t, analyzer.AddEnginePlugin(ctx, newEmptyTagEnginePlugin()))
	selection, err := analyzer.SelectRules(ctx, []string{"all"}, SelectOptions{})
	mustNoErr(t, err)
	return selection
}

// expectedOutputFile reads a gold file and fills in its placeholders as the
// upstream getContentsOfExpectedOutputFile does.
func expectedOutputFile(t *testing.T, name string, escapeBackslashesOnPaths, escapeBackslashesOnRunDir bool) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join("test", "test-data", "expectedOutputFiles", name))
	mustNoErr(t, err)
	sep := string(filepath.Separator)
	pathSep := sep
	cwd, _ := os.Getwd()
	runDir := cwd + sep
	encodedRunDir := encodeURI(runDir)
	escapedRunDir := strings.ReplaceAll(runDir, `\`, `\\`)
	if escapeBackslashesOnPaths {
		pathSep = strings.ReplaceAll(pathSep, `\`, `\\`)
	}
	if escapeBackslashesOnRunDir {
		runDir = strings.ReplaceAll(runDir, `\`, `\\`)
	}
	text := string(contents)
	text = strings.ReplaceAll(text, "{{PATHSEP}}", pathSep)
	text = strings.Replace(text, "{{CORE_VERSION}}", CoreVersion, 1)
	text = strings.ReplaceAll(text, "{{ENCODEDPATHSEP}}", encodeURI(sep))
	text = strings.ReplaceAll(text, "{{RUNDIR}}", runDir)
	text = strings.ReplaceAll(text, "{{ENCODEDRUNDIR}}", encodedRunDir)
	text = strings.ReplaceAll(text, "{{ESCAPEDRUNDIR}}", escapedRunDir)
	text = strings.ReplaceAll(text, "{{###RUNDIR###}}", runDir)
	text = strings.ReplaceAll(text, "{{###TIMESTAMP###}}", formatHTMLTimestamp(engineapi.FixedClock{Time: outputFormatFixedTime}))
	return text
}

func format(t *testing.T, results *RunResults, outputFormat OutputFormat) string {
	t.Helper()
	text, err := results.ToFormattedOutput(outputFormat)
	mustNoErr(t, err)
	return text
}

func formatRules(t *testing.T, selection *RuleSelection, outputFormat OutputFormat) string {
	t.Helper()
	text, err := selection.ToFormattedOutput(outputFormat)
	mustNoErr(t, err)
	return text
}

func expectSameText(t *testing.T, actual, expected string) {
	t.Helper()
	if actual == expected {
		return
	}
	actualLines, expectedLines := strings.Split(actual, "\n"), strings.Split(expected, "\n")
	for i := 0; i < len(actualLines) || i < len(expectedLines); i++ {
		var a, e string
		if i < len(actualLines) {
			a = actualLines[i]
		}
		if i < len(expectedLines) {
			e = expectedLines[i]
		}
		if a != e {
			if len(a) > 300 {
				a = a[:300] + "..."
			}
			if len(e) > 300 {
				e = e[:300] + "..."
			}
			t.Fatalf("output differs at line %d:\nactual:   %q\nexpected: %q", i+1, a, e)
		}
	}
	t.Fatalf("output differs")
}

var (
	errorStackInQuotes = regexp.MustCompile(`Error: SomeErrorMessageFromThrowingEngine[^"]*"`)
	errorStackInXML    = regexp.MustCompile(`Error: SomeErrorMessageFromThrowingEngine[^<]*<`)
)

func replaceFirst(re *regexp.Regexp, text, replacement string) string {
	location := re.FindStringIndex(text)
	if location == nil {
		return text
	}
	return text[:location[0]] + replacement + text[location[1]:]
}

func TestRunResultsFormatter(t *testing.T) {
	runResults, _ := createOutputTestResults(t)
	unexpected := createResultsWithUnexpectedError(t)

	tests := []struct {
		name     string
		results  *RunResults
		format   OutputFormat
		goldFile string
		escapes  [2]bool
		replace  func(string) string
	}{
		{"CSV: When an empty result is provided, we create a csv text with headers but no rows",
			NewRunResults(nil, ""), OutputFormatCSV, "zeroViolations.goldfile.csv", [2]bool{}, nil},
		{"CSV: When results contain multiple violations, we create csv text correctly",
			runResults, OutputFormatCSV, "multipleViolations.goldfile.csv", [2]bool{}, nil},
		{"CSV: When results contain violation of type UnexpectedError, we create csv text correctly",
			unexpected, OutputFormatCSV, "unexpectedEngineErrorViolation.goldfile.csv", [2]bool{},
			func(s string) string {
				return replaceFirst(errorStackInQuotes, s, `SomeErrorMessageFromThrowingEngine"`)
			}},
		{"HTML: When an empty result is provided, we create html text correctly",
			NewRunResults(engineapi.FixedClock{Time: outputFormatFixedTime}, ""), OutputFormatHTML, "zeroViolations.goldfile.html", [2]bool{true, false}, nil},
		{"HTML: When results contain multiple violations, we create html text correctly",
			runResults, OutputFormatHTML, "multipleViolations.goldfile.html", [2]bool{true, false}, nil},
		{"HTML: When results contain violation of type UnexpectedError, we create html text correctly",
			unexpected, OutputFormatHTML, "unexpectedEngineErrorViolation.goldfile.html", [2]bool{true, false},
			func(s string) string {
				return replaceFirst(errorStackInQuotes, s, `SomeErrorMessageFromThrowingEngine"`)
			}},
		{"JSON: When an empty result is provided, we create a json text with summary having zeros",
			NewRunResults(nil, ""), OutputFormatJSON, "zeroViolations.goldfile.json", [2]bool{true, true}, nil},
		{"JSON: When results contain multiple violations , we create json text correctly",
			runResults, OutputFormatJSON, "multipleViolations.goldfile.json", [2]bool{true, true}, nil},
		{"JSON: When results contain violation of type UnexpectedError, we create json text correctly",
			unexpected, OutputFormatJSON, "unexpectedEngineErrorViolation.goldfile.json", [2]bool{true, true},
			func(s string) string {
				return replaceFirst(errorStackInQuotes, s, `SomeErrorMessageFromThrowingEngine"`)
			}},
		{"XML: When an empty result is provided, we create a xml text with summary having zeros",
			NewRunResults(nil, ""), OutputFormatXML, "zeroViolations.goldfile.xml", [2]bool{}, nil},
		{"XML: When results contain multiple violations , we create xml text correctly",
			runResults, OutputFormatXML, "multipleViolations.goldfile.xml", [2]bool{}, nil},
		{"XML: When results contain violation of type UnexpectedError, we create xml text correctly",
			unexpected, OutputFormatXML, "unexpectedEngineErrorViolation.goldfile.xml", [2]bool{},
			func(s string) string { return replaceFirst(errorStackInXML, s, `SomeErrorMessageFromThrowingEngine<`) }},
		{"SARIF: When an empty result is provided, we create a sarif text with summary having zeros",
			NewRunResults(nil, ""), OutputFormatSARIF, "zeroViolations.goldfile.sarif", [2]bool{true, true}, nil},
		{"SARIF: When results contain multiple violations , we create sarif text correctly",
			runResults, OutputFormatSARIF, "multipleViolations.goldfile.sarif", [2]bool{true, true}, nil},
		{"SARIF: When results contain violation of type UnexpectedError, we create sarif text correctly",
			unexpected, OutputFormatSARIF, "unexpectedEngineErrorViolation.goldfile.sarif", [2]bool{true, true},
			func(s string) string {
				return replaceFirst(errorStackInQuotes, s, `SomeErrorMessageFromThrowingEngine"`)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := format(t, tt.results, tt.format)
			if tt.replace != nil {
				text = tt.replace(text)
			}
			if tt.format == OutputFormatHTML {
				text = strings.ReplaceAll(text, "\r\n", "\n")
			}
			expectSameText(t, text, expectedOutputFile(t, tt.goldFile, tt.escapes[0], tt.escapes[1]))
		})
	}
}

func TestRunResultsFormatterUnsupportedFormat(t *testing.T) {
	results := NewRunResults(nil, "")
	_, err := results.ToFormattedOutput(OutputFormat("SomeUnsupportedFormat"))
	expectErrContains(t, err, "Unsupported output format: SomeUnsupportedFormat")
	for _, outputFormat := range []OutputFormat{OutputFormatCSV, OutputFormatJSON, OutputFormatXML, OutputFormatHTML, OutputFormatSARIF} {
		if text := format(t, results, outputFormat); len(text) == 0 {
			t.Errorf("empty output for %s", outputFormat)
		}
	}
}

func createResultsWithFixes(t *testing.T) *RunResults {
	t.Helper()
	ctx := context.Background()
	analyzer := newAnalyzerForOutputTests(t)
	plugin := newStubEnginePlugin()
	mustNoErr(t, analyzer.AddEnginePlugin(ctx, plugin))
	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{
			sampleViolationWithFixes(), sampleViolationWithSuggestions(), sampleViolationWithFixesAndSuggestions(),
		},
	}
	selection, err := analyzer.SelectRules(ctx, []string{"all"}, SelectOptions{})
	mustNoErr(t, err)
	workspace, err := analyzer.CreateWorkspace(ctx, []string{"test"}, nil)
	mustNoErr(t, err)
	results, err := analyzer.Run(ctx, selection, RunOptions{Workspace: workspace})
	mustNoErr(t, err)
	return results
}

type jsonResults struct {
	RunDir     string `json:"runDir"`
	Violations []struct {
		Fixes []struct {
			Location  map[string]any `json:"location"`
			FixedCode *string        `json:"fixedCode"`
		} `json:"fixes"`
		Suggestions []struct {
			Location map[string]any `json:"location"`
			Message  *string        `json:"message"`
		} `json:"suggestions"`
		Raw map[string]any `json:"-"`
	} `json:"violations"`
}

func TestOutputFormatsWithFixesAndSuggestions(t *testing.T) {
	results := createResultsWithFixes(t)
	jsonText := format(t, results, OutputFormatJSON)
	var parsed jsonResults
	mustNoErr(t, json.Unmarshal([]byte(jsonText), &parsed))
	var raw struct {
		Violations []map[string]any `json:"violations"`
	}
	mustNoErr(t, json.Unmarshal([]byte(jsonText), &raw))

	t.Run("Violations with fixes include fixes array in JSON output", func(t *testing.T) {
		found := false
		for _, v := range parsed.Violations {
			if len(v.Fixes) > 0 {
				found = true
				fix := v.Fixes[0]
				if fix.FixedCode == nil || fix.Location == nil {
					t.Fatalf("fix lacks location or fixedCode")
				}
				for _, key := range []string{"file", "startLine", "startColumn"} {
					if _, ok := fix.Location[key]; !ok {
						t.Errorf("fix location lacks %s", key)
					}
				}
				break
			}
		}
		if !found {
			t.Fatal("no violation with fixes")
		}
	})

	t.Run("Violations with suggestions include suggestions array in JSON output", func(t *testing.T) {
		for _, v := range parsed.Violations {
			if len(v.Suggestions) > 0 {
				if v.Suggestions[0].Location == nil || v.Suggestions[0].Message == nil {
					t.Fatal("suggestion lacks location or message")
				}
				return
			}
		}
		t.Fatal("no violation with suggestions")
	})

	t.Run("Violations without fixes do not have a fixes key in JSON output", func(t *testing.T) {
		for _, v := range raw.Violations {
			if _, ok := v["fixes"]; !ok {
				return
			}
		}
		t.Fatal("every violation has a fixes key")
	})

	t.Run("Fix location file paths are relative to runDir in JSON output", func(t *testing.T) {
		for _, v := range parsed.Violations {
			if len(v.Fixes) > 0 {
				file := v.Fixes[0].Location["file"].(string)
				if strings.Contains(file, parsed.RunDir) || filepath.IsAbs(file) {
					t.Fatalf("fix file %q is not relative", file)
				}
				return
			}
		}
		t.Fatal("no violation with fixes")
	})

	xml := format(t, results, OutputFormatXML)
	t.Run("Violations with fixes include fix nodes in XML output", func(t *testing.T) {
		for _, s := range []string{"<fixes>", "<fix>", "<fixedCode>"} {
			if !strings.Contains(xml, s) {
				t.Errorf("XML lacks %s", s)
			}
		}
	})
	t.Run("Violations with suggestions include suggestion nodes in XML output", func(t *testing.T) {
		for _, s := range []string{"<suggestions>", "<suggestion>", "<message>"} {
			if !strings.Contains(xml, s) {
				t.Errorf("XML lacks %s", s)
			}
		}
	})

	sarif := format(t, results, OutputFormatSARIF)
	t.Run("Violations with fixes include fix data in SARIF output", func(t *testing.T) {
		var log struct {
			Runs []struct {
				Results []struct {
					Fixes []struct {
						ArtifactChanges []struct {
							ArtifactLocation map[string]any `json:"artifactLocation"`
							Replacements     []struct {
								DeletedRegion   map[string]any `json:"deletedRegion"`
								InsertedContent map[string]any `json:"insertedContent"`
							} `json:"replacements"`
						} `json:"artifactChanges"`
					} `json:"fixes"`
				} `json:"results"`
			} `json:"runs"`
		}
		mustNoErr(t, json.Unmarshal([]byte(sarif), &log))
		for _, run := range log.Runs {
			for _, r := range run.Results {
				if len(r.Fixes) > 0 {
					change := r.Fixes[0].ArtifactChanges[0]
					if len(change.Replacements) == 0 || change.Replacements[0].DeletedRegion == nil || change.Replacements[0].InsertedContent == nil {
						t.Fatal("SARIF fix lacks replacement data")
					}
					return
				}
			}
		}
		t.Fatal("no SARIF result with fixes")
	})
	t.Run("Suggestions are not included in SARIF output", func(t *testing.T) {
		if strings.Contains(sarif, `"suggestions"`) {
			t.Fatal("SARIF contains suggestions")
		}
	})

	t.Run("Fixes and suggestions are not included in CSV output", func(t *testing.T) {
		csv := format(t, results, OutputFormatCSV)
		if strings.Contains(csv, "fixedCode") || strings.Contains(csv, "const correctedValue") {
			t.Fatal("CSV contains fix data")
		}
	})
}

func TestRuleSelectionFormatter(t *testing.T) {
	_, ruleSelection := createOutputTestResults(t)

	complicated := NewRuleSelection()
	complicated.AddRule(NewRule("stubEngine1", engineapi.RuleDescription{
		Name:          "stub1RuleA",
		SeverityLevel: SeverityModerate,
		Tags:          []string{"Recommended", "CodeStyle"},
		Description:   "A rule description that contains\na new line character, as well as `ticks`, \"double quotes\", 'single quotes,\n<brackets>, and even {curly braces}!",
		ResourceURLs:  []string{"https://example.com/stub1RuleA", "https://example.com/stub1RuleA_2"},
	}))
	complicated.AddRule(NewRule("stubEngine1", engineapi.RuleDescription{
		Name:          "stub1RuleB",
		SeverityLevel: SeverityLow,
		Tags:          []string{"Recommended", "Performance"},
		Description:   "A simple description this time",
		ResourceURLs:  []string{},
	}))

	tests := []struct {
		name      string
		selection *RuleSelection
		format    OutputFormat
		goldFile  string
	}{
		{"JSON: When no rules are selected, we create json text with an empty array", NewRuleSelection(), OutputFormatJSON, "zeroRules.goldfile.json"},
		{"JSON: When multiple rules are selected, we create json text with a populated rules array", ruleSelection, OutputFormatJSON, "multipleRules.goldfile.json"},
		{"JSON: When a rule selection has a rule with no tags, there is a corresponding empty tag array in the json text output", createRulesWithEmptyTags(t), OutputFormatJSON, "ruleSelectionWithEmptyTags.goldfile.json"},
		{"CSV: When no rules are selected, we create a CSV with headers but no rows", NewRuleSelection(), OutputFormatCSV, "zeroRules.goldfile.csv"},
		{"CSV: When multiple rules are selected, we create a CSV with populated rows", complicated, OutputFormatCSV, "multipleRules.goldfile.csv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectSameText(t, formatRules(t, tt.selection, tt.format), expectedOutputFile(t, tt.goldFile, true, true))
		})
	}

	t.Run("When an output format is not supported, then we error", func(t *testing.T) {
		_, err := NewRuleSelection().ToFormattedOutput(OutputFormatXML)
		expectErrContains(t, err, "Unsupported output format: XML")
	})
}

func TestInsightsInOutputFormatters(t *testing.T) {
	ctx := context.Background()
	run := func(t *testing.T, apiResults engineapi.EngineRunResults) *RunResults {
		analyzer := NewCodeAnalyzer(ConfigWithDefaults())
		t.Cleanup(func() { _ = analyzer.Close() })
		plugin := newStubEnginePlugin()
		mustNoErr(t, analyzer.AddEnginePlugin(ctx, plugin))
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = apiResults
		rules, err := analyzer.SelectRules(ctx, []string{"stubEngine1"}, SelectOptions{})
		mustNoErr(t, err)
		workspace, err := analyzer.CreateWorkspace(ctx, []string{"test"}, nil)
		mustNoErr(t, err)
		results, err := analyzer.Run(ctx, rules, RunOptions{Workspace: workspace})
		mustNoErr(t, err)
		return results
	}
	insights := func(breakdown *engineapi.ConfigObject, count, ms float64) *engineapi.ConfigObject {
		return engineapi.ObjectOf("/path/to/Test.cls", engineapi.ObjectOf(
			"analysis_mode", "full",
			"files_scanned", float64(1),
			"violation_breakdown", breakdown,
			"violation_count", count,
			"report_generated_ms", ms,
		))
	}
	reparse := func(t *testing.T, value any) any {
		data, err := json.Marshal(value)
		mustNoErr(t, err)
		var result any
		mustNoErr(t, json.Unmarshal(data, &result))
		return result
	}
	equalJSON := func(t *testing.T, actual, expected any) {
		a, _ := json.Marshal(actual)
		e, _ := json.Marshal(expected)
		if string(a) != string(e) {
			t.Fatalf("insights differ:\nactual:   %s\nexpected: %s", a, e)
		}
	}

	t.Run("When engine provides insights, then JSON output includes insights field", func(t *testing.T) {
		mockInsights := insights(engineapi.NewConfigObject(), 0, 1234567890)
		results := run(t, engineapi.EngineRunResults{Violations: []engineapi.Violation{}, Insights: mockInsights})
		var output map[string]any
		mustNoErr(t, json.Unmarshal([]byte(format(t, results, OutputFormatJSON)), &output))
		got, ok := output["insights"].(map[string]any)
		if !ok {
			t.Fatal("no insights field")
		}
		equalJSON(t, got["stubEngine1"], reparse(t, mockInsights))
	})

	t.Run("When engine provides insights, then SARIF output includes insights in run properties", func(t *testing.T) {
		mockInsights := insights(engineapi.ObjectOf("stubRule1A", float64(1)), 1, 9876543210)
		results := run(t, engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationForStub1RuleA()}, Insights: mockInsights})
		var output struct {
			Runs []struct {
				Properties map[string]any `json:"properties"`
			} `json:"runs"`
		}
		mustNoErr(t, json.Unmarshal([]byte(format(t, results, OutputFormatSARIF)), &output))
		if output.Runs[0].Properties == nil {
			t.Fatal("no run properties")
		}
		equalJSON(t, output.Runs[0].Properties["insights"], reparse(t, mockInsights))
	})

	t.Run("When engine provides no insights, then JSON output has no insights field", func(t *testing.T) {
		results := run(t, engineapi.EngineRunResults{Violations: []engineapi.Violation{}})
		var output map[string]any
		mustNoErr(t, json.Unmarshal([]byte(format(t, results, OutputFormatJSON)), &output))
		if _, ok := output["insights"]; ok {
			t.Fatal("unexpected insights field")
		}
	})
}
