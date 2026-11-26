package core

import (
	"context"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/per-engine-suppressions.test.ts.  Suppressions are
// applied to each engine's results before its EngineResultsEvent is emitted.

// bsNewSuppressionsAnalyzer returns a CodeAnalyzer with suppressions enabled
// and the given log level, with the stub engines added.
func bsNewSuppressionsAnalyzer(t *testing.T, logLevel string) (*CodeAnalyzer, *stubEnginePlugin) {
	t.Helper()
	config, err := ConfigFromObject(engineapi.ObjectOf(
		"suppressions", engineapi.ObjectOf("disable_suppressions", false),
		"log_level", logLevel,
	), "")
	mustNoErr(t, err)
	analyzer := NewCodeAnalyzerWithFileSystem(config, newFakeFileSystem())
	plugin := newStubEnginePlugin()
	mustNoErr(t, analyzer.AddEnginePlugin(context.Background(), plugin))
	return analyzer, plugin
}

// bsLineViolation returns a violation of ruleName at column 1 of a line.
func bsLineViolation(ruleName, message, file string, line int) engineapi.Violation {
	return engineapi.Violation{
		RuleName:             ruleName,
		Message:              message,
		CodeLocations:        []engineapi.CodeLocation{{File: file, StartLine: line, StartColumn: 1}},
		PrimaryLocationIndex: 0,
	}
}

// bsRunSelectors selects the rules of selectors in a workspace of
// filesAndFolders, limited to targets when not empty, and runs them.
func bsRunSelectors(t *testing.T, analyzer *CodeAnalyzer, selectors, filesAndFolders, targets []string) *RunResults {
	t.Helper()
	ctx := context.Background()
	workspace, err := analyzer.CreateWorkspace(ctx, filesAndFolders, targets)
	mustNoErr(t, err)
	selection, err := analyzer.SelectRules(ctx, selectors, SelectOptions{Workspace: workspace})
	mustNoErr(t, err)
	results, err := analyzer.Run(ctx, selection, RunOptions{Workspace: workspace})
	mustNoErr(t, err)
	return results
}

// bsInfoSuppressionLogs returns the Info log events that mention
// suppression.
func bsInfoSuppressionLogs(recorder *eventRecorder) []LogEvent {
	var logs []LogEvent
	for _, event := range recorder.logEvents() {
		if event.LogLevel == LogLevelInfo && strings.Contains(event.Message, "suppressed") {
			logs = append(logs, event)
		}
	}
	return logs
}

func TestPerEngineSuppressionsEmitEngineResultsEventWithAlreadySuppressedViolations(t *testing.T) {
	analyzer, plugin := bsNewSuppressionsAnalyzer(t, "error")
	filePath := bsMarkersFile("file-with-suppress-all.js")
	recorder := recordEvents(analyzer, EventTypeEngineResults)

	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{
			bsLineViolation("stub1RuleA", "Violation on line 7", filePath, 7),
			bsLineViolation("stub1RuleB", "Violation on line 8", filePath, 8),
		},
	}

	bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{filePath}, nil)

	events := recorder.all()
	if len(events) != 1 {
		t.Fatalf("EngineResultsEvents = %d, want 1", len(events))
	}
	event := events[0].(EngineResultsEvent)
	if name := event.Results.EngineName(); name != "stubEngine1" {
		t.Errorf("engine name = %q, want stubEngine1", name)
	}
	// The file has code-analyzer-suppress(all) on line 6.
	if count := len(event.Results.Violations()); count != 0 {
		t.Errorf("violations in event = %d, want 0", count)
	}
}

func TestPerEngineSuppressionsCacheSuppressionDataAcrossEnginesProcessingTheSameFile(t *testing.T) {
	analyzer, plugin := bsNewSuppressionsAnalyzer(t, "error")
	filePath := bsMarkersFile("file-with-suppress-all.js")

	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{bsLineViolation("stub1RuleA", "Violation from engine1", filePath, 7)},
	}
	plugin.getCreatedEngine("stubEngine2").(*stubEngine2).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{bsLineViolation("stub2RuleA", "Violation from engine2", filePath, 8)},
	}

	results := bsRunSelectors(t, analyzer, []string{"stubEngine1", "stubEngine2"}, []string{filePath}, nil)

	if count := results.ViolationCount(); count != 0 {
		t.Errorf("violation count = %d, want 0", count)
	}
	for _, engineName := range []string{"stubEngine1", "stubEngine2"} {
		engineResults, err := results.EngineRunResults(engineName)
		mustNoErr(t, err)
		if count := engineResults.ViolationCount(); count != 0 {
			t.Errorf("%s violation count = %d, want 0", engineName, count)
		}
	}
}

func TestPerEngineSuppressionsLogAggregateSuppressedViolationsCountAtInfoLevel(t *testing.T) {
	analyzer, plugin := bsNewSuppressionsAnalyzer(t, "info")
	filePath := bsMarkersFile("file-with-suppress-all.js")
	recorder := recordEvents(analyzer, EventTypeLog)

	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{
			bsLineViolation("stub1RuleA", "Violation 1", filePath, 7),
			bsLineViolation("stub1RuleB", "Violation 2", filePath, 8),
		},
	}

	bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{filePath}, nil)

	logs := bsInfoSuppressionLogs(recorder)
	if len(logs) == 0 {
		t.Fatal("expected at least one Info log about suppressed violations")
	}
	found := false
	for _, event := range logs {
		if strings.Contains(event.Message, "2 violation(s) were suppressed") {
			found = true
		}
	}
	if !found {
		t.Errorf("no log contains %q; logs: %v", "2 violation(s) were suppressed", logs)
	}
}

func TestPerEngineSuppressionsDoNotLogSuppressionMessageWhenNoSuppressionsApply(t *testing.T) {
	analyzer, plugin := bsNewSuppressionsAnalyzer(t, "info")
	filePath := bsMarkersFile("file-without-markers.js")
	recorder := recordEvents(analyzer, EventTypeLog)

	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
		Violations: []engineapi.Violation{bsLineViolation("stub1RuleA", "Violation", filePath, 5)},
	}

	bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{filePath}, nil)

	if logs := bsInfoSuppressionLogs(recorder); len(logs) != 0 {
		t.Errorf("Info suppression logs = %v, want none", logs)
	}
}
