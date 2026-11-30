package core

import (
	"bytes"
	"context"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// createManyViolationResults returns results with n violations.
func createManyViolationResults(t *testing.T, n int) *RunResults {
	t.Helper()
	ctx := context.Background()
	analyzer := newAnalyzerForOutputTests(t)
	plugin := newStubEnginePlugin()
	mustNoErr(t, analyzer.AddEnginePlugin(ctx, plugin))
	violations := make([]engineapi.Violation, n)
	for i := range violations {
		violations[i] = sampleViolationForStub1RuleA()
	}
	plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{Violations: violations}
	selection, err := analyzer.SelectRules(ctx, []string{"all"}, SelectOptions{})
	mustNoErr(t, err)
	workspace, err := analyzer.CreateWorkspace(ctx, []string{"test"}, nil)
	mustNoErr(t, err)
	results, err := analyzer.Run(ctx, selection, RunOptions{Workspace: workspace})
	mustNoErr(t, err)
	return results
}

type countingWriter struct {
	bytes.Buffer
	writes         int
	firstWriteSize int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	if w.writes == 0 {
		w.firstWriteSize = len(p)
	}
	w.writes++
	return w.Buffer.Write(p)
}

// WriteFormattedOutput writes the same text as ToFormattedOutput for each
// format.
func TestWriteFormattedOutput_writes_the_text_of_ToFormattedOutput(t *testing.T) {
	for _, results := range []*RunResults{createResultsWithFixes(t), createResultsWithUnexpectedError(t)} {
		for _, format := range []OutputFormat{OutputFormatJSON, OutputFormatCSV, OutputFormatXML, OutputFormatHTML, OutputFormatSARIF} {
			want, err := results.ToFormattedOutput(format)
			mustNoErr(t, err)
			var got bytes.Buffer
			mustNoErr(t, results.WriteFormattedOutput(&got, format))
			if got.String() != want {
				t.Errorf("%s: WriteFormattedOutput wrote\n%s\nwant\n%s", format, got.String(), want)
			}
		}
	}
}

// The JSON format is written as it is produced: the text of a run with
// millions of violations (3.5 GB for salesforcedx-vscode with -r eslint)
// is not held in memory before it is written.
func TestWriteFormattedOutput_writes_JSON_as_it_is_produced(t *testing.T) {
	results := createManyViolationResults(t, 200)
	want, err := results.ToFormattedOutput(OutputFormatJSON)
	mustNoErr(t, err)
	var w countingWriter
	mustNoErr(t, results.WriteFormattedOutput(&w, OutputFormatJSON))
	if w.String() != want {
		t.Fatalf("WriteFormattedOutput wrote other text than ToFormattedOutput")
	}
	if w.writes < 2 || w.firstWriteSize >= len(want) {
		t.Errorf("%d writes, the first of %d bytes of %d", w.writes, w.firstWriteSize, len(want))
	}
}

// The output object of each violation is built when it is written, so
// that the objects of all violations are not held at once.
func TestToJSONResultsOutput_builds_violation_objects_as_they_are_written(t *testing.T) {
	results := createManyViolationResults(t, 3)
	output := toJSONResultsOutput(results, identity)
	violations, _ := output.Get("violations")
	array, ok := violations.(jsonArray)
	if !ok {
		t.Fatalf("violations is %T, want jsonArray", violations)
	}
	if array.length != 3 {
		t.Errorf("%d violations, want 3", array.length)
	}
}
