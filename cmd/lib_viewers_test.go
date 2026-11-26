package cmd

import (
	"context"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ports of upstream test/lib/viewers/*.test.ts.

// ==== ResultsViewer.test.ts ====

// libResultsViewerFixture is the state of upstream's beforeEach: a
// CodeAnalyzer with the functional stub plugin, its stubEngine1, and the
// first two rules of that engine.
type libResultsViewerFixture struct {
	display  *spyDisplay
	analyzer *core.CodeAnalyzer
	engine1  *stubEngine1
	rule1    engineapi.RuleDescription
	rule2    engineapi.RuleDescription
}

func libNewResultsViewerFixture(t *testing.T) *libResultsViewerFixture {
	analyzer := libNewAnalyzer(t, core.ConfigWithDefaults())
	plugin := stubNewFunctionalPlugin1()
	libAddPlugins(t, analyzer, plugin)
	engine1 := plugin.getCreatedEngine("stubEngine1").(*stubEngine1)
	descriptions := stubEngine1RuleDescriptions()
	return &libResultsViewerFixture{
		display:  spyNewDisplay(true),
		analyzer: analyzer,
		engine1:  engine1,
		rule1:    descriptions[0],
		rule2:    descriptions[1],
	}
}

// run selects all rules on a workspace of the given paths, with the
// workspace in the selection options when withWorkspaceSelection is true,
// and runs them.
func (f *libResultsViewerFixture) run(t *testing.T, workspacePaths []string, withWorkspaceSelection bool) *core.RunResults {
	t.Helper()
	ctx := context.Background()
	workspace, err := f.analyzer.CreateWorkspace(ctx, workspacePaths, nil)
	if err != nil {
		t.Fatal(err)
	}
	var options core.SelectOptions
	if withWorkspaceSelection {
		options.Workspace = workspace
	}
	selection, err := f.analyzer.SelectRules(ctx, []string{"all"}, options)
	if err != nil {
		t.Fatal(err)
	}
	results, err := f.analyzer.Run(ctx, selection, core.RunOptions{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

func libSampleCode(t testing.TB, file string) string {
	return libTestdata(t, "sample-code", file)
}

func libCreateViolation(ruleName, file string, startLine, startColumn int, resourceURLs ...string) engineapi.Violation {
	return engineapi.Violation{
		RuleName:             ruleName,
		Message:              "This is a message",
		CodeLocations:        []engineapi.CodeLocation{{File: file, StartLine: startLine, StartColumn: startColumn}},
		PrimaryLocationIndex: 0,
		ResourceURLs:         resourceURLs,
	}
}

func libRepeatViolation(violation engineapi.Violation, times int) []engineapi.Violation {
	violations := make([]engineapi.Violation, times)
	for i := range violations {
		violations[i] = violation
	}
	return violations
}

// libResultsViewerComparisonFile reads a comparison file and fills in its
// placeholders.  Upstream's sample code is in test/sample-code relative to
// the run directory; here it is in testdata/lib/sample-code.
func libResultsViewerComparisonFile(t *testing.T, name, runDirectory string) string {
	contents := libComparisonFile(t, "viewers", "ResultsViewer.test.ts", name)
	contents = strings.ReplaceAll(contents, "test{{PATHSEP}}sample-code", filepath.Join("testdata", "lib", "sample-code"))
	contents = strings.ReplaceAll(contents, "{{PATHSEP}}", string(filepath.Separator))
	return strings.Replace(contents, "{{RUNDIR}}", runDirectory, 1)
}

func libAssertAllEventsAreLogs(t *testing.T, events []spyDisplayEvent) {
	t.Helper()
	for _, event := range events {
		if event.Type != spyEventLog {
			t.Errorf("got event of type %v, want LOG", event.Type)
		}
	}
}

func libJoinedEventData(events []spyDisplayEvent) string {
	data := make([]string, len(events))
	for i, event := range events {
		data[i] = event.Data
	}
	return stripANSIStyles(strings.Join(data, "\n"))
}

func TestResultsDetailDisplayerWhenGivenNoResultsOutputsNothing(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	results := f.run(t, []string{libAnyFile(t)}, true)

	resultsDetailDisplayer{display: f.display}.View(results)

	if events := f.display.getDisplayEvents(); len(events) != 0 {
		t.Errorf("got events %v", events)
	}
}

func TestResultsDetailDisplayerWhenThereAreViolationsAllAreShown(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	someFile := libSampleCode(t, "someFile.cls")
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: libRepeatViolation(
		libCreateViolation(f.rule1.Name, someFile, 1, 1, "https://violation_specific.url"), 4)})
	results := f.run(t, []string{someFile}, true)

	resultsDetailDisplayer{display: f.display}.View(results)

	events := f.display.getDisplayEvents()
	libAssertAllEventsAreLogs(t, events)
	actual := libJoinedEventData(events)
	expected := libResultsViewerComparisonFile(t, "four-identical-violations-details.txt", results.RunDirectory())
	if actual != expected {
		t.Errorf("got\n%s\nwant\n%s", actual, expected)
	}
}

// The detail view sorts so that it can show the N most severe violations.
func TestResultsDetailDisplayerSortsBySeverityThenFileThenLocation(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	fileA := libSampleCode(t, "fileA.cls")
	fileZ := libSampleCode(t, "fileZ.cls")
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{
		// A low-severity violation late in a high-alphabetical file.
		libCreateViolation(f.rule1.Name, fileA, 20, 1),
		// A low-severity violation early in the same high-alphabetical file.
		libCreateViolation(f.rule1.Name, fileA, 1, 1),
		// A low-severity violation early in a low-alphabetical file.
		libCreateViolation(f.rule1.Name, fileZ, 1, 1),
		// A high-severity violation later in the same low-alphabetical file.
		libCreateViolation(f.rule2.Name, fileZ, 20, 1),
	}})
	results := f.run(t, []string{libAnyFile(t)}, true)

	resultsDetailDisplayer{display: f.display}.View(results)

	events := f.display.getDisplayEvents()
	libAssertAllEventsAreLogs(t, events)
	actual := libJoinedEventData(events)
	expected := libResultsViewerComparisonFile(t, "four-unique-violations-details.txt", results.RunDirectory())
	if actual != expected {
		t.Errorf("got\n%s\nwant\n%s", actual, expected)
	}
}

func TestResultsDetailDisplayerShowsMultiLocationViolations(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	fileA := libSampleCode(t, "fileA.cls")
	fileZ := libSampleCode(t, "fileZ.cls")
	violation := libCreateViolation(f.rule1.Name, fileA, 20, 1)
	violation.CodeLocations = append(violation.CodeLocations,
		engineapi.CodeLocation{File: fileZ, StartLine: 2, StartColumn: 1, EndColumn: engineapi.Int(7), Comment: "This is a comment at Location 2"},
		engineapi.CodeLocation{File: fileA, StartLine: 1, StartColumn: 1, EndLine: engineapi.Int(3), Comment: "This is a comment at Location 3"},
	)
	// The second location is the primary one.
	violation.PrimaryLocationIndex = 1
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{violation}})
	results := f.run(t, []string{libAnyFile(t)}, true)

	resultsDetailDisplayer{display: f.display}.View(results)

	events := f.display.getDisplayEvents()
	libAssertAllEventsAreLogs(t, events)
	actual := libJoinedEventData(events)
	expected := libResultsViewerComparisonFile(t, "one-multilocation-violation-details.txt", results.RunDirectory())
	if actual != expected {
		t.Errorf("got\n%s\nwant\n%s", actual, expected)
	}
}

func TestResultsTableDisplayerWhenGivenNoResultsOutputsNothing(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	results := f.run(t, []string{libAnyFile(t)}, true)

	resultsTableDisplayer{display: f.display}.View(results)

	if events := f.display.getDisplayEvents(); len(events) != 0 {
		t.Errorf("got events %v", events)
	}
}

func libAssertResultsTable(t *testing.T, events []spyDisplayEvent, expectedTable string) {
	t.Helper()
	if len(events) != 4 {
		t.Fatalf("got %d events %v, want 4", len(events), events)
	}
	expected := []spyDisplayEvent{
		{Type: spyEventLog, Data: ""},
		{Type: spyEventLog, Data: getMessage(bundleResultsViewer, "summary.shared.results-relative-to", libTestdata(t, "sample-code"))},
		{Type: spyEventTable, Data: expectedTable},
	}
	for i, e := range expected {
		if events[i] != e {
			t.Errorf("event %d: got %v, want %v", i, events[i], e)
		}
	}
}

func TestResultsTableDisplayerShowsViolationsAsTable(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	someFile := libSampleCode(t, "someFile.cls")
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: libRepeatViolation(
		libCreateViolation(f.rule1.Name, someFile, 1, 1), 4)})
	results := f.run(t, []string{someFile}, false)

	resultsTableDisplayer{display: f.display}.View(results)

	libAssertResultsTable(t, f.display.getDisplayEvents(), `{"columns":["#","Severity","Rule","Location","Message"],"rows":[{"num":1,"location":"someFile.cls:1:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"},{"num":2,"location":"someFile.cls:1:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"},{"num":3,"location":"someFile.cls:1:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"},{"num":4,"location":"someFile.cls:1:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"}]}`)
}

// The table view sorts so that it can show every violation in one file
// together.
func TestResultsTableDisplayerSortsBySeverityThenFileThenLocation(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	fileA := libSampleCode(t, "fileA.cls")
	fileZ := libSampleCode(t, "fileZ.cls")
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{
		libCreateViolation(f.rule1.Name, fileA, 20, 1),
		libCreateViolation(f.rule1.Name, fileA, 1, 1),
		libCreateViolation(f.rule1.Name, fileZ, 1, 1),
		libCreateViolation(f.rule2.Name, fileZ, 20, 1),
	}})
	results := f.run(t, []string{libAnyFile(t)}, true)

	resultsTableDisplayer{display: f.display}.View(results)

	libAssertResultsTable(t, f.display.getDisplayEvents(), `{"columns":["#","Severity","Rule","Location","Message"],"rows":[{"num":1,"location":"fileZ.cls:20:1","rule":"stubEngine1:stub1RuleB","severity":"2 (High)","message":"This is a message"},{"num":2,"location":"fileA.cls:1:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"},{"num":3,"location":"fileA.cls:20:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"},{"num":4,"location":"fileZ.cls:1:1","rule":"stubEngine1:stub1RuleA","severity":"4 (Low)","message":"This is a message"}]}`)
}

// Upstream uses the folder of the test file; this uses the cmd folder.
func TestFindLongestCommonParentFolderOf(t *testing.T) {
	dir := libPackageDir
	t.Run("When a single file is given, then its direct parent is returned", func(t *testing.T) {
		if actual := findLongestCommonParentFolderOf([]string{filepath.Join(dir, "lib_viewers_test.go")}); actual != dir {
			t.Errorf("got %s, want %s", actual, dir)
		}
	})

	t.Run("When paths share common parent folders, then longest common folder is returned", func(t *testing.T) {
		path1 := filepath.Join(dir, "testdata", "lib", "sample-code", "fileA.cls")
		path2 := filepath.Join(dir, "testdata", "lib", "fixtures", "valid-configs", "sample-config-file.yml")
		path3 := filepath.Join(dir, "testdata", "lib", "sample-code", "fileZ.cls")
		expected := filepath.Join(dir, "testdata", "lib")
		if actual := findLongestCommonParentFolderOf([]string{path1, path2, path3}); actual != expected {
			t.Errorf("got %s, want %s", actual, expected)
		}
	})

	if runtime.GOOS == "windows" {
		t.Run("When paths do not share common root (which can happen on Windows machines), then empty string is returned", func(t *testing.T) {
			if actual := findLongestCommonParentFolderOf([]string{`C:\Windows\someFile.txt`, `D:\anotherFile.txt`}); actual != "" {
				t.Errorf("got %q, want empty string", actual)
			}
		})

		t.Run("When windows paths share common root only, then common root is returned", func(t *testing.T) {
			if actual := findLongestCommonParentFolderOf([]string{`C:\Windows\someFile.txt`, `C:\Users\anotherFile.txt`}); actual != `C:\` {
				t.Errorf(`got %q, want C:\`, actual)
			}
		})
	} else {
		t.Run("When unix paths share common root only, then common root is returned", func(t *testing.T) {
			if actual := findLongestCommonParentFolderOf([]string{"/temp/someFile.txt", "/Users/anotherFile.txt"}); actual != "/" {
				t.Errorf("got %q, want /", actual)
			}
		})
	}
}

// ==== RuleViewer.test.ts ====

func libRuleViewerComparisonFile(t *testing.T, name string) string {
	return libComparisonFile(t, "viewers", "RuleViewer.test.ts", name)
}

func TestRuleDetailDisplayer(t *testing.T) {
	t.Run("When given no rules, outputs a line separator and nothing else", func(t *testing.T) {
		display := spyNewDisplay(true)

		ruleDetailDisplayer{display: display}.View(nil)

		expected := []spyDisplayEvent{{Type: spyEventLog, Data: ""}}
		if events := display.getDisplayEvents(); !reflect.DeepEqual(events, expected) {
			t.Errorf("got %v, want %v", events, expected)
		}
	})

	cases := []struct {
		name       string
		rules      []*core.Rule
		comparison string
	}{
		{"When given one rule, outputs correct summary and correctly styled rule data", []*core.Rule{stubRule1()}, "one-rule-details.txt"},
		{"When given multiple rules, outputs correct summary and correctly styled rule data", []*core.Rule{stubRule1(), stubRule2()}, "two-rules-details.txt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			display := spyNewDisplay(true)

			ruleDetailDisplayer{display: display}.View(c.rules)

			events := display.getDisplayEvents()
			if len(events) != 3 {
				t.Fatalf("got %d events, want 3", len(events))
			}
			libAssertAllEventsAreLogs(t, events)
			if actual, expected := libJoinedEventData(events), libRuleViewerComparisonFile(t, c.comparison); actual != expected {
				t.Errorf("got\n%s\nwant\n%s", actual, expected)
			}
		})
	}
}

func libRuleTableRow(num int, rule *core.Rule) string {
	return `{"num":` + string(rune('0'+num)) + `,"name":"` + rule.Name() + `","engine":"` + rule.EngineName() +
		`","severity":"` + formatSeverity(rule.SeverityLevel()) + `","tag":"` + strings.Join(rule.Tags(), ", ") + `"}`
}

func TestRuleTableDisplayer(t *testing.T) {
	t.Run("When given no rules, outputs summary and nothing else", func(t *testing.T) {
		display := spyNewDisplay(true)

		ruleTableDisplayer{display: display}.View(nil)

		expected := []spyDisplayEvent{{Type: spyEventLog, Data: ""}}
		if events := display.getDisplayEvents(); !reflect.DeepEqual(events, expected) {
			t.Errorf("got %v, want %v", events, expected)
		}
	})

	rule1, rule2 := stubRule1(), stubRule2()
	cases := []struct {
		name  string
		rules []*core.Rule
		rows  string
	}{
		{"When given one rule, outputs correct summary and rule data", []*core.Rule{rule1}, libRuleTableRow(1, rule1)},
		{"When given multiple rules, outputs correct summary and rule data", []*core.Rule{rule1, rule2}, libRuleTableRow(1, rule1) + "," + libRuleTableRow(2, rule2)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			display := spyNewDisplay(true)

			ruleTableDisplayer{display: display}.View(c.rules)

			expected := []spyDisplayEvent{
				{Type: spyEventLog, Data: ""},
				{Type: spyEventTable, Data: `{"columns":["#","Name","Engine","Severity","Tag"],"rows":[` + c.rows + `]}`},
				{Type: spyEventLog, Data: ""},
			}
			if events := display.getDisplayEvents(); !reflect.DeepEqual(events, expected) {
				t.Errorf("got %v, want %v", events, expected)
			}
		})
	}
}

func TestRulesNoOpDisplayerDoesNotDisplay(t *testing.T) {
	display := spyNewDisplay(true)

	rulesNoOpDisplayer{}.View(nil)

	if events := display.getDisplayEvents(); len(events) != 0 {
		t.Errorf("got events %v", events)
	}
}

// ==== ConfigViewer.test.ts ====

func TestConfigStyledYAMLViewerOutputsStyledYAMLWithLeadingNewline(t *testing.T) {
	display := spyNewDisplay(true)

	if err := (configStyledYAMLViewer{display: display}).View(stubConfigModel{}); err != nil {
		t.Fatal(err)
	}

	expected := []spyDisplayEvent{{Type: spyEventLog, Data: "\n# This is a leading comment\nResults formatted as STYLED_YAML"}}
	if events := display.getDisplayEvents(); !reflect.DeepEqual(events, expected) {
		t.Errorf("got %v, want %v", events, expected)
	}
}
