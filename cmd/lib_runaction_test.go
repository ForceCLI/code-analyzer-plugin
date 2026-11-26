package cmd

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Port of upstream test/lib/actions/RunAction.test.ts.  Upstream runs in
// its repository folder and uses "." as the workspace; these tests run in
// workspace-with-misc-files, which has the package.json and README.md that
// the target cases name.

// libRunActionFixture is the state of upstream's beforeEach.
type libRunActionFixture struct {
	display       *spyDisplay
	engine1       *stubEngine1
	plugin        *stubConfigurablePlugin1
	configFactory *stubConfigFactory
	writer        *spyResultsWriter
	resultsViewer *spyResultsViewer
	telemetry     *spyTelemetryEmitter
	deps          RunDependencies
	fileA         string
}

func libNewRunActionFixture(t *testing.T) *libRunActionFixture {
	f := &libRunActionFixture{
		display:       spyNewDisplay(true),
		engine1:       stubNewEngine1(engineapi.NewConfigObject()),
		plugin:        stubNewConfigurablePlugin1(),
		configFactory: stubNewDefaultConfigFactory(),
		writer:        &spyResultsWriter{},
		resultsViewer: &spyResultsViewer{},
		telemetry:     &spyTelemetryEmitter{},
		fileA:         libSampleCode(t, "fileA.cls"),
	}
	f.plugin.addEngine(f.engine1)
	f.deps = RunDependencies{
		actionBase: actionBase{
			ConfigFactory:    f.configFactory,
			PluginsFactory:   stubPluginsFactoryWithPreconfiguredStubEngines(f.plugin),
			TelemetryEmitter: f.telemetry,
			FileSystem:       stubNewFileSystem(),
		},
		Writer:              f.writer,
		ResultsViewer:       f.resultsViewer,
		ActionSummaryViewer: runActionSummaryViewer{actionSummaryViewer{display: f.display}},
	}
	t.Chdir(libTestdata(t, "fixtures", "example-workspaces", "workspace-with-misc-files"))
	return f
}

func (f *libRunActionFixture) violationFor(ruleName string) engineapi.Violation {
	return engineapi.Violation{
		RuleName:             ruleName,
		Message:              "Fake message",
		CodeLocations:        []engineapi.CodeLocation{{File: f.fileA, StartLine: 5, StartColumn: 1}},
		PrimaryLocationIndex: 0,
	}
}

func libAllInput(selectors ...string) RunInput {
	return RunInput{RuleSelector: selectors, Workspace: []string{"."}, OutputFile: []string{}}
}

func libAbs(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// assertRanOnCurrentFolder checks the rules engine 1 ran and the workspace
// it ran on.
func (f *libRunActionFixture) assertRanOnCurrentFolder(t *testing.T, expectedRules []string) {
	t.Helper()
	history := f.engine1.runRulesCallHistory()
	if len(history) == 0 {
		t.Fatal("stubEngine1 did not run")
	}
	if !reflect.DeepEqual(history[0].ruleNames, expectedRules) {
		t.Errorf("got rules %v, want %v", history[0].ruleNames, expectedRules)
	}
	if actual, expected := history[0].runOptions.Workspace.RawFilesAndFolders(), []string{libAbs(t, ".")}; !reflect.DeepEqual(actual, expected) {
		t.Errorf("got workspace %v, want %v", actual, expected)
	}
}

func TestRunActionAcceptsAndRunsRuleSelector(t *testing.T) {
	cases := []struct {
		selector      string
		expectedRules []string
	}{
		{"all", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleD", "stub1RuleE"}},
		{"recommended", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC"}},
		{"security", []string{"stub1RuleB"}},
	}
	for _, c := range cases {
		t.Run(`Accepts and runs rule selector: "`+c.selector+`"`, func(t *testing.T) {
			f := libNewRunActionFixture(t)
			f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{f.violationFor(c.expectedRules[0])}})

			if err := executeRun(context.Background(), f.deps, libAllInput(c.selector)); err != nil {
				t.Fatal(err)
			}

			f.assertRanOnCurrentFolder(t, c.expectedRules)
			written := f.writer.callHistory[0].(*core.RunResults)
			if written.ViolationCount() != 1 || written.Violations()[0].Message() != "Fake message" {
				t.Errorf("writer got %d violations", written.ViolationCount())
			}
			viewed := f.resultsViewer.callHistory[0]
			if viewed.ViolationCount() != 1 || viewed.Violations()[0].Message() != "Fake message" {
				t.Errorf("viewer got %d violations", viewed.ViolationCount())
			}
		})
	}
}

func TestRunActionRunsTargetDependentRules(t *testing.T) {
	cases := []struct {
		name      string
		workspace []string
		target    []string
	}{
		{"Workspace only", []string{"package.json", "README.md"}, nil},
		{"Workspace and Targets", []string{"."}, []string{"package.json", "README.md"}},
	}
	for _, c := range cases {
		t.Run("Engines with target-dependent rules run the right rules. Case: "+c.name, func(t *testing.T) {
			f := libNewRunActionFixture(t)
			targetDependentEngine := stubNewTargetDependentEngine1(engineapi.NewConfigObject())
			f.plugin.addEngine(targetDependentEngine)
			input := RunInput{
				RuleSelector: []string{targetDependentEngine.Name()},
				Workspace:    c.workspace,
				Target:       c.target,
				OutputFile:   []string{},
			}

			if err := executeRun(context.Background(), f.deps, input); err != nil {
				t.Fatal(err)
			}

			// No rule of the shared stub engine runs.
			if history := f.engine1.runRulesCallHistory(); len(history) != 0 {
				t.Errorf("stubEngine1 ran %d times", len(history))
			}
			// One rule for each target runs, in any order.
			actual := targetDependentEngine.runRulesCallHistory()[0].ruleNames
			expected := []string{"ruleFor" + libAbs(t, "package.json"), "ruleFor" + libAbs(t, "README.md")}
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

func TestRunActionThrowsWhenSeverityThresholdIsReached(t *testing.T) {
	cases := []struct {
		kind string
		sev  core.SeverityLevel
	}{
		{"exceeded", engineapi.SeverityModerate},
		{"met", engineapi.SeverityHigh},
	}
	for _, c := range cases {
		t.Run("When severity threshold is "+c.kind+", an error is thrown", func(t *testing.T) {
			f := libNewRunActionFixture(t)
			input := libAllInput("all")
			input.SeverityThreshold = c.sev
			// stub1RuleB is of High severity.
			f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{f.violationFor("stub1RuleB")}})

			err := executeRun(context.Background(), f.deps, input)

			var commandErr *commandError
			if !errors.As(err, &commandErr) {
				t.Fatalf("got error %v, want a commandError", err)
			}
			if commandErr.name != "ThresholdExceeded" {
				t.Errorf("got error name %s", commandErr.name)
			}
			if !strings.Contains(commandErr.message, c.sev.String()) {
				t.Errorf("message %q does not contain %s", commandErr.message, c.sev.String())
			}
			if commandErr.exitCode != int(engineapi.SeverityHigh) {
				t.Errorf("got exit code %d, want %d", commandErr.exitCode, engineapi.SeverityHigh)
			}
		})
	}
}

func TestRunActionDoesNotThrowWhenSeverityThresholdIsNotMet(t *testing.T) {
	f := libNewRunActionFixture(t)
	// The threshold is more severe than the rule of the violation.
	input := libAllInput("all")
	input.SeverityThreshold = engineapi.SeverityCritical
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{f.violationFor("stub1RuleC")}})

	if err := executeRun(context.Background(), f.deps, input); err != nil {
		t.Errorf("got error %v", err)
	}
}

func TestRunActionThrowsWhenEngineCannotBeInitialized(t *testing.T) {
	f := libNewRunActionFixture(t)
	f.deps.PluginsFactory = stubPluginsFactoryWithThrowingStubPlugin()

	err := executeRun(context.Background(), f.deps, libAllInput("all"))

	if err == nil || !strings.Contains(err.Error(), "SomeErrorFromGetAvailableEngineNames") {
		t.Errorf("got error %v, want SomeErrorFromGetAvailableEngineNames", err)
	}
}

func libRunActionGoldFile(t *testing.T, name string) string {
	return libComparisonFile(t, "actions", "RunAction.test.ts", "action-summaries", name)
}

func libAssertContains(t *testing.T, actual, expected string) {
	t.Helper()
	if !strings.Contains(actual, expected) {
		t.Errorf("output\n%s\ndoes not contain\n%s", actual, expected)
	}
}

func TestRunActionSummaryGeneration(t *testing.T) {
	allRules := []string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleD", "stub1RuleE"}
	cases := []struct {
		quantifier  string
		expectation string
		goldfile    string
		ruleNames   []string
	}{
		{"no", "Summarizer reflects this fact", "no-violations.txt.goldfile", nil},
		{"some", "Summarizer breaks them down by severity", "some-violations.txt.goldfile", []string{"stub1RuleA", "stub1RuleB"}},
	}
	for _, c := range cases {
		t.Run("When "+c.quantifier+" violations are found, "+c.expectation, func(t *testing.T) {
			f := libNewRunActionFixture(t)
			var violations []engineapi.Violation
			for _, name := range c.ruleNames {
				violations = append(violations, f.violationFor(name))
			}
			f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: violations})

			if err := executeRun(context.Background(), f.deps, libAllInput("all")); err != nil {
				t.Fatal(err)
			}

			f.assertRanOnCurrentFolder(t, allRules)
			displayed := libJoinedLogEvents(f.display.getDisplayEvents())
			libAssertContains(t, displayed, libRunActionGoldFile(t, "pre-execution-summary.txt.goldfile"))
			libAssertContains(t, displayed, libRunActionGoldFile(t, c.goldfile))
		})
	}

	t.Run("When Outfiles are provided, they are mentioned", func(t *testing.T) {
		f := libNewRunActionFixture(t)
		outfilePath1 := filepath.Join("the", "specifics", "of", "this", "path", "do", "not", "matter.csv")
		outfilePath2 := filepath.Join("neither", "do", "the", "specifics", "of", "this", "one.json")
		input := libAllInput("all")
		input.OutputFile = []string{outfilePath1, outfilePath2}
		f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: []engineapi.Violation{f.violationFor("stub1RuleA")}})

		if err := executeRun(context.Background(), f.deps, input); err != nil {
			t.Fatal(err)
		}

		f.assertRanOnCurrentFolder(t, allRules)
		displayed := libJoinedLogEvents(f.display.getDisplayEvents())
		libAssertContains(t, displayed, libRunActionGoldFile(t, "pre-execution-summary.txt.goldfile"))
		expected := strings.Replace(libRunActionGoldFile(t, "some-outfiles.txt.goldfile"), "{{PATH_TO_FILE1}}", outfilePath1, 1)
		expected = strings.Replace(expected, "{{PATH_TO_FILE2}}", outfilePath2, 1)
		libAssertContains(t, displayed, expected)
	})
}

func TestRunActionApexGuruAnalysisMode(t *testing.T) {
	newFixture := func(t *testing.T) (*libRunActionFixture, *stubApexGuruEngine) {
		f := libNewRunActionFixture(t)
		apexGuruEngine := &stubApexGuruEngine{}
		f.plugin.addEngine(apexGuruEngine)
		return f, apexGuruEngine
	}

	cases := []struct {
		analysisMode  string
		expectedLabel string
	}{
		{"full", "ADVANCED"},
		{"static", "BASIC"},
	}
	for _, c := range cases {
		t.Run(`When ApexGuru insights report analysis mode "`+c.analysisMode+`", the terminal summary shows `+c.expectedLabel, func(t *testing.T) {
			f, apexGuruEngine := newFixture(t)
			apexGuruEngine.setResultsToReturn(engineapi.EngineRunResults{
				Insights: engineapi.ObjectOf("status", "completed", "analysisMode", c.analysisMode),
			})

			if err := executeRun(context.Background(), f.deps, libAllInput("all")); err != nil {
				t.Fatal(err)
			}

			libAssertContains(t, libJoinedLogEvents(f.display.getDisplayEvents()), "ApexGuru analysis mode: "+c.expectedLabel)
		})
	}

	t.Run("When ApexGuru ran but did not report an analysis mode, no analysis mode line is shown", func(t *testing.T) {
		f, apexGuruEngine := newFixture(t)
		apexGuruEngine.setResultsToReturn(engineapi.EngineRunResults{Insights: engineapi.ObjectOf("status", "completed")})

		if err := executeRun(context.Background(), f.deps, libAllInput("all")); err != nil {
			t.Fatal(err)
		}

		if displayed := libJoinedLogEvents(f.display.getDisplayEvents()); strings.Contains(displayed, "ApexGuru analysis mode") {
			t.Errorf("output contains the analysis mode:\n%s", displayed)
		}
	})

	t.Run("When ApexGuru did not run, no analysis mode line is shown", func(t *testing.T) {
		f, _ := newFixture(t)

		if err := executeRun(context.Background(), f.deps, libAllInput("stubEngine1")); err != nil {
			t.Fatal(err)
		}

		if displayed := libJoinedLogEvents(f.display.getDisplayEvents()); strings.Contains(displayed, "ApexGuru analysis mode") {
			t.Errorf("output contains the analysis mode:\n%s", displayed)
		}
	})
}

// libTelemetryValue returns a value of telemetry data as a string, or as a
// number for numbers.
func libTelemetryValue(data *engineapi.ConfigObject, key string) any {
	value, _ := data.Get(key)
	if number, ok := engineapi.ToFloat(value); ok {
		return number
	}
	return value
}

func TestRunActionUsesTelemetryEmitter(t *testing.T) {
	f := libNewRunActionFixture(t)
	spy := &spyTelemetryEmitter{}
	f.deps.TelemetryEmitter = spy

	if err := executeRun(context.Background(), f.deps, libAllInput("all")); err != nil {
		t.Fatal(err)
	}

	captured := spy.getCapturedTelemetry()
	if len(captured) != 4 {
		t.Fatalf("got %d telemetry events, want 4", len(captured))
	}
	expected := []struct {
		source string
		fields map[string]any
	}{
		{"stubEngine1", map[string]any{"sfcaEvent": "engine1DescribeTelemetry"}},
		{"stubEngine1", map[string]any{"sfcaEvent": "engine1ExecuteTelemetry"}},
		{"CLI", map[string]any{"sfcaEvent": "engine_selection", "command": "run", "ruleCount": float64(5)}},
		{"CLI", map[string]any{"sfcaEvent": "engine_execution", "command": "run", "violationCount": float64(0)}},
	}
	for i, e := range expected {
		if captured[i].eventName != "plugin-code-analyzer" {
			t.Errorf("event %d: got event name %s", i, captured[i].eventName)
		}
		if captured[i].source != e.source {
			t.Errorf("event %d: got source %s, want %s", i, captured[i].source, e.source)
		}
		for key, value := range e.fields {
			if actual := libTelemetryValue(captured[i].data, key); actual != value {
				t.Errorf("event %d: got %s %v, want %v", i, key, actual, value)
			}
		}
	}
}

func TestRunActionIncludeFixesAndIncludeSuggestions(t *testing.T) {
	// Upstream's first case passes undefined for both flags and expects
	// undefined in the run options; Go has no undefined, so the case gives
	// false and expects false, as the second case does.
	cases := []struct {
		name               string
		includeFixes       bool
		includeSuggestions bool
	}{
		{"When neither flag set, both are passed as-is to RunOptions", false, false},
		{"When include-fixes=false, include-suggestions=false, both are passed as-is to RunOptions", false, false},
		{"When include-fixes=true, it is forwarded to RunOptions", true, false},
		{"When include-suggestions=true, it is forwarded to RunOptions", false, true},
		{"When both include-fixes=true and include-suggestions=true, both are forwarded to RunOptions", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := libNewRunActionFixture(t)
			input := libAllInput("all")
			input.IncludeFixes = c.includeFixes
			input.IncludeSuggestions = c.includeSuggestions

			if err := executeRun(context.Background(), f.deps, input); err != nil {
				t.Fatal(err)
			}

			options := f.engine1.runRulesCallHistory()[0].runOptions
			if options.IncludeFixes != c.includeFixes || options.IncludeSuggestions != c.includeSuggestions {
				t.Errorf("got IncludeFixes %v and IncludeSuggestions %v", options.IncludeFixes, options.IncludeSuggestions)
			}
		})
	}
}

// Upstream notes that the run action does not check the org: the ApexGuru
// engine, the only one that uses it, handles a bad org itself.
func TestRunActionTargetOrg(t *testing.T) {
	t.Run("RunInput accepts target-org field", func(t *testing.T) {
		f := libNewRunActionFixture(t)
		input := libAllInput("all")
		input.TargetOrg = libStringPointer("test-org")

		if err := executeRun(context.Background(), f.deps, input); err != nil {
			t.Fatal(err)
		}

		if history := f.engine1.runRulesCallHistory(); len(history) != 1 {
			t.Errorf("stubEngine1 ran %d times, want 1", len(history))
		}
	})

	t.Run("target-org is passed through to engine config", func(t *testing.T) {
		f := libNewRunActionFixture(t)
		input := libAllInput("all")
		input.TargetOrg = libStringPointer("my-test-org")

		if err := executeRun(context.Background(), f.deps, input); err != nil {
			t.Fatal(err)
		}

		if len(f.configFactory.calls) != 1 {
			t.Fatalf("config factory called %d times, want 1", len(f.configFactory.calls))
		}
		call := f.configFactory.calls[0]
		if call.configPath != "" {
			t.Errorf("got config path %q, want none", call.configPath)
		}
		if call.overrides == nil || call.overrides.TargetOrg == nil || *call.overrides.TargetOrg != "my-test-org" {
			t.Errorf("got overrides %+v, want TargetOrg my-test-org", call.overrides)
		}
	})

	t.Run("does not include a target-org override when target-org is not provided", func(t *testing.T) {
		f := libNewRunActionFixture(t)

		if err := executeRun(context.Background(), f.deps, libAllInput("all")); err != nil {
			t.Fatal(err)
		}

		expected := []stubConfigFactoryCall{{configPath: "", overrides: nil}}
		if !reflect.DeepEqual(f.configFactory.calls, expected) {
			t.Errorf("got calls %+v, want %+v", f.configFactory.calls, expected)
		}
	})
}
