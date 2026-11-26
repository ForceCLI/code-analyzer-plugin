package core

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/suppressions/bulk-suppression-processor.test.ts.

// bsTestAbsolutePath joins segments under the root of the file system: C:\
// on Windows and / elsewhere.
func bsTestAbsolutePath(segments ...string) string {
	root := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	return filepath.Join(append([]string{root}, segments...)...)
}

// bsRule returns a rule with the given severity and tags, like upstream's
// MockRule.
func bsRule(engineName, ruleName string, severity SeverityLevel, tags ...string) *Rule {
	if tags == nil {
		tags = []string{}
	}
	return NewRule(engineName, engineapi.RuleDescription{
		Name:          ruleName,
		SeverityLevel: severity,
		Tags:          tags,
		Description:   "Mock rule",
		ResourceURLs:  []string{},
	})
}

// bsViolation returns a violation with a single location, like upstream's
// MockViolation with a MockCodeLocation(file, startLine, startColumn,
// endLine, endColumn).  An empty file gives a location with no file.
func bsViolation(rule *Rule, message, file string, startLine, startColumn, endLine, endColumn int) *Violation {
	return &Violation{
		rule:    rule,
		message: message,
		codeLocations: []CodeLocation{{
			file:        file,
			startLine:   intp(startLine),
			startColumn: intp(startColumn),
			endLine:     intp(endLine),
			endColumn:   intp(endColumn),
		}},
		resourceURLs: []string{},
		fixes:        []Fix{},
		suggestions:  []Suggestion{},
	}
}

func bsMax(n float64) *float64 { return &n }

// bsUnusedMethod returns a pmd:UnusedMethod violation of High severity.
func bsUnusedMethod(message, file string, line int) *Violation {
	return bsViolation(bsRule("pmd", "UnusedMethod", SeverityHigh), message, file, line, 1, line, 20)
}

type bsProcessorCase struct {
	name             string
	violations       []*Violation
	config           []BulkSuppressionEntry
	presetQuotas     map[string]int
	wantSuppressed   int
	wantUnsuppressed int
	check            func(t *testing.T, result BulkSuppressionResult, quotas *BulkSuppressionQuotas)
}

func bsRunProcessorCases(t *testing.T, workspaceRoot string, cases []bsProcessorCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quotas := NewBulkSuppressionQuotas()
			for key, count := range tc.presetQuotas {
				quotas.counts[key] = count
			}
			violations := tc.violations
			if violations == nil {
				violations = []*Violation{}
			}
			result := ApplyBulkSuppressions(violations, tc.config, quotas, workspaceRoot)
			if result.SuppressedCount != tc.wantSuppressed {
				t.Errorf("suppressed count = %d, want %d", result.SuppressedCount, tc.wantSuppressed)
			}
			if len(result.UnsuppressedViolations) != tc.wantUnsuppressed {
				t.Errorf("unsuppressed violations = %d, want %d", len(result.UnsuppressedViolations), tc.wantUnsuppressed)
			}
			if tc.check != nil {
				tc.check(t, result, quotas)
			}
		})
	}
}

func bsExpectQuota(t *testing.T, quotas *BulkSuppressionQuotas, key string, want int) {
	t.Helper()
	got, ok := quotas.counts[key]
	if !ok {
		t.Errorf("quota %q is undefined, want %d", key, want)
		return
	}
	if got != want {
		t.Errorf("quota %q = %d, want %d", key, got, want)
	}
}

func bsExpectQuotaUndefined(t *testing.T, quotas *BulkSuppressionQuotas, key string) {
	t.Helper()
	if got, ok := quotas.counts[key]; ok {
		t.Errorf("quota %q = %d, want undefined", key, got)
	}
}

var bsProcessorWorkspaceRoot = bsTestAbsolutePath("workspace")

func bsWorkspaceFile(segments ...string) string {
	return filepath.Join(append([]string{bsProcessorWorkspaceRoot}, segments...)...)
}

func TestBulkSuppressionProcessorBasicSuppressionScenarios(t *testing.T) {
	file1 := bsWorkspaceFile("src", "file1.apex")
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should suppress violations matching rule selector with no quota limit",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
				bsUnusedMethod("Unused method", file1, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd:UnusedMethod"},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 0,
			check: func(t *testing.T, _ BulkSuppressionResult, quotas *BulkSuppressionQuotas) {
				bsExpectQuota(t, quotas, "src/file1.apex|0|pmd:UnusedMethod", 2)
			},
		},
		{
			name: "should suppress violations up to quota limit",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
				bsUnusedMethod("Unused method", file1, 20),
				bsUnusedMethod("Unused method", file1, 30),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd:UnusedMethod", MaxSuppressedViolations: bsMax(2)},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, quotas *BulkSuppressionQuotas) {
				if line := *result.UnsuppressedViolations[0].PrimaryLocation().StartLine(); line != 30 {
					t.Errorf("unsuppressed start line = %d, want 30", line)
				}
				bsExpectQuota(t, quotas, "src/file1.apex|0|pmd:UnusedMethod", 2)
			},
		},
		{
			name: "should not suppress violations when quota is already exhausted",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd:UnusedMethod", MaxSuppressedViolations: bsMax(1)},
			}}},
			presetQuotas:     map[string]int{"src/file1.apex|0|pmd:UnusedMethod": 1},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
			check: func(t *testing.T, _ BulkSuppressionResult, quotas *BulkSuppressionQuotas) {
				bsExpectQuota(t, quotas, "src/file1.apex|0|pmd:UnusedMethod", 1)
			},
		},
		{
			name: "should not suppress violations that do not match rule selector",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
				bsViolation(bsRule("eslint", "no-unused-vars", SeverityHigh), "Unused variable", file1, 20, 1, 20, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd:UnusedMethod"},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, _ *BulkSuppressionQuotas) {
				if engine := result.UnsuppressedViolations[0].Rule().EngineName(); engine != "eslint" {
					t.Errorf("unsuppressed engine = %q, want eslint", engine)
				}
			},
		},
	})
}

func TestBulkSuppressionProcessorFilePathMatching(t *testing.T) {
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should match violations in exact file path",
			violations: []*Violation{
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "file1.apex"), 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
		},
		{
			name: "should match violations in folder path",
			violations: []*Violation{
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "folder", "file1.apex"), 10),
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "folder", "file2.apex"), 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/folder", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 0,
		},
		{
			name: "should not match violations outside the configured path",
			violations: []*Violation{
				bsUnusedMethod("Unused method", bsWorkspaceFile("other", "file1.apex"), 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/folder", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
		},
		{
			name: "should support absolute paths in config",
			violations: []*Violation{
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "file1.apex"), 10),
			},
			config: []BulkSuppressionEntry{{Path: bsWorkspaceFile("src", "file1.apex"), Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
		},
	})
}

func TestBulkSuppressionProcessorRuleSelectorMatching(t *testing.T) {
	file1 := bsWorkspaceFile("src", "file1.apex")
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should match violations by engine name",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
				bsViolation(bsRule("eslint", "no-unused-vars", SeverityHigh), "Unused variable", file1, 20, 1, 20, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, _ *BulkSuppressionQuotas) {
				if engine := result.UnsuppressedViolations[0].Rule().EngineName(); engine != "eslint" {
					t.Errorf("unsuppressed engine = %q, want eslint", engine)
				}
			},
		},
		{
			name: "should match violations by engine:rule",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
				bsViolation(bsRule("pmd", "UnusedVariable", SeverityHigh), "Unused variable", file1, 20, 1, 20, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd:UnusedMethod"},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, _ *BulkSuppressionQuotas) {
				if name := result.UnsuppressedViolations[0].Rule().Name(); name != "UnusedVariable" {
					t.Errorf("unsuppressed rule = %q, want UnusedVariable", name)
				}
			},
		},
		{
			name: "should match violations by severity level",
			violations: []*Violation{
				bsViolation(bsRule("pmd", "Rule1", SeverityHigh), "High severity", file1, 10, 1, 10, 20),
				bsViolation(bsRule("pmd", "Rule2", SeverityModerate), "Moderate severity", file1, 20, 1, 20, 20),
				bsViolation(bsRule("pmd", "Rule3", SeverityLow), "Low severity", file1, 30, 1, 30, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "3,4"},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, _ *BulkSuppressionQuotas) {
				if severity := result.UnsuppressedViolations[0].Rule().SeverityLevel(); severity != SeverityHigh {
					t.Errorf("unsuppressed severity = %v, want High", severity)
				}
			},
		},
		{
			name: "should match violations by tag",
			violations: []*Violation{
				bsViolation(bsRule("pmd", "Rule1", SeverityHigh, "Recommended"), "Tagged violation", file1, 10, 1, 10, 20),
				bsViolation(bsRule("pmd", "Rule2", SeverityHigh, "Security"), "Security violation", file1, 20, 1, 20, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "Recommended"},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, _ *BulkSuppressionQuotas) {
				if tags := result.UnsuppressedViolations[0].Rule().Tags(); !containsStr(tags, "Security") {
					t.Errorf("unsuppressed tags = %v, want them to contain Security", tags)
				}
			},
		},
	})
}

func TestBulkSuppressionProcessorMultipleRulesPerFile(t *testing.T) {
	file1 := bsWorkspaceFile("src", "file1.apex")
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should apply multiple rules to the same file",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
				bsViolation(bsRule("eslint", "no-unused-vars", SeverityHigh), "Unused variable", file1, 20, 1, 20, 20),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
				{RuleSelector: "eslint"},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 0,
		},
		{
			name: "should apply first matching rule when multiple rules match",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd", MaxSuppressedViolations: bsMax(1)},
				{RuleSelector: "pmd:UnusedMethod", MaxSuppressedViolations: bsMax(1)},
			}}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
			check: func(t *testing.T, _ BulkSuppressionResult, quotas *BulkSuppressionQuotas) {
				bsExpectQuota(t, quotas, "src/file1.apex|0|pmd", 1)
				bsExpectQuotaUndefined(t, quotas, "src/file1.apex|1|pmd:UnusedMethod")
			},
		},
	})
}

func TestBulkSuppressionProcessorDeterministicOrdering(t *testing.T) {
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should process violations in deterministic order (file, then line)",
			violations: []*Violation{
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "file2.apex"), 10),
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "file1.apex"), 20),
				bsUnusedMethod("Unused method", bsWorkspaceFile("src", "file1.apex"), 10),
			},
			config: []BulkSuppressionEntry{{Path: "src", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd", MaxSuppressedViolations: bsMax(2)},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, _ *BulkSuppressionQuotas) {
				want := bsWorkspaceFile("src", "file2.apex")
				if file := result.UnsuppressedViolations[0].PrimaryLocation().File(); file != want {
					t.Errorf("unsuppressed file = %q, want %q", file, want)
				}
			},
		},
	})
}

func TestBulkSuppressionProcessorQuotaTrackingAcrossEngines(t *testing.T) {
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should share quota across multiple files in same folder",
			violations: []*Violation{
				bsUnusedMethod("Unused method in file1", bsWorkspaceFile("src", "controllers", "file1.apex"), 10),
				bsUnusedMethod("Unused method in file2", bsWorkspaceFile("src", "controllers", "file2.apex"), 20),
				bsUnusedMethod("Unused method in file3", bsWorkspaceFile("src", "controllers", "file3.apex"), 30),
			},
			config: []BulkSuppressionEntry{{Path: "src/controllers", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd:UnusedMethod", MaxSuppressedViolations: bsMax(2)},
			}}},
			wantSuppressed:   2,
			wantUnsuppressed: 1,
			check: func(t *testing.T, result BulkSuppressionResult, quotas *BulkSuppressionQuotas) {
				want := bsWorkspaceFile("src", "controllers", "file3.apex")
				if file := result.UnsuppressedViolations[0].PrimaryLocation().File(); file != want {
					t.Errorf("unsuppressed file = %q, want %q", file, want)
				}
				bsExpectQuota(t, quotas, "src/controllers|0|pmd:UnusedMethod", 2)
			},
		},
	})

	t.Run("should maintain quota state across multiple calls", func(t *testing.T) {
		file1 := bsWorkspaceFile("src", "file1.apex")
		config := []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
			{RuleSelector: "pmd:UnusedMethod", MaxSuppressedViolations: bsMax(1)},
		}}}
		quotas := NewBulkSuppressionQuotas()

		result1 := ApplyBulkSuppressions([]*Violation{bsUnusedMethod("Unused method", file1, 10)}, config, quotas, bsProcessorWorkspaceRoot)
		if result1.SuppressedCount != 1 {
			t.Errorf("first call suppressed count = %d, want 1", result1.SuppressedCount)
		}
		bsExpectQuota(t, quotas, "src/file1.apex|0|pmd:UnusedMethod", 1)

		result2 := ApplyBulkSuppressions([]*Violation{bsUnusedMethod("Unused method", file1, 20)}, config, quotas, bsProcessorWorkspaceRoot)
		if result2.SuppressedCount != 0 {
			t.Errorf("second call suppressed count = %d, want 0", result2.SuppressedCount)
		}
		if len(result2.UnsuppressedViolations) != 1 {
			t.Errorf("second call unsuppressed violations = %d, want 1", len(result2.UnsuppressedViolations))
		}
	})
}

func TestBulkSuppressionProcessorEdgeCases(t *testing.T) {
	file1 := bsWorkspaceFile("src", "file1.apex")
	bsRunProcessorCases(t, bsProcessorWorkspaceRoot, []bsProcessorCase{
		{
			name: "should return all violations when bulkConfig is empty",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
			},
			config:           []BulkSuppressionEntry{},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
		},
		{
			name: "should return early when violations array is empty",
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   0,
			wantUnsuppressed: 0,
		},
		{
			name: "should skip violations without file path",
			violations: []*Violation{
				bsUnusedMethod("Unused method", "", 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd"},
			}}},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
		},
		{
			name: "should handle invalid rule selector gracefully",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "invalid:::selector"},
			}}},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
		},
		{
			name: "should handle max_suppressed_violations of 0",
			violations: []*Violation{
				bsUnusedMethod("Unused method", file1, 10),
			},
			config: []BulkSuppressionEntry{{Path: "src/file1.apex", Rules: []BulkSuppressionRule{
				{RuleSelector: "pmd", MaxSuppressedViolations: bsMax(0)},
			}}},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
		},
	})
}
