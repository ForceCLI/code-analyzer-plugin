package cmd

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
)

// Port of upstream test/lib/actions/RulesAction.test.ts.

// libRulesActionFixture is the state of upstream's beforeEach.
type libRulesActionFixture struct {
	viewer    *spyRuleViewer
	writer    *spyRuleWriter
	display   *spyDisplay
	telemetry *spyTelemetryEmitter
	deps      RulesDependencies
}

func libNewRulesActionFixture() *libRulesActionFixture {
	f := &libRulesActionFixture{
		viewer:    &spyRuleViewer{},
		writer:    &spyRuleWriter{},
		display:   spyNewDisplay(true),
		telemetry: &spyTelemetryEmitter{},
	}
	f.deps = RulesDependencies{
		actionBase: actionBase{
			ConfigFactory:    stubNewDefaultConfigFactory(),
			PluginsFactory:   stubPluginsFactoryWithFunctionalStubEngine(),
			TelemetryEmitter: f.telemetry,
			FileSystem:       stubNewFileSystem(),
		},
		ActionSummaryViewer: rulesActionSummaryViewer{actionSummaryViewer{display: f.display}},
		Viewer:              f.viewer,
		Writer:              f.writer,
	}
	return f
}

func libRuleNames(rules []*core.Rule) []string {
	names := []string{}
	for _, rule := range rules {
		names = append(names, rule.Name())
	}
	return names
}

func TestRulesActionAllSelectorDisplaysAllRules(t *testing.T) {
	f := libNewRulesActionFixture()

	if err := executeRules(context.Background(), f.deps, RulesInput{RuleSelector: []string{"all"}}); err != nil {
		t.Fatal(err)
	}

	if len(f.viewer.callHistory) != 1 {
		t.Fatalf("viewer called %d times, want 1", len(f.viewer.callHistory))
	}
	expected := []string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleD", "stub1RuleE", "stub2RuleA", "stub2RuleB", "stub2RuleC"}
	if actual := libRuleNames(f.viewer.callHistory[0]); !reflect.DeepEqual(actual, expected) {
		t.Errorf("got %v, want %v", actual, expected)
	}
	if len(f.writer.callHistory) != 1 {
		t.Errorf("writer called %d times, want 1", len(f.writer.callHistory))
	}
}

func TestRulesActionFilteringSelectorReturnsOnlyMatchingRules(t *testing.T) {
	f := libNewRulesActionFixture()

	if err := executeRules(context.Background(), f.deps, RulesInput{RuleSelector: []string{"CodeStyle"}}); err != nil {
		t.Fatal(err)
	}

	if len(f.viewer.callHistory) != 1 {
		t.Fatalf("viewer called %d times, want 1", len(f.viewer.callHistory))
	}
	if actual, expected := libRuleNames(f.viewer.callHistory[0]), []string{"stub1RuleA", "stub1RuleD"}; !reflect.DeepEqual(actual, expected) {
		t.Errorf("got %v, want %v", actual, expected)
	}
}

// Upstream's input also has view: 'detail'; the view flag selects the
// viewer, which the command creates, so the action input has no field for
// it.
func TestRulesActionWritesOutputAndViewsItWithOutputFile(t *testing.T) {
	f := libNewRulesActionFixture()
	writer := &spyRuleWriter{}
	f.deps.Writer = writer

	input := RulesInput{RuleSelector: []string{"CodeStyle"}, OutputFile: []string{"selected-rules.json"}}
	if err := executeRules(context.Background(), f.deps, input); err != nil {
		t.Fatal(err)
	}

	if len(f.viewer.callHistory) != 1 {
		t.Errorf("viewer called %d times, want 1", len(f.viewer.callHistory))
	}
	if len(writer.callHistory) != 1 {
		t.Errorf("writer called %d times, want 1", len(writer.callHistory))
	}
}

// Upstream runs these in its repository folder; these run in
// workspace-with-misc-files, which also has package.json and README.md.
func TestRulesActionTargetAndWorkspaceResolution(t *testing.T) {
	baseDir := libTestdata(t, "fixtures", "example-workspaces", "workspace-with-misc-files")
	cases := []struct {
		name      string
		workspace []string
		target    []string
	}{
		{"a workspace narrows the applicable files", []string{filepath.Join(baseDir, "package.json"), filepath.Join(baseDir, "README.md")}, nil},
		{"a target further narrows an explicitly defined workspace", []string{"."}, []string{"package.json", "README.md"}},
		{"a target further narrows an implicitly defined workspace", nil, []string{"package.json", "README.md"}},
	}
	for _, c := range cases {
		t.Run("When "+c.name+", only the relevant rules are returned", func(t *testing.T) {
			t.Chdir(baseDir)
			f := libNewRulesActionFixture()
			f.deps.PluginsFactory = stubPluginsFactoryWithTargetDependentStubEngine()

			input := RulesInput{RuleSelector: []string{"Recommended"}, Workspace: c.workspace, Target: c.target}
			if err := executeRules(context.Background(), f.deps, input); err != nil {
				t.Fatal(err)
			}

			if len(f.viewer.callHistory) != 1 {
				t.Fatalf("viewer called %d times, want 1", len(f.viewer.callHistory))
			}
			// The rules may come in any order.
			expected := []string{"ruleFor" + filepath.Join(baseDir, "package.json"), "ruleFor" + filepath.Join(baseDir, "README.md")}
			actual := libRuleNames(f.viewer.callHistory[0])
			if len(actual) != len(expected) {
				t.Fatalf("got rules %v, want %v", actual, expected)
			}
			for _, name := range expected {
				if !containsString(actual, name) {
					t.Errorf("rules %v do not contain %s", actual, name)
				}
			}
		})
	}
}

// Upstream notes that this cannot happen with its fixed set of engines,
// but that dynamic engine loading may make it possible.
func TestRulesActionWithNoEnginesDisplaysEmptyResults(t *testing.T) {
	f := libNewRulesActionFixture()
	f.deps.PluginsFactory = stubPluginsFactoryWithNoPlugins()

	if err := executeRules(context.Background(), f.deps, RulesInput{RuleSelector: []string{"all"}}); err != nil {
		t.Fatal(err)
	}

	if len(f.viewer.callHistory) != 1 {
		t.Fatalf("viewer called %d times, want 1", len(f.viewer.callHistory))
	}
	if len(f.viewer.callHistory[0]) != 0 {
		t.Errorf("got rules %v, want none", libRuleNames(f.viewer.callHistory[0]))
	}
}

func TestRulesActionThrowsWhenEngineThrows(t *testing.T) {
	f := libNewRulesActionFixture()
	f.deps.PluginsFactory = stubPluginsFactoryWithThrowingStubPlugin()

	err := executeRules(context.Background(), f.deps, RulesInput{RuleSelector: []string{"all"}})

	if err == nil || !strings.Contains(err.Error(), "SomeErrorFromGetAvailableEngineNames") {
		t.Errorf("got error %v, want SomeErrorFromGetAvailableEngineNames", err)
	}
}

func libRulesActionGoldFile(t *testing.T, name string) string {
	return libComparisonFile(t, "actions", "RulesAction.test.ts", "action-summaries", name)
}

func TestRulesActionSummaryGeneration(t *testing.T) {
	cases := []struct {
		quantifier  string
		expectation string
		selector    string
		goldfile    string
	}{
		{"no", "Summary indicates absence of rules", "NonsensicalTag", "no-rules.txt.goldfile"},
		{"some", "Summary provides breakdown by engine", "Recommended", "some-rules.txt.goldfile"},
	}
	for _, c := range cases {
		t.Run("When "+c.quantifier+" rules are returned, "+c.expectation, func(t *testing.T) {
			f := libNewRulesActionFixture()

			if err := executeRules(context.Background(), f.deps, RulesInput{RuleSelector: []string{c.selector}}); err != nil {
				t.Fatal(err)
			}

			displayed := libJoinedLogEvents(f.display.getDisplayEvents())
			libAssertContains(t, displayed, libRulesActionGoldFile(t, "pre-execution-summary.txt.goldfile"))
			libAssertContains(t, displayed, libRulesActionGoldFile(t, c.goldfile))
		})
	}

	t.Run("Mentions an outfile in summary if provided", func(t *testing.T) {
		f := libNewRulesActionFixture()
		outfilePath := filepath.Join("the", "results.json")

		input := RulesInput{RuleSelector: []string{"Codestyle"}, OutputFile: []string{outfilePath}}
		if err := executeRules(context.Background(), f.deps, input); err != nil {
			t.Fatal(err)
		}

		displayed := libJoinedLogEvents(f.display.getDisplayEvents())
		libAssertContains(t, displayed, libRulesActionGoldFile(t, "pre-execution-summary.txt.goldfile"))
		libAssertContains(t, displayed, strings.Replace(libRulesActionGoldFile(t, "rules-with-outfile.txt.goldfile"), "{{PATH_TO_FILE}}", outfilePath, 1))
	})
}

func TestRulesActionUsesTelemetryEmitter(t *testing.T) {
	f := libNewRulesActionFixture()

	if err := executeRules(context.Background(), f.deps, RulesInput{RuleSelector: []string{"all"}}); err != nil {
		t.Fatal(err)
	}

	var selectionEvents, engineEvents []spyCapturedTelemetry
	for _, event := range f.telemetry.getCapturedTelemetry() {
		switch libTelemetryValue(event.data, "sfcaEvent") {
		case "engine_selection":
			selectionEvents = append(selectionEvents, event)
		case "engine1DescribeTelemetry":
			engineEvents = append(engineEvents, event)
		}
	}
	// Upstream notes that these events may move from the CLI to core.
	expectedSelection := []string{
		`{"sfcaEvent":"engine_selection","command":"rules","engine":"stubEngine1","ruleCount":5}`,
		`{"sfcaEvent":"engine_selection","command":"rules","engine":"stubEngine2","ruleCount":3}`,
	}
	if len(selectionEvents) != len(expectedSelection) {
		t.Fatalf("got %d engine_selection events, want 2", len(selectionEvents))
	}
	for i, expected := range expectedSelection {
		if selectionEvents[i].eventName != "plugin-code-analyzer" || selectionEvents[i].source != "CLI" {
			t.Errorf("event %d: got event name %s and source %s", i, selectionEvents[i].eventName, selectionEvents[i].source)
		}
		if actual := jsonStringify(selectionEvents[i].data); actual != expected {
			t.Errorf("event %d: got %s, want %s", i, actual, expected)
		}
	}

	if len(engineEvents) != 1 {
		t.Fatalf("got %d engine1DescribeTelemetry events, want 1", len(engineEvents))
	}
	custom := engineEvents[0]
	// The timestamp and identifier vary from run to run.
	data := custom.data.Clone()
	data.Set("timestamp", 0)
	data.Set("uuid", "someUUID")
	if custom.eventName != "plugin-code-analyzer" || custom.source != "stubEngine1" {
		t.Errorf("got event name %s and source %s", custom.eventName, custom.source)
	}
	if actual, expected := jsonStringify(data), `{"someArg":true,"sfcaEvent":"engine1DescribeTelemetry","timestamp":0,"uuid":"someUUID"}`; actual != expected {
		t.Errorf("got %s, want %s", actual, expected)
	}
}
