package core

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/suppressions/suppression-processor.test.ts.

// spRangeSpec describes a suppression range.  A nil end means the range
// extends to the end of the file.
type spRangeSpec struct {
	start      int
	end        *int
	selector   string
	suppressed bool
}

// spViolationSpec describes a mock violation with one code location.  A
// zero line or column means the value is undefined, and an empty file means
// the location has no file.  A zero severity means SeverityHigh, the default
// of the upstream MockRule.
type spViolationSpec struct {
	engine      string
	rule        string
	severity    SeverityLevel
	message     string
	file        string
	startLine   int
	startColumn int
	endLine     int
	endColumn   int
}

func spOptionalInt(n int) *int {
	if n == 0 {
		return nil
	}
	return intp(n)
}

func spViolation(spec spViolationSpec) *Violation {
	severity := spec.severity
	if severity == 0 {
		severity = SeverityHigh
	}
	rule := NewRule(spec.engine, engineapi.RuleDescription{
		Name:          spec.rule,
		SeverityLevel: severity,
		Tags:          []string{},
		Description:   "Mock rule",
		ResourceURLs:  []string{},
	})
	return &Violation{
		rule:    rule,
		message: spec.message,
		codeLocations: []CodeLocation{{
			file:        spec.file,
			startLine:   spOptionalInt(spec.startLine),
			startColumn: spOptionalInt(spec.startColumn),
			endLine:     spOptionalInt(spec.endLine),
			endColumn:   spOptionalInt(spec.endColumn),
		}},
		resourceURLs: []string{},
		fixes:        []Fix{},
		suggestions:  []Suggestion{},
	}
}

func spFileSuppressions(t *testing.T, filePath string, specs ...spRangeSpec) *FileSuppressions {
	t.Helper()
	ranges := []SuppressionRange{}
	for _, spec := range specs {
		selector, err := ToSelector(spec.selector)
		mustNoErr(t, err)
		ranges = append(ranges, SuppressionRange{
			StartLine:          spec.start,
			EndLine:            spec.end,
			RuleSelector:       selector,
			RuleSelectorString: spec.selector,
			IsSuppressed:       spec.suppressed,
		})
	}
	return &FileSuppressions{FilePath: filePath, Ranges: ranges}
}

type spSuppressionCheck struct {
	violation spViolationSpec
	want      bool
}

// spSuppressionCase checks violations against the ranges of one file.
type spSuppressionCase struct {
	name     string
	filePath string
	ranges   []spRangeSpec
	checks   []spSuppressionCheck
	// noFileSuppressions passes nil file suppressions, as upstream passes
	// undefined.
	noFileSuppressions bool
}

func TestSuppressionProcessorIsViolationSuppressed(t *testing.T) {
	const apexFile, jsFile, xmlFile = "/test/file.apex", "/test/file.js", "/test/file.xml"
	crud := func(file string, startLine, startColumn, endLine, endColumn int) spViolationSpec {
		return spViolationSpec{engine: "pmd", rule: "ApexCrudViolation", message: "CRUD violation", file: file,
			startLine: startLine, startColumn: startColumn, endLine: endLine, endColumn: endColumn}
	}
	unusedVar := func(severity SeverityLevel, line int) spViolationSpec {
		return spViolationSpec{engine: "eslint", rule: "no-unused-vars", severity: severity, message: "Unused variable",
			file: jsFile, startLine: line, startColumn: 1, endLine: line, endColumn: 20}
	}

	groups := []struct {
		name  string
		cases []spSuppressionCase
	}{
		{
			name: "Basic overlap scenarios",
			cases: []spSuppressionCase{
				{
					name:     "should suppress violation when fully contained in suppression range",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "pmd", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), true}},
				},
				{
					name:     "should suppress violation when partially overlapping suppression range (violation starts before)",
					filePath: apexFile,
					ranges:   []spRangeSpec{{6, intp(8), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 5, 1, 7, 20), true}},
				},
				{
					name:     "should suppress violation when partially overlapping suppression range (violation ends after)",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(7), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 6, 1, 10, 20), true}},
				},
				{
					name:     "should suppress violation when suppression range is fully contained within violation",
					filePath: apexFile,
					ranges:   []spRangeSpec{{6, intp(7), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 5, 1, 8, 20), true}},
				},
				{
					name:     "should suppress violation when only a single line overlaps",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 10, 1, 15, 20), true}},
				},
				{
					name:     "should NOT suppress violation when no overlap",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 15, 1, 20, 20), false}},
				},
			},
		},
		{
			name: "Multi-line violations",
			cases: []spSuppressionCase{
				{
					name:     "should handle multi-line violation spanning 10 lines",
					filePath: apexFile,
					ranges:   []spRangeSpec{{10, intp(15), "pmd", true}},
					checks: []spSuppressionCheck{{spViolationSpec{engine: "pmd", rule: "ComplexMethod", message: "Method too complex",
						file: apexFile, startLine: 5, startColumn: 1, endLine: 20, endColumn: 20}, true}},
				},
				{
					name:     "should handle single-line violation (endLine undefined)",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 0, 0), true}},
				},
				{
					name:     "should handle suppression range extending to end of file",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, nil, "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 100, 1, 105, 20), true}},
				},
			},
		},
		{
			name: "Rule selector matching",
			cases: []spSuppressionCase{
				{
					name:     `should suppress when rule selector is "all"`,
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), true}},
				},
				{
					name:     "should suppress when rule selector matches engine name",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "pmd", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), true}},
				},
				{
					name:     "should suppress when rule selector matches engine:rule",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "pmd:ApexCrudViolation", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), true}},
				},
				{
					name:     "should NOT suppress when rule selector does not match",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "eslint", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), false}},
				},
				{
					name:     "should suppress when rule selector matches severity",
					filePath: jsFile,
					ranges:   []spRangeSpec{{5, intp(10), "eslint:(3,4)", true}},
					checks:   []spSuppressionCheck{{unusedVar(SeverityModerate, 7), true}},
				},
				{
					name:     "should NOT suppress when severity does not match",
					filePath: jsFile,
					ranges:   []spRangeSpec{{5, intp(10), "eslint:(3,4)", true}},
					checks:   []spSuppressionCheck{{unusedVar(SeverityHigh, 7), false}},
				},
			},
		},
		{
			name: "Hierarchical suppressions with specificity",
			cases: []spSuppressionCase{
				{
					name:     "should use most specific suppression when multiple ranges overlap",
					filePath: apexFile,
					ranges: []spRangeSpec{
						{1, intp(20), "all", true},
						{5, nil, "pmd", false},
					},
					checks: []spSuppressionCheck{{crud(apexFile, 10, 1, 10, 20), false}},
				},
				{
					name:     "should use most specific rule when engine:rule overrides engine",
					filePath: apexFile,
					ranges: []spRangeSpec{
						{1, intp(20), "pmd", false},
						{5, intp(15), "pmd:ApexCrudViolation", true},
					},
					checks: []spSuppressionCheck{{crud(apexFile, 10, 1, 10, 20), true}},
				},
				{
					name:     "should use most recent range when same specificity",
					filePath: apexFile,
					ranges: []spRangeSpec{
						{1, nil, "pmd", true},
						{10, nil, "pmd", false},
					},
					checks: []spSuppressionCheck{{crud(apexFile, 15, 1, 15, 20), false}},
				},
				{
					name:     "should handle complex XML example from spec",
					filePath: xmlFile,
					ranges: []spRangeSpec{
						{2, intp(3), "all", true},
						{4, intp(5), "regex:AvoidOldSalesforceApiVersions", false},
						{6, intp(11), "regex", true},
						{12, nil, "all", false},
					},
					checks: []spSuppressionCheck{
						{spViolationSpec{engine: "pmd", rule: "SomeRule", message: "Some violation", file: xmlFile, startLine: 3, startColumn: 1, endLine: 3, endColumn: 20}, true},
						{spViolationSpec{engine: "regex", rule: "AvoidOldSalesforceApiVersions", message: "Old API", file: xmlFile, startLine: 5, startColumn: 1, endLine: 5, endColumn: 20}, false},
						{spViolationSpec{engine: "regex", rule: "AvoidOldSalesforceApiVersions", message: "Old API", file: xmlFile, startLine: 7, startColumn: 1, endLine: 7, endColumn: 20}, true},
						{spViolationSpec{engine: "pmd", rule: "SomeRule", message: "Some violation", file: xmlFile, startLine: 13, startColumn: 1, endLine: 13, endColumn: 20}, false},
					},
				},
			},
		},
		{
			name: "Complex selector specificity (OR, AND, grouping)",
			cases: []spSuppressionCase{
				{
					name:     "should handle OR selector with minimum specificity rule",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "all", true},
						{5, intp(15), "eslint,pmd", false},
					},
					checks: []spSuppressionCheck{
						{unusedVar(0, 10), false},
						{spViolationSpec{engine: "pmd", rule: "UnusedVariable", message: "Unused variable", file: jsFile, startLine: 10, startColumn: 1, endLine: 10, endColumn: 20}, false},
						{spViolationSpec{engine: "regex", rule: "SomeRule", message: "Some issue", file: jsFile, startLine: 10, startColumn: 1, endLine: 10, endColumn: 20}, true},
					},
				},
				{
					name:     "should handle OR with different specificities (all,engine)",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "eslint:no-unused-vars", true},
						{5, intp(15), "all,pmd", false},
					},
					checks: []spSuppressionCheck{{unusedVar(0, 10), false}},
				},
				{
					name:     "should handle multiple colons (higher specificity)",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "eslint:no-unused-vars", true},
						{5, intp(15), "eslint:no-unused-vars:extra", false},
					},
					// The second selector does not match the rule because the
					// rule has no "extra" selectable, so the first range applies.
					checks: []spSuppressionCheck{{unusedVar(0, 10), true}},
				},
				{
					name:     "should handle parentheses (transparent specificity)",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "all", true},
						{5, intp(15), "(eslint)", false},
					},
					checks: []spSuppressionCheck{{unusedVar(0, 10), false}},
				},
				{
					name:     "should handle complex combination: (engine,engine):rule",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "eslint", true},
						{5, intp(15), "(eslint,pmd):no-unused-vars", false},
					},
					checks: []spSuppressionCheck{{unusedVar(0, 10), false}},
				},
				{
					name:     "should handle severity selector: engine:(severity,severity)",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "all", true},
						{5, intp(15), "eslint:(3,4)", false},
					},
					checks: []spSuppressionCheck{
						{unusedVar(SeverityModerate, 10), false},
						{unusedVar(SeverityCritical, 10), true},
					},
				},
				{
					name:     "should handle deep nesting: ((engine,engine):rule,all)",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "eslint:no-unused-vars", true},
						{5, intp(15), "((eslint,pmd):no-unused-vars,all)", false},
					},
					checks: []spSuppressionCheck{{unusedVar(0, 10), false}},
				},
				{
					name:     "should compare OR selectors correctly when both have same min specificity",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "eslint,pmd", true},
						{10, nil, "regex,sfge", false},
					},
					checks: []spSuppressionCheck{{unusedVar(0, 15), true}},
				},
				{
					name:     "should handle mixed AND and OR: engine:rule,engine:other",
					filePath: jsFile,
					ranges: []spRangeSpec{
						{1, intp(20), "all", true},
						{5, intp(15), "eslint:no-unused-vars,pmd:UnusedVariable", false},
					},
					checks: []spSuppressionCheck{{unusedVar(0, 10), false}},
				},
			},
		},
		{
			name: "Edge cases",
			cases: []spSuppressionCase{
				{
					name:               "should return false when fileSuppressions is undefined",
					checks:             []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), false}},
					noFileSuppressions: true,
				},
				{
					name:     "should return false when ranges array is empty",
					filePath: apexFile,
					ranges:   []spRangeSpec{},
					checks:   []spSuppressionCheck{{crud(apexFile, 7, 1, 7, 20), false}},
				},
				{
					name:     "should return false when violation has no file",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "all", true}},
					checks:   []spSuppressionCheck{{crud("", 7, 1, 7, 20), false}},
				},
				{
					name:     "should return false when violation has no start line",
					filePath: apexFile,
					ranges:   []spRangeSpec{{5, intp(10), "all", true}},
					checks:   []spSuppressionCheck{{crud(apexFile, 0, 1, 7, 20), false}},
				},
			},
		},
	}

	t.Run("isViolationSuppressed", func(t *testing.T) {
		for _, group := range groups {
			t.Run(group.name, func(t *testing.T) {
				for _, tt := range group.cases {
					t.Run(tt.name, func(t *testing.T) {
						var fileSuppressions *FileSuppressions
						if !tt.noFileSuppressions {
							fileSuppressions = spFileSuppressions(t, tt.filePath, tt.ranges...)
						}
						for i, check := range tt.checks {
							if got := IsViolationSuppressed(spViolation(check.violation), fileSuppressions); got != check.want {
								t.Errorf("check %d (%s:%s at line %d): expected suppressed=%t, got %t",
									i, check.violation.engine, check.violation.rule, check.violation.startLine, check.want, got)
							}
						}
					})
				}
			})
		}
	})
}

func TestSuppressionProcessorFilterSuppressedViolations(t *testing.T) {
	crud := func(file string, line int) *Violation {
		return spViolation(spViolationSpec{engine: "pmd", rule: "ApexCrudViolation", message: "CRUD violation",
			file: file, startLine: line, startColumn: 1, endLine: line, endColumn: 20})
	}

	t.Run("filterSuppressedViolations", func(t *testing.T) {
		t.Run("should filter out suppressed violations", func(t *testing.T) {
			suppressionsMap := NewSuppressionsMap()
			suppressionsMap.Set("/test/file.apex", *spFileSuppressions(t, "/test/file.apex", spRangeSpec{5, intp(10), "pmd", true}))
			violations := []*Violation{crud("/test/file.apex", 7), crud("/test/file.apex", 15)}

			filtered := FilterSuppressedViolations(violations, suppressionsMap)

			if len(filtered) != 1 {
				t.Fatalf("expected 1 violation, got %d", len(filtered))
			}
			if got := filtered[0].PrimaryLocation().StartLine(); got == nil || *got != 15 {
				t.Errorf("expected the violation at line 15 to remain, got start line %v", got)
			}
		})

		t.Run("should keep all violations when none are suppressed", func(t *testing.T) {
			suppressionsMap := NewSuppressionsMap()
			suppressionsMap.Set("/test/file.apex", *spFileSuppressions(t, "/test/file.apex", spRangeSpec{5, intp(10), "eslint", true}))
			violations := []*Violation{crud("/test/file.apex", 7), crud("/test/file.apex", 15)}

			filtered := FilterSuppressedViolations(violations, suppressionsMap)

			if len(filtered) != 2 {
				t.Fatalf("expected 2 violations, got %d", len(filtered))
			}
		})

		t.Run("should handle empty violations array", func(t *testing.T) {
			filtered := FilterSuppressedViolations([]*Violation{}, NewSuppressionsMap())

			if len(filtered) != 0 {
				t.Fatalf("expected 0 violations, got %d", len(filtered))
			}
		})

		t.Run("should handle violations from different files", func(t *testing.T) {
			suppressionsMap := NewSuppressionsMap()
			suppressionsMap.Set("/test/file1.apex", *spFileSuppressions(t, "/test/file1.apex", spRangeSpec{1, nil, "all", true}))
			violations := []*Violation{crud("/test/file1.apex", 7), crud("/test/file2.apex", 7)}

			filtered := FilterSuppressedViolations(violations, suppressionsMap)

			if len(filtered) != 1 {
				t.Fatalf("expected 1 violation, got %d", len(filtered))
			}
			if got := filtered[0].PrimaryLocation().File(); got != "/test/file2.apex" {
				t.Errorf("expected the violation of /test/file2.apex to remain, got %q", got)
			}
		})
	})
}
