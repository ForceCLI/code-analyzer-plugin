package core

import (
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/suppressions-integration.test.ts.

// bsMarkerViolation returns a violation of a rule with no tags at a single
// line of a file, with start column 1 and no end line, like upstream's
// MockViolation in this test.
func bsMarkerViolation(engineName, ruleName string, severity SeverityLevel, message, file string, line int) *Violation {
	rule := NewRule(engineName, engineapi.RuleDescription{
		Name:          ruleName,
		SeverityLevel: severity,
		Tags:          []string{},
		ResourceURLs:  []string{},
	})
	return &Violation{
		rule:          rule,
		message:       message,
		codeLocations: []CodeLocation{{file: file, startLine: intp(line), startColumn: intp(1)}},
		resourceURLs:  []string{},
		fixes:         []Fix{},
		suggestions:   []Suggestion{},
	}
}

func bsMarkersFile(name string) string {
	return filepath.Join(testDir, "test-data", "suppression-markers", name)
}

func TestSuppressionsIntegration(t *testing.T) {
	type integrationCase struct {
		group      string
		name       string
		violations []*Violation
		check      func(t *testing.T, result []*Violation)
	}
	expectCount := func(t *testing.T, result []*Violation, want int) bool {
		t.Helper()
		if len(result) != want {
			t.Errorf("remaining violations = %d, want %d", len(result), want)
			return false
		}
		return true
	}
	expectLine := func(t *testing.T, v *Violation, want int) {
		t.Helper()
		if line := *v.PrimaryLocation().StartLine(); line != want {
			t.Errorf("start line = %d, want %d", line, want)
		}
	}

	suppressAll := bsMarkersFile("file-with-suppress-all.js")
	suppressEngine := bsMarkersFile("file-with-suppress-engine.js")
	suppressRule := bsMarkersFile("file-with-suppress-specific-rule.js")
	unsuppress := bsMarkersFile("file-with-unsuppress.js")
	suppressSeverity := bsMarkersFile("file-with-suppress-severity.js")
	caseInsensitive := bsMarkersFile("file-with-case-insensitive.js")
	hierarchical := bsMarkersFile("file-with-hierarchical-suppressions.js")
	withoutMarkers := bsMarkersFile("file-without-markers.js")
	onlyUnsuppress := bsMarkersFile("file-with-only-unsuppress.js")

	cases := []integrationCase{
		{
			group: "suppress(all) marker",
			name:  "should suppress all violations after the marker",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", suppressAll, 7),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressAll, 8),
				bsMarkerViolation("eslint", "no-eval", SeverityCritical, "No eval", suppressAll, 9),
			},
			check: func(t *testing.T, result []*Violation) {
				expectCount(t, result, 0)
			},
		},
		{
			group: "suppress(engine) marker",
			name:  "should suppress only violations from specified engine",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", suppressEngine, 6),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressEngine, 9),
				bsMarkerViolation("pmd", "UnusedVariable", SeverityModerate, "Unused variable", suppressEngine, 9),
			},
			check: func(t *testing.T, result []*Violation) {
				if !expectCount(t, result, 2) {
					return
				}
				if name := result[0].Rule().Name(); name != "no-magic-numbers" {
					t.Errorf("first rule = %q, want no-magic-numbers", name)
				}
				if engine := result[1].Rule().EngineName(); engine != "pmd" {
					t.Errorf("second engine = %q, want pmd", engine)
				}
			},
		},
		{
			group: "suppress(engine:rule) marker",
			name:  "should suppress only specific rule violations",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressRule, 6),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressRule, 9),
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", suppressRule, 10),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressRule, 11),
			},
			check: func(t *testing.T, result []*Violation) {
				if !expectCount(t, result, 2) {
					return
				}
				expectLine(t, result[0], 6)
				if name := result[1].Rule().Name(); name != "no-magic-numbers" {
					t.Errorf("second rule = %q, want no-magic-numbers", name)
				}
			},
		},
		{
			group: "unsuppress marker",
			name:  "should re-enable violation reporting after unsuppress",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", unsuppress, 7),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", unsuppress, 10),
			},
			check: func(t *testing.T, result []*Violation) {
				if expectCount(t, result, 1) {
					expectLine(t, result[0], 10)
				}
			},
		},
		{
			group: "suppress by severity",
			name:  "should suppress violations with specified severities",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", suppressSeverity, 8),
				bsMarkerViolation("eslint", "some-low-rule", SeverityLow, "Low severity", suppressSeverity, 9),
				bsMarkerViolation("eslint", "no-eval", SeverityHigh, "No eval", suppressSeverity, 10),
			},
			check: func(t *testing.T, result []*Violation) {
				if !expectCount(t, result, 1) {
					return
				}
				if severity := result[0].Rule().SeverityLevel(); severity != SeverityHigh {
					t.Errorf("severity = %v, want High", severity)
				}
			},
		},
		{
			group: "case-insensitive markers",
			name:  "should work with markers in any case",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", caseInsensitive, 7),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", caseInsensitive, 10),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", caseInsensitive, 13),
			},
			check: func(t *testing.T, result []*Violation) {
				if expectCount(t, result, 1) {
					expectLine(t, result[0], 10)
				}
			},
		},
		{
			group: "hierarchical suppressions with specificity",
			name:  "should apply specificity rules correctly",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", hierarchical, 7),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", hierarchical, 10),
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", hierarchical, 12),
			},
			check: func(t *testing.T, result []*Violation) {
				if expectCount(t, result, 1) {
					expectLine(t, result[0], 10)
				}
			},
		},
		{
			group: "file without markers",
			name:  "should report all violations when no markers present",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", withoutMarkers, 6),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", withoutMarkers, 7),
				bsMarkerViolation("eslint", "no-eval", SeverityCritical, "No eval", withoutMarkers, 8),
			},
			check: func(t *testing.T, result []*Violation) {
				expectCount(t, result, 3)
			},
		},
		{
			group: "multiple files with mixed suppressions",
			name:  "should handle suppressions independently per file",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressAll, 8),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", withoutMarkers, 7),
			},
			check: func(t *testing.T, result []*Violation) {
				if !expectCount(t, result, 1) {
					return
				}
				if file := result[0].PrimaryLocation().File(); file != withoutMarkers {
					t.Errorf("file = %q, want %q", file, withoutMarkers)
				}
			},
		},
		{
			group: "violations before marker",
			name:  "should not suppress violations that occur before the marker",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", suppressEngine, 6),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", suppressEngine, 9),
			},
			check: func(t *testing.T, result []*Violation) {
				if expectCount(t, result, 1) {
					expectLine(t, result[0], 6)
				}
			},
		},
		{
			group: "unsuppress without suppress",
			name:  "should have no effect when unsuppress markers exist without corresponding suppress markers",
			violations: []*Violation{
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", onlyUnsuppress, 7),
				bsMarkerViolation("eslint", "no-console", SeverityHigh, "No console", onlyUnsuppress, 10),
				bsMarkerViolation("eslint", "no-magic-numbers", SeverityModerate, "No magic numbers", onlyUnsuppress, 12),
				bsMarkerViolation("eslint", "no-eval", SeverityCritical, "No eval", onlyUnsuppress, 15),
			},
			check: func(t *testing.T, result []*Violation) {
				if !expectCount(t, result, 4) {
					return
				}
				for i, want := range []int{7, 10, 12, 15} {
					expectLine(t, result[i], want)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.group+"/"+tc.name, func(t *testing.T) {
			tc.check(t, ProcessSuppressions(tc.violations, nil, nil))
		})
	}
}
