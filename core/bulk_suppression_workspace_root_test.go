package core

import (
	"fmt"
	"path/filepath"
	"testing"
)

// Ported from upstream test/suppressions/bulk-suppression-workspace-root.test.ts.
// Upstream calls these "Bug #2" tests: bulk suppression paths are resolved
// against the workspace root, as ignores are, and not against the folder of
// the configuration file.

// bsWorkspaceRootRule is upstream's mockRule: eslint:no-console, Moderate,
// tagged Recommended.
func bsWorkspaceRootRule() *Rule {
	return bsRule("eslint", "no-console", SeverityModerate, "Recommended")
}

func bsWorkspaceRootViolation(message, file string, line int) *Violation {
	return bsViolation(bsWorkspaceRootRule(), message, file, line, 1, line, 20)
}

func TestBulkSuppressionWorkspaceRoot(t *testing.T) {
	type rootCase struct {
		name             string
		workspaceRoot    string
		violations       func(root string) []*Violation
		config           []BulkSuppressionEntry
		wantSuppressed   int
		wantUnsuppressed int
	}
	eslintAll := func(max float64) []BulkSuppressionRule {
		return []BulkSuppressionRule{{RuleSelector: "eslint:all", MaxSuppressedViolations: bsMax(max)}}
	}
	cases := []rootCase{
		{
			name:          "BUG #2: Paths in config are resolved relative to WORKSPACE ROOT, not config file location",
			workspaceRoot: bsTestAbsolutePath("Users", "user", "workspace", "dreamhouse"),
			violations: func(root string) []*Violation {
				return []*Violation{bsWorkspaceRootViolation("Unexpected console statement",
					filepath.Join(root, "force-app", "main", "default", "react-components", "utils.js"), 10)}
			},
			config:           []BulkSuppressionEntry{{Path: "force-app/main/default/react-components/utils.js", Rules: eslintAll(3)}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
		},
		{
			name:          "BUG #2: Same directory level - workspace root equals config directory (worked before bug fix)",
			workspaceRoot: bsTestAbsolutePath("Users", "user", "workspace", "project"),
			violations: func(root string) []*Violation {
				return []*Violation{bsWorkspaceRootViolation("Unexpected console statement", filepath.Join(root, "utils.js"), 10)}
			},
			config:           []BulkSuppressionEntry{{Path: "utils.js", Rules: eslintAll(3)}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
		},
		{
			name:          "BUG #2: Config in subdirectory with WRONG path (relative to config root) does NOT suppress",
			workspaceRoot: filepath.Join(string(filepath.Separator), "Users", "user", "workspace", "dreamhouse"),
			violations: func(root string) []*Violation {
				return []*Violation{bsWorkspaceRootViolation("Unexpected console statement",
					filepath.Join(root, "force-app", "main", "default", "react-components", "utils.js"), 10)}
			},
			config:           []BulkSuppressionEntry{{Path: "utils.js", Rules: eslintAll(3)}},
			wantSuppressed:   0,
			wantUnsuppressed: 1,
		},
		{
			name:          "BUG #2: Multiple files at different levels all resolve correctly from workspace root",
			workspaceRoot: bsTestAbsolutePath("workspace", "project"),
			violations: func(root string) []*Violation {
				return []*Violation{
					bsWorkspaceRootViolation("Console in nested file", filepath.Join(root, "src", "utils.js"), 10),
					bsWorkspaceRootViolation("Console in deeper nested file", filepath.Join(root, "force-app", "main", "default", "lwc", "component.js"), 20),
					bsWorkspaceRootViolation("Console in root file", filepath.Join(root, "index.js"), 30),
				}
			},
			config: []BulkSuppressionEntry{
				{Path: "src/utils.js", Rules: eslintAll(1)},
				{Path: "force-app/main/default/lwc/component.js", Rules: eslintAll(1)},
				{Path: "index.js", Rules: eslintAll(1)},
			},
			wantSuppressed:   3,
			wantUnsuppressed: 0,
		},
		{
			name:          "BUG #2: Folder-level suppression from workspace root matches nested files",
			workspaceRoot: bsTestAbsolutePath("workspace", "project"),
			violations: func(root string) []*Violation {
				return []*Violation{
					bsWorkspaceRootViolation("Console", filepath.Join(root, "src", "utils", "helper.js"), 10),
					bsWorkspaceRootViolation("Console", filepath.Join(root, "src", "utils", "formatter.js"), 20),
				}
			},
			config:           []BulkSuppressionEntry{{Path: "src/utils/", Rules: eslintAll(10)}},
			wantSuppressed:   2,
			wantUnsuppressed: 0,
		},
		{
			name:          "Config paths can be relative to workspace root (recommended)",
			workspaceRoot: bsTestAbsolutePath("workspace", "project"),
			violations: func(root string) []*Violation {
				return []*Violation{bsWorkspaceRootViolation("Console", filepath.Join(root, "src", "file.js"), 10)}
			},
			config:           []BulkSuppressionEntry{{Path: "src/file.js", Rules: eslintAll(1)}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
		},
		{
			name:          "BUG #2: Path resolution consistent with ignores feature behavior",
			workspaceRoot: bsTestAbsolutePath("Users", "user", "dreamhouse"),
			violations: func(root string) []*Violation {
				return []*Violation{bsWorkspaceRootViolation("Console", filepath.Join(root, "force-app", "main", "default", "utils.js"), 10)}
			},
			config:           []BulkSuppressionEntry{{Path: "force-app/main/default/utils.js", Rules: eslintAll(1)}},
			wantSuppressed:   1,
			wantUnsuppressed: 0,
		},
		{
			// Each entry of a path's array has its own quota, even when two
			// entries have the same rule selector.
			name:          "Duplicate rule selectors have independent quotas",
			workspaceRoot: bsTestAbsolutePath("Users", "user", "workspace"),
			violations: func(root string) []*Violation {
				file := filepath.Join(root, "force-app", "utils.js")
				violations := []*Violation{}
				for i := 1; i <= 6; i++ {
					violations = append(violations, bsViolation(bsWorkspaceRootRule(), fmt.Sprintf("Violation %d", i), file, i, 1, i, 10))
				}
				return violations
			},
			config: []BulkSuppressionEntry{{Path: "force-app/utils.js", Rules: []BulkSuppressionRule{
				{RuleSelector: "eslint:all", MaxSuppressedViolations: bsMax(3)},
				{RuleSelector: "eslint:all", MaxSuppressedViolations: bsMax(2)},
			}}},
			wantSuppressed:   5,
			wantUnsuppressed: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quotas := NewBulkSuppressionQuotas()
			result := ApplyBulkSuppressions(tc.violations(tc.workspaceRoot), tc.config, quotas, tc.workspaceRoot)
			if result.SuppressedCount != tc.wantSuppressed {
				t.Errorf("suppressed count = %d, want %d", result.SuppressedCount, tc.wantSuppressed)
			}
			if len(result.UnsuppressedViolations) != tc.wantUnsuppressed {
				t.Errorf("unsuppressed violations = %d, want %d", len(result.UnsuppressedViolations), tc.wantUnsuppressed)
			}
		})
	}
}
