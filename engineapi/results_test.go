package engineapi

import "testing"

func TestEngineRunResults(t *testing.T) {
	t.Run("When EngineRunResults has insights field, then it should be optional and accept Record<string,unknown>", func(t *testing.T) {
		results := EngineRunResults{
			Violations: []Violation{},
			Insights: ObjectOf(
				"analysis_mode", "full",
				"files_scanned", 5.0,
				"violation_breakdown", ObjectOf("rule1", 3.0),
				"violation_count", 3.0,
				"report_generated_ms", 1234567890.0),
		}
		if results.Insights == nil {
			t.Fatal("expected insights")
		}
		assertJSON(t, results.Insights, `{"analysis_mode":"full","files_scanned":5,"violation_breakdown":{"rule1":3},"violation_count":3,"report_generated_ms":1234567890}`)
	})
	t.Run("When EngineRunResults has no insights field, then it should be valid", func(t *testing.T) {
		results := EngineRunResults{Violations: []Violation{}}
		if results.Violations == nil {
			t.Fatal("expected violations")
		}
		if results.Insights != nil {
			t.Fatal("expected no insights")
		}
	})
}
