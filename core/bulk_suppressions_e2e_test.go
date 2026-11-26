package core

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/bulk-suppressions-e2e.test.ts.  These tests run
// the stub engines with the YAML configuration and files of
// test/test-data/bulk-suppressions-workspace.

func bsBulkWorkspaceDir() string {
	return filepath.Join(testDir, "test-data", "bulk-suppressions-workspace")
}

func bsBulkWorkspaceFile(segments ...string) string {
	return filepath.Join(append([]string{bsBulkWorkspaceDir()}, segments...)...)
}

// bsNewBulkAnalyzer returns a CodeAnalyzer for config with the stub engines
// added.
func bsNewBulkAnalyzer(t *testing.T, config *CodeAnalyzerConfig) (*CodeAnalyzer, *stubEnginePlugin) {
	t.Helper()
	analyzer := NewCodeAnalyzerWithFileSystem(config, newFakeFileSystem())
	plugin := newStubEnginePlugin()
	mustNoErr(t, analyzer.AddEnginePlugin(context.Background(), plugin))
	return analyzer, plugin
}

func bsBulkConfigFromFile(t *testing.T) *CodeAnalyzerConfig {
	t.Helper()
	config, err := ConfigFromFile(bsBulkWorkspaceFile("code-analyzer.yml"))
	mustNoErr(t, err)
	return config
}

// bsStub1RuleAViolations returns stub1RuleA violations at the given lines of
// a file, with the messages "Violation 1", "Violation 2" and so on.
func bsStub1RuleAViolations(file string, lines ...int) []engineapi.Violation {
	violations := make([]engineapi.Violation, len(lines))
	for i, line := range lines {
		violations[i] = bsLineViolation("stub1RuleA", fmt.Sprintf("Violation %d", i+1), file, line)
	}
	return violations
}

func bsExpectSingleViolation(t *testing.T, violations []*Violation, wantFile string, wantLine int) {
	t.Helper()
	if len(violations) != 1 {
		t.Fatalf("violations = %d, want 1", len(violations))
	}
	location := violations[0].PrimaryLocation()
	if wantFile != "" && location.File() != wantFile {
		t.Errorf("file = %q, want %q", location.File(), wantFile)
	}
	if line := *location.StartLine(); line != wantLine {
		t.Errorf("start line = %d, want %d", line, wantLine)
	}
}

func TestBulkSuppressionsE2EFileLevel(t *testing.T) {
	t.Run("should suppress violations up to quota limit for specific file", func(t *testing.T) {
		// The configuration suppresses 2 violations in file1.js.
		analyzer, plugin := bsNewBulkAnalyzer(t, bsBulkConfigFromFile(t))
		file1 := bsBulkWorkspaceFile("file1.js")
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
			Violations: bsStub1RuleAViolations(file1, 3, 6, 10),
		}

		results := bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{file1}, nil)

		bsExpectSingleViolation(t, results.Violations(), "", 10)
	})

	t.Run("should suppress all violations with null quota limit", func(t *testing.T) {
		// The configuration suppresses all violations in file2.js.
		analyzer, plugin := bsNewBulkAnalyzer(t, bsBulkConfigFromFile(t))
		file2 := bsBulkWorkspaceFile("file2.js")
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
			Violations: bsStub1RuleAViolations(file2, 3),
		}

		results := bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{file2}, nil)

		if count := len(results.Violations()); count != 0 {
			t.Errorf("violations = %d, want 0", count)
		}
	})
}

func TestBulkSuppressionsE2EFolderLevelWithSharedQuota(t *testing.T) {
	t.Run("should share quota across all files in folder", func(t *testing.T) {
		// The configuration suppresses 2 violations in all of src/controllers/.
		analyzer, plugin := bsNewBulkAnalyzer(t, bsBulkConfigFromFile(t))
		controller1 := bsBulkWorkspaceFile("src", "controllers", "controller1.js")
		controller2 := bsBulkWorkspaceFile("src", "controllers", "controller2.js")
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
			Violations: []engineapi.Violation{
				bsLineViolation("stub1RuleA", "Violation in controller1 line 3", controller1, 3),
				bsLineViolation("stub1RuleA", "Violation in controller1 line 6", controller1, 6),
				bsLineViolation("stub1RuleA", "Violation in controller2 line 3", controller2, 3),
			},
		}

		// The workspace is the whole folder so that its root is the folder
		// the configuration's paths are relative to.
		results := bsRunSelectors(t, analyzer, []string{"stubEngine1"},
			[]string{bsBulkWorkspaceDir()}, []string{controller1, controller2})

		bsExpectSingleViolation(t, results.Violations(), controller2, 3)
	})
}

func TestBulkSuppressionsE2EMultipleRulesWithDuplicateSelectors(t *testing.T) {
	t.Run("should give each array entry independent quota", func(t *testing.T) {
		config, err := ConfigFromObject(engineapi.ObjectOf(
			"suppressions", engineapi.ObjectOf(
				"disable_suppressions", false,
				"file1.js", []any{
					engineapi.ObjectOf("rule_selector", "all", "max_suppressed_violations", float64(2)),
					engineapi.ObjectOf("rule_selector", "all", "max_suppressed_violations", float64(1)),
				},
			),
			"log_level", "error",
		), "")
		mustNoErr(t, err)
		analyzer, plugin := bsNewBulkAnalyzer(t, config)
		file1 := bsBulkWorkspaceFile("file1.js")
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
			Violations: bsStub1RuleAViolations(file1, 3, 6, 10, 11),
		}

		results := bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{file1}, nil)

		bsExpectSingleViolation(t, results.Violations(), "", 11)
	})
}

func TestBulkSuppressionsE2EWorkspaceRootPathResolution(t *testing.T) {
	t.Run("should resolve paths relative to workspace root, not config file location", func(t *testing.T) {
		analyzer, plugin := bsNewBulkAnalyzer(t, bsBulkConfigFromFile(t))
		file1 := bsBulkWorkspaceFile("file1.js")
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
			Violations: []engineapi.Violation{bsLineViolation("stub1RuleA", "Violation", file1, 3)},
		}

		results := bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{file1}, nil)

		if count := len(results.Violations()); count != 0 {
			t.Errorf("violations = %d, want 0", count)
		}
	})
}

func TestBulkSuppressionsE2EWithSuppressionsDisabled(t *testing.T) {
	t.Run("should not suppress any violations when disable_suppressions is true", func(t *testing.T) {
		config, err := ConfigFromObject(engineapi.ObjectOf(
			"suppressions", engineapi.ObjectOf(
				"disable_suppressions", true,
				"file1.js", []any{
					engineapi.ObjectOf("rule_selector", "all", "max_suppressed_violations", nil),
				},
			),
			"log_level", "error",
		), "")
		mustNoErr(t, err)
		analyzer, plugin := bsNewBulkAnalyzer(t, config)
		file1 := bsBulkWorkspaceFile("file1.js")
		plugin.getCreatedEngine("stubEngine1").(*stubEngine1).resultsToReturn = engineapi.EngineRunResults{
			Violations: []engineapi.Violation{bsLineViolation("stub1RuleA", "Violation", file1, 3)},
		}

		results := bsRunSelectors(t, analyzer, []string{"stubEngine1"}, []string{file1}, nil)

		if count := len(results.Violations()); count != 1 {
			t.Errorf("violations = %d, want 1", count)
		}
	})
}
