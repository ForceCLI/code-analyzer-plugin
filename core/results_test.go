package core

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/results.test.ts.  Upstream passes a mock rule
// selection; the results here have no violations, so an empty selection
// takes its place.  Upstream's RunResults test uses a hand-written object in
// place of RunResultsImpl; here the real RunResults is used.

func caNewEngineRunResults(t *testing.T, engineName, engineVersion string, insights *engineapi.ConfigObject) *EngineRunResults {
	t.Helper()
	results, err := NewEngineRunResults(engineName, engineVersion,
		engineapi.EngineRunResults{Violations: []engineapi.Violation{}, Insights: insights}, NewRuleSelection())
	mustNoErr(t, err)
	return results
}

func TestResultsEngineRunResultsInsights(t *testing.T) {
	t.Run("When EngineRunResults has insights in apiEngineRunResults, then getInsights returns insights object", func(t *testing.T) {
		mockInsights := engineapi.ObjectOf(
			"analysis_mode", "full",
			"files_scanned", float64(5),
			"violation_breakdown", engineapi.ObjectOf("rule1", float64(3)),
			"violation_count", float64(3),
			"report_generated_ms", float64(1234567890),
		)
		results := caNewEngineRunResults(t, "test-engine", "1.0.0", mockInsights)
		caExpectPlainEqual(t, results.Insights(), map[string]any{
			"analysis_mode":       "full",
			"files_scanned":       float64(5),
			"violation_breakdown": map[string]any{"rule1": float64(3)},
			"violation_count":     float64(3),
			"report_generated_ms": float64(1234567890),
		})
	})

	t.Run("When EngineRunResults has no insights, then getInsights returns undefined", func(t *testing.T) {
		results := caNewEngineRunResults(t, "test-engine", "1.0.0", nil)
		if results.Insights() != nil {
			t.Fatalf("insights = %v, expected nil", results.Insights())
		}
	})
}

func TestResultsRunResultsEngineInsights(t *testing.T) {
	t.Run("When RunResults has engine with insights, then getEngineInsights returns insights for that engine", func(t *testing.T) {
		mockInsights := engineapi.ObjectOf(
			"analysis_mode", "full",
			"files_scanned", float64(3),
			"violation_breakdown", engineapi.ObjectOf("rule1", float64(2)),
			"violation_count", float64(2),
			"report_generated_ms", float64(9876543210),
		)
		runResults := NewRunResults(nil, "")
		runResults.AddEngineRunResults(caNewEngineRunResults(t, "apexguru", "1.0.0", mockInsights))
		caExpectPlainEqual(t, runResults.EngineInsights("apexguru"), map[string]any{
			"analysis_mode":       "full",
			"files_scanned":       float64(3),
			"violation_breakdown": map[string]any{"rule1": float64(2)},
			"violation_count":     float64(2),
			"report_generated_ms": float64(9876543210),
		})
	})

	t.Run("When RunResults has engine without insights, then getEngineInsights returns undefined", func(t *testing.T) {
		runResults := NewRunResults(nil, "")
		runResults.AddEngineRunResults(caNewEngineRunResults(t, "eslint", "8.0.0", nil))
		if insights := runResults.EngineInsights("eslint"); insights != nil {
			t.Fatalf("insights = %v, expected nil", insights)
		}
	})
}
