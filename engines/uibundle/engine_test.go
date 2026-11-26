package uibundle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestGetName_returns_the_engine_name(t *testing.T) {
	if got := NewEngine().Name(); got != "uibundle" {
		t.Errorf("Name() = %q", got)
	}
}

func TestGetEngineVersion_outputs_something_resembling_a_semantic_version(t *testing.T) {
	version, err := NewEngine().EngineVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\d+\.\d+\.\d+.*`).MatchString(version) {
		t.Errorf("version %q", version)
	}
}

type goldRule struct {
	Name          string   `json:"name"`
	SeverityLevel int      `json:"severityLevel"`
	Tags          []string `json:"tags"`
	Description   string   `json:"description"`
	ResourceURLs  []string `json:"resourceUrls"`
}

func TestDescribeRules_returns_all_rules(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "uibundle-engine-goldfile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected []goldRule
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	rules, err := NewEngine().DescribeRules(context.Background(), engineapi.DescribeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != len(expected) {
		t.Fatalf("got %d rules, want %d", len(rules), len(expected))
	}
	for i, r := range rules {
		e := expected[i]
		if r.Name != e.Name || int(r.SeverityLevel) != e.SeverityLevel || r.Description != e.Description ||
			strings.Join(r.Tags, ",") != strings.Join(e.Tags, ",") || strings.Join(r.ResourceURLs, ",") != strings.Join(e.ResourceURLs, ",") ||
			r.ResourceURLs == nil {
			t.Errorf("rule %d = %+v, want %+v", i, r, e)
		}
	}
}

func TestRunRules_with_zero_rule_names_returns_zero_violations(t *testing.T) {
	results, _ := runEngine(t, nil, "testdata")
	if len(results.Violations) != 0 {
		t.Errorf("got %d violations", len(results.Violations))
	}
}

func TestRunRules_without_bundle_targets_returns_zero_violations_and_logs(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "README.md", "# not a bundle")
	results, events := runEngine(t, []string{"missing-sourcemap"}, tmp)
	if len(results.Violations) != 0 {
		t.Errorf("got %d violations", len(results.Violations))
	}
	want := engineapi.LogEvent{LogLevel: engineapi.LogLevelInfo, Message: getMessage("NoBundleTargetsFound", "uibundle")}
	if len(events) != 1 || events[0] != want {
		t.Errorf("events = %+v", events)
	}
}

func expectMissingSourcemapViolation(t *testing.T, root string) []engineapi.Violation {
	t.Helper()
	results, _ := runEngine(t, []string{"missing-sourcemap"}, root)
	if len(results.Violations) == 0 {
		t.Fatal("expected a violation")
	}
	if results.Violations[0].RuleName != "missing-sourcemap" {
		t.Errorf("rule %q", results.Violations[0].RuleName)
	}
	return results.Violations
}

func TestMissingSourcemap_without_adjacent_map_or_sourceMappingURL(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "ui-bundle.json", "{}")
	writeFile(t, tmp, "dist/main.js", "console.log(\"hello\");\n")
	v := expectMissingSourcemapViolation(t, tmp)[0]
	loc := v.CodeLocations[0]
	if !strings.Contains(loc.File, filepath.Join("dist", "main.js")) || loc.StartLine < 1 || loc.StartColumn < 1 {
		t.Errorf("location %+v", loc)
	}
}

func TestMissingSourcemap_cases_that_raise_a_violation(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{"sourceMappingURL points at a nonexistent .map file", map[string]string{
			"dist/main.js": "console.log(\"hello\");\n//# sourceMappingURL=nonexistent.map\n"}},
		{"sourceMappingURL is a remote HTTP URL", map[string]string{
			"dist/main.js": "console.log(\"hi\");\n//# sourceMappingURL=https://evil.example/fake.map\n"}},
		{"sourceMappingURL is an inline data URL", map[string]string{
			"dist/main.js": "console.log(\"ok\");\n//# sourceMappingURL=data:application/json;base64,eyJ2ZXJzaW9uIjozfQ==\n"}},
		{"sourceMappingURL points at a non-sourcemap file", map[string]string{
			"dist/main.js": "console.log(\"hi\");\n//# sourceMappingURL=../README.md\n",
			"README.md":    "# not a sourcemap\n"}},
		{"colocated .js.map is a directory", map[string]string{
			"dist/main.js":                 "console.log(\"hi\");\n",
			"dist/main.js.map/placeholder": "x"}},
		{"sourceMappingURL points outside distPath", map[string]string{
			"dist/main.js":   "console.log(\"hi\");\n//# sourceMappingURL=../planted.js.map\n",
			"planted.js.map": `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":""}`}},
		{"sourceMappingURL is a self-reference to the .js file", map[string]string{
			"dist/main.js": "console.log(\"hi\");\n//# sourceMappingURL=main.js\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "ui-bundle.json", "{}")
			for path, contents := range c.files {
				writeFile(t, tmp, path, contents)
			}
			expectMissingSourcemapViolation(t, tmp)
		})
	}
}

func TestMissingSourcemap_colocated_map_that_is_a_symlink_raises_a_violation(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "ui-bundle.json", "{}")
	writeFile(t, tmp, "dist/main.js", "console.log(\"hi\");\n")
	writeFile(t, tmp, "dist/real.js.map", `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":""}`)
	if err := os.Symlink(filepath.Join(tmp, "dist/real.js.map"), filepath.Join(tmp, "dist/main.js.map")); err != nil {
		t.Skip(err)
	}
	expectMissingSourcemapViolation(t, tmp)
}

func TestMissingSourcemap_cases_without_violation(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{"sourceMappingURL points at a real .js.map at a custom path", map[string]string{
			"dist/main.js":          "console.log(\"hi\");\n//# sourceMappingURL=elsewhere.js.map\n",
			"dist/elsewhere.js.map": `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":""}`}},
		{"co-located .js.map exists", map[string]string{
			"dist/main.js":     "console.log(\"hello\");\n//# sourceMappingURL=main.js.map\n",
			"dist/main.js.map": `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":""}`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "ui-bundle.json", "{}")
			for path, contents := range c.files {
				writeFile(t, tmp, path, contents)
			}
			results, _ := runEngine(t, []string{"missing-sourcemap"}, tmp)
			if len(results.Violations) != 0 {
				t.Errorf("violations %+v", results.Violations)
			}
		})
	}
}

func TestPerRuleViolationCases(t *testing.T) {
	cases := []struct {
		desc string
		rule string
		m    string
	}{
		{"path-leakage: absolute unix home path in sources[]", "path-leakage",
			`{"version":3,"sources":["/Users/attacker/src/main.js"],"names":[],"mappings":""}`},
		{"vlq-integrity: sourcemap JSON has no mappings field", "vlq-integrity",
			`{"version":3,"sources":["../src/main.js"],"names":[]}`},
		{"vlq-integrity: segment source index out of range", "vlq-integrity",
			`{"version":3,"sources":["../src/main.js"],"names":[],"mappings":"AICA"}`},
		{"invalid-source-references: sources[] entry does not exist on disk", "invalid-source-references",
			`{"version":3,"sources":["../src/missing.js"],"names":[],"mappings":""}`},
	}
	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "ui-bundle.json", "{}")
			writeFile(t, tmp, "dist/main.js", "x\n")
			writeFile(t, tmp, "dist/main.js.map", c.m)
			results, _ := runEngine(t, []string{c.rule}, tmp)
			matched := 0
			for _, v := range results.Violations {
				if v.RuleName == c.rule {
					matched++
				}
			}
			if matched == 0 {
				t.Error("no violation")
			}
		})
	}
}

func TestMissingSourcemap_flags_orphan_mjs_and_cjs_output(t *testing.T) {
	for _, ext := range []string{"mjs", "cjs"} {
		t.Run(ext, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "ui-bundle.json", "{}")
			writeFile(t, tmp, "dist/main."+ext, "export const x = 1;\n")
			v := expectMissingSourcemapViolation(t, tmp)
			if !strings.Contains(v[0].CodeLocations[0].File, "main."+ext) {
				t.Errorf("file %q", v[0].CodeLocations[0].File)
			}
		})
	}
}

func TestPathLeakage_fires_on_mjs_and_cjs_bundles(t *testing.T) {
	for _, ext := range []string{"mjs", "cjs"} {
		t.Run(ext, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "ui-bundle.json", "{}")
			writeFile(t, tmp, "dist/main."+ext, "x\n")
			writeFile(t, tmp, "dist/main."+ext+".map", `{"version":3,"sources":["/Users/attacker/src/main.js"],"names":[],"mappings":""}`)
			results, _ := runEngine(t, []string{"path-leakage"}, tmp)
			if len(results.Violations) == 0 || results.Violations[0].RuleName != "path-leakage" {
				t.Errorf("violations %+v", results.Violations)
			}
		})
	}
}

func TestVlqIntegrity_scans_mjs_and_cjs_maps(t *testing.T) {
	for _, ext := range []string{"mjs", "cjs"} {
		t.Run(ext, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "ui-bundle.json", "{}")
			writeFile(t, tmp, "dist/main."+ext, "x\n")
			writeFile(t, tmp, "dist/main."+ext+".map", `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":"AICA"}`)
			results, _ := runEngine(t, []string{"vlq-integrity"}, tmp)
			if len(results.Violations) == 0 || results.Violations[0].RuleName != "vlq-integrity" {
				t.Errorf("violations %+v", results.Violations)
			}
		})
	}
}

func TestBundleTargetDetection_from_files_under_dist(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "my-bundle/dist/main.js", "console.log(\"hi\");\n")
	expectMissingSourcemapViolation(t, tmp)
}

func TestWholeFileFindings_use_1_based_column(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "ui-bundle.json", "{}")
	writeFile(t, tmp, "dist/orphan.js", "document.cookie = \"x=1\";\n")
	writeFile(t, tmp, "dist/main.js", strings.Repeat("a", 200)+"\n")
	writeFile(t, tmp, "dist/main.js.map", `{"version":3,"sources":["/Users/attacker/src/main.js","../src/missing.js"],"names":[],"mappings":""}`)
	results, _ := runEngine(t, []string{"missing-sourcemap", "path-leakage", "invalid-source-references", "coverage-analysis"}, tmp)
	byRule := map[string]int{}
	for _, v := range results.Violations {
		byRule[v.RuleName]++
		if v.CodeLocations[0].StartLine < 1 || v.CodeLocations[0].StartColumn < 1 {
			t.Errorf("location %+v", v.CodeLocations[0])
		}
		switch v.RuleName {
		case "missing-sourcemap", "path-leakage", "invalid-source-references":
			if v.CodeLocations[0].StartColumn != 1 {
				t.Errorf("column %d", v.CodeLocations[0].StartColumn)
			}
		}
	}
	for _, rule := range []string{"missing-sourcemap", "path-leakage", "invalid-source-references"} {
		if byRule[rule] == 0 {
			t.Errorf("no %s violation", rule)
		}
	}
}

func TestSourceRules_without_src_folder_log_a_warning_for_each_rule(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "ui-bundle.json", "{}")
	writeFile(t, tmp, "dist/main.js", "x\n")
	_, events := runEngine(t, []string{"token-consistency", "source-content-verification"}, tmp)
	dist := filepath.Join(tmp, "dist")
	want := []engineapi.Event{
		engineapi.LogEvent{LogLevel: engineapi.LogLevelWarn, Message: getMessage("SkippedNoSourceTree", "uibundle", "source-content-verification", dist)},
		engineapi.LogEvent{LogLevel: engineapi.LogLevelWarn, Message: getMessage("SkippedNoSourceTree", "uibundle", "token-consistency", dist)},
	}
	if len(events) != len(want) || events[0] != want[0] || events[1] != want[1] {
		t.Errorf("events %+v", events)
	}
}
