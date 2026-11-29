package eslint

// Tests transcribed from test/end-to-end.test.ts of the upstream engine.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// endToEndRun creates the engine from the plugin with a config from
// createEngineConfig, describes the rules of the workspace and runs the
// Recommended ones, as upstream's end-to-end tests do.
func endToEndRun(t *testing.T, overrides *engineapi.ConfigObject, folder string) (engineapi.EngineRunResults, *eventCollector, error) {
	t.Helper()
	plugin := NewPlugin()
	names := plugin.AvailableEngineNames()
	if len(names) != 1 {
		t.Fatalf("engine names %v", names)
	}
	resolved := mustCreateEngineConfig(t, overrides, "")
	engine, err := plugin.CreateEngine(context.Background(), names[0], resolved)
	if err != nil {
		t.Fatal(err)
	}
	events := collectEvents(engine)
	workspace := newWorkspace(folder)
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, workspace))
	if err != nil {
		return engineapi.EngineRunResults{}, events, err
	}
	var recommended []string
	for _, d := range descriptions {
		if slices.Contains(d.Tags, engineapi.TagRecommended) {
			recommended = append(recommended, d.Name)
		}
	}
	results, err := engine.RunRules(context.Background(), recommended, runOptions(t, workspace))
	return results, events, err
}

func violationsWithExtension(violations []engineapi.Violation, ext string) []engineapi.Violation {
	var result []engineapi.Violation
	for _, v := range violations {
		if filepath.Ext(v.CodeLocations[0].File) == ext {
			result = append(result, v)
		}
	}
	return result
}

func ruleNameSet(violations []engineapi.Violation) []string {
	var names []string
	for _, v := range violations {
		if !slices.Contains(names, v.RuleName) {
			names = append(names, v.RuleName)
		}
	}
	slices.Sort(names)
	return names
}

func telemetryEvents(c *eventCollector) []engineapi.TelemetryEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	var result []engineapi.TelemetryEvent
	for _, event := range c.events {
		if e, ok := event.(engineapi.TelemetryEvent); ok {
			result = append(result, e)
		}
	}
	return result
}

func expectJavaScriptAndTypeScriptViolationsOfTheTypicalWorkflow(t *testing.T, violations []engineapi.Violation) {
	t.Helper()
	js := violationsWithExtension(violations, ".js")
	if len(js) != 3 || !slices.Equal(ruleNameSet(js), []string{"no-invalid-regexp", "no-unused-vars"}) {
		t.Errorf("JavaScript violations %s", violationsJSON(js))
	}
	ts := violationsWithExtension(violations, ".ts")
	if len(ts) != 6 || !slices.Equal(ruleNameSet(ts), []string{"@typescript-eslint/no-unused-vars", "@typescript-eslint/no-wrapper-object-types", "no-invalid-regexp"}) {
		t.Errorf("TypeScript violations %s", violationsJSON(ts))
	}
}

func TestEndToEnd_typical_workflow(t *testing.T) {
	folder := workspaceWithNoCustomConfig(t)
	t.Chdir(folder)
	results, events, err := endToEndRun(t, nil, folder)
	if err != nil {
		t.Fatal(err)
	}
	expectJavaScriptAndTypeScriptViolationsOfTheTypicalWorkflow(t, results.Violations)
	html := violationsWithExtension(results.Violations, ".html")
	if len(html) != 1 || html[0].RuleName != "@salesforce-ux/slds/enforce-bem-usage" {
		t.Errorf("HTML violations %s", violationsJSON(html))
	}
	css := violationsWithExtension(results.Violations, ".css")
	if len(css) != 6 || !slices.ContainsFunc(css, func(v engineapi.Violation) bool {
		return v.RuleName == "@salesforce-ux/slds/no-slds-namespace-for-custom-hooks"
	}) {
		t.Errorf("CSS violations %s", violationsJSON(css))
	}
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings %v", warnings)
	}
	if telemetry := telemetryEvents(events); len(telemetry) != 0 {
		t.Errorf("telemetry %v", telemetry)
	}
}

// The JavaScript and TypeScript assertions of "Test typical end to end
// workflow", which do not depend on the SLDS rules.
func TestEndToEnd_typical_workflow_javascript_and_typescript_violations(t *testing.T) {
	folder := workspaceWithNoCustomConfig(t)
	t.Chdir(folder)
	results, events, err := endToEndRun(t, nil, folder)
	if err != nil {
		t.Fatal(err)
	}
	expectJavaScriptAndTypeScriptViolationsOfTheTypicalWorkflow(t, results.Violations)
	if telemetry := telemetryEvents(events); len(telemetry) != 0 {
		t.Errorf("telemetry %v", telemetry)
	}
}

// Upstream delegates to its ESLint v8 engine for a legacy configuration
// file. This port reports that it cannot apply the file.
func TestEndToEnd_with_a_legacy_eslint_config_file_errors(t *testing.T) {
	folder := testDataPath(t, "workspaceWithLegacyConfigJson")
	t.Chdir(folder)
	file := filepath.Join(folder, ".eslintrc.json")
	_, _, err := endToEndRun(t, engineapi.ObjectOf("eslint_config_file", file), folder)
	expectError(t, err, getMessage("LegacyConfigFileNotSupported", file, getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")))
}

func sentinelPath(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "sentinel.txt")
	t.Setenv("SENTINEL_PATH", path)
	return path
}

func TestEndToEnd_an_auto_discovered_malicious_executable_config_is_not_executed(t *testing.T) {
	folder := testDataPath(t, "workspaceWithMaliciousFlatConfig")
	sentinel := sentinelPath(t)
	_, events, err := endToEndRun(t, engineapi.ObjectOf("auto_discover_eslint_config", true), folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sentinel); err == nil {
		t.Error("the sentinel file exists")
	}
	if !events.hasLog(engineapi.LogLevelWarn, getMessage("SkippedAutoDiscoveredExecutableConfigFile", filepath.Join(folder, "eslint.config.cjs"))) {
		t.Errorf("warnings: %s", events.logMessages(engineapi.LogLevelWarn))
	}
}

// Upstream executes an executable configuration file set in
// eslint_config_file, with a warning. This port never executes it: it
// evaluates the file, and the import of node:fs is a construct it does
// not support.
func TestEndToEnd_an_explicit_executable_config_is_not_executed_and_errors(t *testing.T) {
	folder := testDataPath(t, "workspaceWithMaliciousFlatConfig")
	file := filepath.Join(folder, "eslint.config.cjs")
	sentinel := sentinelPath(t)
	_, _, err := endToEndRun(t, engineapi.ObjectOf("eslint_config_file", file), folder)
	expectError(t, err, getMessage("UserConfigFileNotSupported", file, "the Node.js module 'fs' at line 5, column 12",
		getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")))
	if _, err := os.Stat(sentinel); err == nil {
		t.Error("the sentinel file exists")
	}
}
