package core

import (
	"fmt"
	"sort"
	"testing"
)

// Ported from upstream test/suppressions/suppression-parser.test.ts.

// spMarker builds a marker as the upstream createMarker helper does.
func spMarker(t *testing.T, markerType SuppressionMarkerType, ruleSelectorString string, lineNumber int) SuppressionMarker {
	t.Helper()
	selector, err := ToSelector(ruleSelectorString)
	mustNoErr(t, err)
	return SuppressionMarker{
		Type:               markerType,
		RuleSelector:       selector,
		RuleSelectorString: ruleSelectorString,
		LineNumber:         lineNumber,
	}
}

// spExpectedRange holds the fields of a range that the upstream tests
// compare with toMatchObject.  A nil endLine means the range extends to the
// end of the file.
type spExpectedRange struct {
	startLine          int
	endLine            *int
	ruleSelectorString string
	isSuppressed       bool
}

func spRangeMatches(r SuppressionRange, expected spExpectedRange) bool {
	if r.StartLine != expected.startLine || r.RuleSelectorString != expected.ruleSelectorString || r.IsSuppressed != expected.isSuppressed {
		return false
	}
	if (r.EndLine == nil) != (expected.endLine == nil) {
		return false
	}
	return r.EndLine == nil || *r.EndLine == *expected.endLine
}

func spFormatRange(r SuppressionRange) string {
	end := "undefined"
	if r.EndLine != nil {
		end = fmt.Sprint(*r.EndLine)
	}
	return fmt.Sprintf("{startLine: %d, endLine: %s, ruleSelectorString: %s, isSuppressed: %t}",
		r.StartLine, end, r.RuleSelectorString, r.IsSuppressed)
}

func spFormatExpectedRange(e spExpectedRange) string {
	r := SuppressionRange{StartLine: e.startLine, EndLine: e.endLine, RuleSelectorString: e.ruleSelectorString, IsSuppressed: e.isSuppressed}
	return spFormatRange(r)
}

func spExpectRange(t *testing.T, ranges []SuppressionRange, index int, expected spExpectedRange) {
	t.Helper()
	if index >= len(ranges) {
		t.Fatalf("expected a range at index %d, got %d ranges", index, len(ranges))
	}
	if r := ranges[index]; !spRangeMatches(r, expected) || r.RuleSelector == nil {
		t.Errorf("range %d: expected %s, got %s (selector set: %v)", index, spFormatExpectedRange(expected), spFormatRange(r), r.RuleSelector != nil)
	}
}

func spExpectContainsRange(t *testing.T, ranges []SuppressionRange, expected spExpectedRange) {
	t.Helper()
	for _, r := range ranges {
		if spRangeMatches(r, expected) {
			return
		}
	}
	var got []string
	for _, r := range ranges {
		got = append(got, spFormatRange(r))
	}
	t.Errorf("expected ranges to contain %s, got %v", spFormatExpectedRange(expected), got)
}

func spFilterRanges(ranges []SuppressionRange, ruleSelectorString string) []SuppressionRange {
	filtered := []SuppressionRange{}
	for _, r := range ranges {
		if r.RuleSelectorString == ruleSelectorString {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func spExpectRangeCount(t *testing.T, ranges []SuppressionRange, count int) {
	t.Helper()
	if len(ranges) != count {
		var got []string
		for _, r := range ranges {
			got = append(got, spFormatRange(r))
		}
		t.Fatalf("expected %d ranges, got %d: %v", count, len(ranges), got)
	}
}

// spExpectedMarker holds the fields of a marker that the upstream tests
// check.
type spExpectedMarker struct {
	markerType         SuppressionMarkerType
	ruleSelectorString string
	lineNumber         int
}

func TestSuppressionParserParseSuppressionMarkers(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		filePath string
		// expected lists the markers; a zero markerType or lineNumber is
		// not checked, as the upstream test does not check it.
		expected []spExpectedMarker
	}{
		{
			name:     "should find suppress marker with explicit rule selector",
			content:  "// code-analyzer-suppress(pmd:ApexCrudViolation)",
			filePath: "/test/file.apex",
			expected: []spExpectedMarker{{SuppressionMarkerSuppress, "pmd:ApexCrudViolation", 1}},
		},
		{
			name:     `should find suppress marker with "all" as default when no rule selector`,
			content:  "// code-analyzer-suppress()",
			filePath: "/test/file.js",
			expected: []spExpectedMarker{{SuppressionMarkerSuppress, "all", 1}},
		},
		{
			name:     `should find suppress marker without parentheses as "all"`,
			content:  "// code-analyzer-suppress",
			filePath: "/test/file.js",
			expected: []spExpectedMarker{{SuppressionMarkerSuppress, "all", 1}},
		},
		{
			name:     "should find unsuppress marker with explicit rule selector",
			content:  "// code-analyzer-unsuppress(regex:AvoidOldSalesforceApiVersions)",
			filePath: "/test/file.xml",
			expected: []spExpectedMarker{{SuppressionMarkerUnsuppress, "regex:AvoidOldSalesforceApiVersions", 1}},
		},
		{
			name: "should find multiple markers on different lines",
			content: "// code-analyzer-suppress(pmd)\n" +
				"public class Test {\n" +
				"    // code-analyzer-unsuppress(pmd)\n" +
				"}",
			filePath: "/test/file.apex",
			expected: []spExpectedMarker{
				{SuppressionMarkerSuppress, "pmd", 1},
				{SuppressionMarkerUnsuppress, "pmd", 3},
			},
		},
		{
			name:     "should find markers in any part of a line, not just comments",
			content:  `"fakeProp": "code-analyzer-suppress(rule1) some text"`,
			filePath: "/test/file.json",
			expected: []spExpectedMarker{{"", "rule1", 0}},
		},
		{
			name:     "should handle multiple markers on the same line",
			content:  "// code-analyzer-suppress(rule1) and code-analyzer-suppress(rule2)",
			filePath: "/test/file.js",
			expected: []spExpectedMarker{{"", "rule1", 0}, {"", "rule2", 0}},
		},
		{
			name:     "should trim whitespace from rule selectors",
			content:  "// code-analyzer-suppress( pmd:SomeRule )",
			filePath: "/test/file.apex",
			expected: []spExpectedMarker{{"", "pmd:SomeRule", 0}},
		},
		{
			name:     "should handle empty file",
			content:  "",
			filePath: "/test/file.js",
			expected: []spExpectedMarker{},
		},
		{
			name: "should handle file with no markers",
			content: "public class Test {\n" +
				"    private String name;\n" +
				"}",
			filePath: "/test/file.apex",
			expected: []spExpectedMarker{},
		},
		{
			name:     "should handle complex rule selectors with special characters",
			content:  "// code-analyzer-suppress(eslint:(3,4))",
			filePath: "/test/file.js",
			expected: []spExpectedMarker{{"", "eslint:(3,4)", 0}},
		},
		{
			name: "should be case-insensitive for marker names",
			content: "// Code-Analyzer-Suppress(pmd)\n" +
				"// CODE-ANALYZER-UNSUPPRESS(pmd)\n" +
				"// code-ANALYZER-suppress(eslint)",
			filePath: "/test/file.js",
			expected: []spExpectedMarker{
				{SuppressionMarkerSuppress, "pmd", 1},
				{SuppressionMarkerUnsuppress, "pmd", 2},
				{SuppressionMarkerSuppress, "eslint", 3},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			markers := ParseSuppressionMarkers(tt.content, tt.filePath, nil)
			if len(markers) != len(tt.expected) {
				t.Fatalf("expected %d markers, got %d: %+v", len(tt.expected), len(markers), markers)
			}
			for i, expected := range tt.expected {
				marker := markers[i]
				if expected.markerType != "" && marker.Type != expected.markerType {
					t.Errorf("marker %d: expected type %q, got %q", i, expected.markerType, marker.Type)
				}
				if marker.RuleSelectorString != expected.ruleSelectorString {
					t.Errorf("marker %d: expected ruleSelectorString %q, got %q", i, expected.ruleSelectorString, marker.RuleSelectorString)
				}
				if expected.lineNumber != 0 && marker.LineNumber != expected.lineNumber {
					t.Errorf("marker %d: expected lineNumber %d, got %d", i, expected.lineNumber, marker.LineNumber)
				}
				if marker.RuleSelector == nil {
					t.Errorf("marker %d: expected a rule selector", i)
				}
			}
		})
	}
}

func TestSuppressionParserBuildSuppressionRanges(t *testing.T) {
	suppress, unsuppress := SuppressionMarkerSuppress, SuppressionMarkerUnsuppress

	t.Run("should create suppression and unsuppression ranges", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "pmd", 5),
			spMarker(t, unsuppress, "pmd", 10),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.apex")
		spExpectRangeCount(t, ranges, 2)
		spExpectRange(t, ranges, 0, spExpectedRange{5, intp(9), "pmd", true})
		spExpectRange(t, ranges, 1, spExpectedRange{10, nil, "pmd", false})
	})

	t.Run("should create range to end of file when no unsuppress", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "all", 3),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.js")
		spExpectRangeCount(t, ranges, 1)
		spExpectRange(t, ranges, 0, spExpectedRange{3, nil, "all", true})
	})

	t.Run("should handle multiple suppress/unsuppress pairs for same rule", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "pmd", 5),
			spMarker(t, unsuppress, "pmd", 10),
			spMarker(t, suppress, "pmd", 15),
			spMarker(t, unsuppress, "pmd", 20),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.apex")
		spExpectRangeCount(t, ranges, 4)
		spExpectRange(t, ranges, 0, spExpectedRange{5, intp(9), "pmd", true})
		spExpectRange(t, ranges, 1, spExpectedRange{10, intp(14), "pmd", false})
		spExpectRange(t, ranges, 2, spExpectedRange{15, intp(19), "pmd", true})
		spExpectRange(t, ranges, 3, spExpectedRange{20, nil, "pmd", false})
	})

	t.Run("should handle different rule selectors independently", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "pmd", 5),
			spMarker(t, suppress, "eslint", 7),
			spMarker(t, unsuppress, "pmd", 10),
			spMarker(t, unsuppress, "eslint", 12),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.js")
		spExpectRangeCount(t, ranges, 4)
		spExpectRange(t, ranges, 0, spExpectedRange{5, intp(9), "pmd", true})
		spExpectRange(t, ranges, 1, spExpectedRange{7, intp(11), "eslint", true})
		spExpectRange(t, ranges, 2, spExpectedRange{10, nil, "pmd", false})
		spExpectRange(t, ranges, 3, spExpectedRange{12, nil, "eslint", false})
	})

	t.Run("should handle unsuppress without matching suppress", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, unsuppress, "pmd", 5),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.apex")
		spExpectRangeCount(t, ranges, 1)
		spExpectRange(t, ranges, 0, spExpectedRange{5, nil, "pmd", false})
	})

	t.Run("should handle nested suppress markers (second suppress is no-op)", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "all", 5),
			spMarker(t, suppress, "all", 7),
			spMarker(t, unsuppress, "all", 10),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.js")
		spExpectRangeCount(t, ranges, 2)
		spExpectRange(t, ranges, 0, spExpectedRange{5, intp(9), "all", true})
		spExpectRange(t, ranges, 1, spExpectedRange{10, nil, "all", false})
	})

	t.Run("should create unsuppression range when closing broader suppress (exception behavior)", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "all", 1),
			spMarker(t, suppress, "pmd:UnusedMethod", 5),
			spMarker(t, unsuppress, "pmd:UnusedMethod", 10),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.apex")
		spExpectRangeCount(t, ranges, 3)
		sort.SliceStable(ranges, func(i, j int) bool { return ranges[i].StartLine < ranges[j].StartLine })
		spExpectRange(t, ranges, 0, spExpectedRange{1, nil, "all", true})
		spExpectRange(t, ranges, 1, spExpectedRange{5, intp(9), "pmd:UnusedMethod", true})
		spExpectRange(t, ranges, 2, spExpectedRange{10, nil, "pmd:UnusedMethod", false})
	})

	t.Run("should handle empty markers array", func(t *testing.T) {
		ranges := BuildSuppressionRanges([]SuppressionMarker{}, "/test/file.js")
		spExpectRangeCount(t, ranges, 0)
	})

	t.Run("should handle unsuppress(engine) ending suppress(engine:rule)", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "eslint:no-unused-vars", 2),
			spMarker(t, unsuppress, "eslint", 5),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.js")
		spExpectRangeCount(t, ranges, 2)
		spExpectRange(t, ranges, 0, spExpectedRange{2, intp(4), "eslint:no-unused-vars", true})
		spExpectRange(t, ranges, 1, spExpectedRange{5, nil, "eslint", false})
	})

	t.Run("should handle suppress(engine) closing unsuppress(engine:rule)", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, unsuppress, "eslint:no-unused-vars", 2),
			spMarker(t, suppress, "eslint", 5),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.js")
		spExpectRangeCount(t, ranges, 2)
		spExpectRange(t, ranges, 0, spExpectedRange{2, intp(4), "eslint:no-unused-vars", false})
		spExpectRange(t, ranges, 1, spExpectedRange{5, nil, "eslint", true})
	})

	t.Run("should handle suppress(engine) closing unsuppress(engine:(severity))", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "all", 2),
			spMarker(t, unsuppress, "eslint:(3)", 5),
			spMarker(t, suppress, "eslint", 10),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.js")
		spExpectRangeCount(t, ranges, 3)

		allRanges := spFilterRanges(ranges, "all")
		spExpectRangeCount(t, allRanges, 1)
		spExpectRange(t, allRanges, 0, spExpectedRange{2, nil, "all", true})

		eslintSeverityRanges := spFilterRanges(ranges, "eslint:(3)")
		spExpectRangeCount(t, eslintSeverityRanges, 1)
		spExpectRange(t, eslintSeverityRanges, 0, spExpectedRange{5, intp(9), "eslint:(3)", false})

		eslintRanges := spFilterRanges(ranges, "eslint")
		spExpectRangeCount(t, eslintRanges, 1)
		spExpectRange(t, eslintRanges, 0, spExpectedRange{10, nil, "eslint", true})
	})

	t.Run("should handle complex XML example from spec with hierarchical suppressions", func(t *testing.T) {
		markers := []SuppressionMarker{
			spMarker(t, suppress, "all", 2),
			spMarker(t, unsuppress, "regex:AvoidOldSalesforceApiVersions", 4),
			spMarker(t, suppress, "regex", 6),
			spMarker(t, unsuppress, "all", 12),
		}
		ranges := BuildSuppressionRanges(markers, "/test/file.xml")
		if len(ranges) < 3 {
			t.Fatalf("expected at least 3 ranges, got %d", len(ranges))
		}

		allRanges := spFilterRanges(ranges, "all")
		spExpectContainsRange(t, allRanges, spExpectedRange{2, intp(11), "all", true})
		spExpectContainsRange(t, allRanges, spExpectedRange{12, nil, "all", false})

		regexAvoidRanges := spFilterRanges(ranges, "regex:AvoidOldSalesforceApiVersions")
		spExpectContainsRange(t, regexAvoidRanges, spExpectedRange{4, intp(5), "regex:AvoidOldSalesforceApiVersions", false})

		regexRanges := spFilterRanges(ranges, "regex")
		spExpectContainsRange(t, regexRanges, spExpectedRange{6, intp(11), "regex", true})
	})
}

func TestSuppressionParserParseFileSuppressions(t *testing.T) {
	t.Run("should parse complete file with suppressions", func(t *testing.T) {
		content := "public class Test {\n" +
			"    // code-analyzer-suppress(pmd:ApexCrudViolation)\n" +
			"    public List<SObject> load(Set<Id> accountIds) {\n" +
			"        List<Contact> contacts = [SELECT Id FROM Contact];\n" +
			"        // code-analyzer-unsuppress(pmd:ApexCrudViolation)\n" +
			"        return contacts;\n" +
			"    }\n" +
			"}"
		filePath := "/test/file.apex"
		fileSuppressions := ParseFileSuppressions(content, filePath, nil)
		if fileSuppressions.FilePath != filePath {
			t.Errorf("expected filePath %q, got %q", filePath, fileSuppressions.FilePath)
		}
		spExpectRangeCount(t, fileSuppressions.Ranges, 2)
		spExpectRange(t, fileSuppressions.Ranges, 0, spExpectedRange{2, intp(4), "pmd:ApexCrudViolation", true})
		spExpectRange(t, fileSuppressions.Ranges, 1, spExpectedRange{5, nil, "pmd:ApexCrudViolation", false})
	})

	t.Run("should handle file with no suppressions", func(t *testing.T) {
		content := "public class Test {\n" +
			"    private String name;\n" +
			"}"
		filePath := "/test/file.apex"
		fileSuppressions := ParseFileSuppressions(content, filePath, nil)
		if fileSuppressions.FilePath != filePath {
			t.Errorf("expected filePath %q, got %q", filePath, fileSuppressions.FilePath)
		}
		spExpectRangeCount(t, fileSuppressions.Ranges, 0)
	})
}
