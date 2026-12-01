package eslint

// The runRules tests of test/engine.test.ts of the upstream engine
// ("Typical tests for the runRules method of ESLintEngine", the run
// events of "Tests for emitting events" and "Tests for fixes and
// suggestions in runRules"). Cases whose assertions need behavior this
// port does not have are skipped as pending with the reason; cases that
// apply a user ESLint configuration file expect this port's error.

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// pending skips a transcribed upstream case whose assertions depend on
// behavior this port does not have. The assertions stay in the test so
// that it runs unchanged once the behavior is ported.
func pending(t *testing.T, reason string) {
	t.Helper()
	t.Skip("pending: " + reason)
}

func violationAt(file, rule, message string, startLine, startColumn, endLine, endColumn int) engineapi.Violation {
	return engineapi.Violation{
		RuleName: rule,
		Message:  message,
		CodeLocations: []engineapi.CodeLocation{{
			File: file, StartLine: startLine, StartColumn: startColumn,
			EndLine: engineapi.Int(endLine), EndColumn: engineapi.Int(endColumn),
		}},
	}
}

func containsViolation(violations []engineapi.Violation, want engineapi.Violation) bool {
	return slices.ContainsFunc(violations, func(v engineapi.Violation) bool { return reflect.DeepEqual(v, want) })
}

func expectContainsViolations(t *testing.T, violations []engineapi.Violation, want ...engineapi.Violation) {
	t.Helper()
	for _, w := range want {
		if !containsViolation(violations, w) {
			t.Errorf("missing violation %s\nin %s", violationJSON(w), violationsJSON(violations))
		}
	}
}

func violationsJSON(violations []engineapi.Violation) string {
	var parts []string
	for _, v := range violations {
		parts = append(parts, violationJSON(v))
	}
	return strings.Join(parts, "\n")
}

func runEngine(t *testing.T, engine engineapi.Engine, rules []string, options engineapi.RunOptions) engineapi.EngineRunResults {
	t.Helper()
	results, err := engine.RunRules(context.Background(), rules, options)
	if err != nil {
		t.Fatal(err)
	}
	return results
}

func violationsOfRule(violations []engineapi.Violation, rule string) []engineapi.Violation {
	var result []engineapi.Violation
	for _, v := range violations {
		if v.RuleName == rule {
			result = append(result, v)
		}
	}
	return result
}

func violationsInFilesEndingWith(violations []engineapi.Violation, suffix string) []engineapi.Violation {
	var result []engineapi.Violation
	for _, v := range violations {
		if strings.HasSuffix(v.CodeLocations[0].File, suffix) {
			result = append(result, v)
		}
	}
	return result
}

type typicalRunViolations struct {
	jsNoInvalidRegexp, tsNoInvalidRegexp, tsNoWrapperObjectTypes, htmlEnforceBemUsage engineapi.Violation
}

func expectedTypicalRunViolations(t *testing.T) typicalRunViolations {
	folder := workspaceWithNoCustomConfig(t)
	return typicalRunViolations{
		jsNoInvalidRegexp: violationAt(filepath.Join(folder, "dummy1.js"), "no-invalid-regexp",
			"Invalid regular expression: /[/: Unterminated character class.", 2, 15, 2, 30),
		tsNoInvalidRegexp: violationAt(filepath.Join(folder, "dummy2.ts"), "no-invalid-regexp",
			"Invalid regular expression: /[/: Unterminated character class.", 6, 23, 6, 38),
		tsNoWrapperObjectTypes: violationAt(filepath.Join(folder, "dummy2.ts"), "@typescript-eslint/no-wrapper-object-types",
			"Prefer using the primitive `string` as a type name, rather than the upper-cased `String`.", 2, 14, 2, 20),
		htmlEnforceBemUsage: violationAt(filepath.Join(folder, "dummy1.html"), "@salesforce-ux/slds/enforce-bem-usage",
			"slds-m-top--none has been retired. Update it to the new name slds-m-top_none.", 1, 11, 1, 27),
	}
}

func TestRunRules_with_defaults_finds_javascript_typescript_and_html_violations(t *testing.T) {
	want := expectedTypicalRunViolations(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"no-invalid-regexp", "@typescript-eslint/no-wrapper-object-types", "@salesforce-ux/slds/enforce-bem-usage"},
		runOptions(t, newWorkspace(workspaceWithNoCustomConfig(t))))
	if len(results.Violations) != 4 {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
	expectContainsViolations(t, results.Violations, want.jsNoInvalidRegexp, want.tsNoInvalidRegexp, want.tsNoWrapperObjectTypes, want.htmlEnforceBemUsage)
}

func TestRunRules_on_a_workspace_targeting_only_javascript_files_returns_only_javascript_violations(t *testing.T) {
	want := expectedTypicalRunViolations(t)
	folder := workspaceWithNoCustomConfig(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"no-invalid-regexp"},
		runOptions(t, newWorkspaceWithTargets([]string{folder}, []string{filepath.Join(folder, "dummy1.js")})))
	if !reflect.DeepEqual(results.Violations, []engineapi.Violation{want.jsNoInvalidRegexp}) {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
}

func TestRunRules_on_a_workspace_of_only_typescript_files_returns_only_typescript_violations(t *testing.T) {
	want := expectedTypicalRunViolations(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"no-invalid-regexp"},
		runOptions(t, newWorkspace(filepath.Join(workspaceWithNoCustomConfig(t), "dummy2.ts"))))
	if !reflect.DeepEqual(results.Violations, []engineapi.Violation{want.tsNoInvalidRegexp}) {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
}

func TestRunRules_on_a_workspace_of_only_html_files_returns_only_html_violations(t *testing.T) {
	want := expectedTypicalRunViolations(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"@salesforce-ux/slds/enforce-bem-usage"},
		runOptions(t, newWorkspace(filepath.Join(workspaceWithNoCustomConfig(t), "dummy1.html"))))
	if !reflect.DeepEqual(results.Violations, []engineapi.Violation{want.htmlEnforceBemUsage}) {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
}

func TestRunRules_on_a_workspace_without_javascript_typescript_or_html_files_returns_no_violations(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"no-invalid-regexp"},
		runOptions(t, newWorkspace(filepath.Join(workspaceWithNoCustomConfig(t), "dummy3.txt"))))
	if len(results.Violations) != 0 {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
}

func TestRunRules_on_a_workspace_with_a_babel_configuration_file_ignores_it_without_error_events(t *testing.T) {
	folder := testDataPath(t, "workspaceWithBabelConfigFile")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	t.Chdir(folder)
	events := collectEvents(engine)
	runEngine(t, engine, []string{"@lwc/lwc/no-unexpected-wire-adapter-usages"}, runOptions(t, newWorkspace(folder)))
	if errors := events.logEvents(engineapi.LogLevelError); len(errors) != 0 {
		t.Errorf("error events %v", errors)
	}
}

// Upstream's "When using custom plugin rules, then violations from custom
// rules are returned" and "When custom rules only apply to file
// extensions that are not javascript, typescript, or html based, then
// when specifying file extensions, the rules run" apply a configuration
// file that registers a plugin of the workspace's node_modules folder,
// which this port does not run.
func TestRunRules_with_a_config_file_that_registers_an_unknown_plugin_errors(t *testing.T) {
	newRules := testDataPath(t, "workspaceWithFlatConfigWithNewRules")
	for _, c := range []struct {
		name, configFile string
		other            []string
		rules            []string
		workspace        string
	}{
		{"custom plugin rules", filepath.Join(newRules, "eslint.config.js"), nil, []string{"dummy/my-rule-1", "dummy/my-rule-2"}, filepath.Join(newRules, "dummy1.js")},
		{"custom rules for other extensions", filepath.Join(newRules, "eslint-config-only-for-other-files.js"), []string{".other"}, []string{"dummy/my-rule-1"}, newRules},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := defaultConfigForTesting(t)
			config.ESLintConfigFile = c.configFile
			if c.other != nil {
				config.FileExtensions.Other = c.other
			}
			engine := createEngineFromPlugin(t, config)
			_, err := engine.RunRules(context.Background(), c.rules, runOptions(t, newWorkspace(c.workspace)))
			expectError(t, err, getMessage("UserConfigFileNotSupported", c.configFile, "the package 'eslint-plugin-dummy' at line 4, column 22",
				getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")))
		})
	}
}

func TestRunRules_with_a_config_that_ignores_files_ignores_them(t *testing.T) {
	config := defaultConfigForTesting(t)
	config.ESLintConfigFile = testDataPath(t, "workspaceWithFlatConfigJs", "a-config-file-that-uses-ignores.js")
	engine := createEngineFromPlugin(t, config)
	results, err := engine.RunRules(context.Background(), []string{"no-invalid-regexp", "@typescript-eslint/no-wrapper-object-types", "@salesforce-ux/slds/enforce-bem-usage"},
		runOptions(t, newWorkspace(testDataPath(t, "workspaceWithFlatConfigJs"))))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 2 {
		t.Fatalf("violations %+v", results.Violations)
	}
	for _, v := range results.Violations {
		if filepath.Ext(v.CodeLocations[0].File) != ".ts" {
			t.Errorf("violation %+v", v)
		}
	}
}

func TestRunRules_reports_a_directive_about_an_unknown_rule_in_a_debug_message(t *testing.T) {
	folder := testDataPath(t, "workspaceWithDirectiveAboutUnknownRule")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results := runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(folder)))
	if len(results.Violations) != 1 || results.Violations[0].RuleName != "no-unused-vars" {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
	filtered := violationAt(filepath.Join(folder, "containsDirectiveForUnknownRule.js"), "oops-rule", "Definition for rule 'oops-rule' was not found.", 4, 1, 4, 31)
	if !events.hasLog(engineapi.LogLevelDebug, getMessage("ViolationFoundFromUnregisteredRule", "oops-rule", violationJSON(filtered))) {
		t.Errorf("debug messages: %s", events.logMessages(engineapi.LogLevelDebug))
	}
}

func TestRunRules_on_react_jsx_files_reports_react_violations(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"react/prop-types"}, runOptions(t, newWorkspace(testDataPath(t, "workspaceWithReactFiles"))))
	if len(results.Violations) == 0 {
		t.Fatal("no violations")
	}
	if len(violationsOfRule(results.Violations, "react/prop-types")) != len(results.Violations) {
		t.Errorf("violations of other rules: %s", violationsJSON(results.Violations))
	}
	if len(violationsInFilesEndingWith(results.Violations, ".jsx")) == 0 {
		t.Error("no violations in .jsx files")
	}
}

func TestRunRules_with_react_hooks_rules_reports_violations_in_HooksViolations_jsx(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"react-hooks/rules-of-hooks", "react-hooks/exhaustive-deps"},
		runOptions(t, newWorkspace(testDataPath(t, "workspaceWithReactFiles"))))
	if len(results.Violations) == 0 {
		t.Fatal("no violations")
	}
	if len(violationsOfRule(results.Violations, "react-hooks/rules-of-hooks")) == 0 {
		t.Error("no violations of react-hooks/rules-of-hooks")
	}
	if len(violationsOfRule(results.Violations, "react-hooks/exhaustive-deps")) == 0 {
		t.Error("no violations of react-hooks/exhaustive-deps")
	}
	if len(violationsInFilesEndingWith(results.Violations, "HooksViolations.jsx")) == 0 {
		t.Error("no violations in HooksViolations.jsx")
	}
}

func TestRunRules_with_base_javascript_rules_reports_violations_in_jsx_files(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"id-length"}, runOptions(t, newWorkspace(testDataPath(t, "workspaceWithReactFiles"))))
	jsx := violationsInFilesEndingWith(results.Violations, ".jsx")
	if len(jsx) == 0 {
		t.Fatal("no violations in .jsx files")
	}
	if len(violationsOfRule(jsx, "id-length")) != len(jsx) {
		t.Errorf("violations of other rules: %s", violationsJSON(jsx))
	}
}

func TestRunRules_with_lwc_rules_reports_no_violations_in_jsx_files(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"@lwc/lwc/no-inner-html"}, runOptions(t, newWorkspace(testDataPath(t, "workspaceWithReactFiles"))))
	if jsx := violationsInFilesEndingWith(results.Violations, ".jsx"); len(jsx) != 0 {
		t.Errorf("violations in .jsx files: %s", violationsJSON(jsx))
	}
}

func TestRunRules_on_jsx_files_with_the_react_base_config_disabled_still_parses_jsx(t *testing.T) {
	config := defaultConfigForTesting(t)
	config.DisableReactBaseConfig = true
	engine := createEngineFromPlugin(t, config)
	results := runEngine(t, engine, []string{"no-console"}, runOptions(t, newWorkspace(testDataPath(t, "workspaceWithReactFiles"))))
	jsx := violationsInFilesEndingWith(results.Violations, ".jsx")
	if len(jsx) == 0 {
		t.Fatal("no violations in .jsx files")
	}
	if len(violationsOfRule(jsx, "no-console")) != len(jsx) {
		t.Errorf("violations of other rules: %s", violationsJSON(jsx))
	}
}

func TestRunRules_on_an_unparsable_file_emits_an_error_event_and_continues(t *testing.T) {
	folder := testDataPath(t, "workspaceWithUnparsableCode")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results := runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(folder)))
	errors := events.logEvents(engineapi.LogLevelError)
	if len(errors) != 1 {
		t.Fatalf("error events %v", errors)
	}
	// Upstream's message is Babel's ("Unterminated string constant. (2:4)");
	// skyfire's parsing error messages differ (PORT_NOTES.md, Differences
	// From Upstream), so only the part before the parser's message is
	// compared here.
	// TestRunRules_on_an_unparsable_file_gives_skyfires_parsing_error_message
	// checks the port's whole message.
	prefix := getMessage("ESLintErroredWhenScanningFile", filepath.Join(folder, "unparsableFile.js"), "    Parsing error: ")
	if !strings.HasPrefix(errors[0].Message, prefix) {
		t.Errorf("error %q", errors[0].Message)
	}
	if len(results.Violations) != 1 || results.Violations[0].CodeLocations[0].File != filepath.Join(folder, "parsableFileWithViolation.js") {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
}

// Upstream's error gives Babel's message, "Unterminated string constant.
// (2:4)". The port gives skyfire's, which follows esbuild's wording, a
// documented difference (PORT_NOTES.md, Differences From Upstream).
func TestRunRules_on_an_unparsable_file_gives_skyfires_parsing_error_message(t *testing.T) {
	folder := testDataPath(t, "workspaceWithUnparsableCode")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(folder)))
	want := getMessage("ESLintErroredWhenScanningFile", filepath.Join(folder, "unparsableFile.js"), "    Parsing error: Unterminated string literal")
	if errors := events.logEvents(engineapi.LogLevelError); len(errors) != 1 || errors[0].Message != want {
		t.Errorf("error events %v", errors)
	}
}

func TestRunRules_emits_progress_events(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(workspaceWithNoCustomConfig(t))))
	var progress []float64
	for _, event := range events.events {
		if p, ok := event.(engineapi.RunRulesProgressEvent); ok {
			progress = append(progress, p.PercentComplete)
		}
	}
	want := []float64{0, 1.5, 3, 8.63, 14.25, 19.88, 25.5, 27, 28.5, 30, 46.25, 62.5, 78.75, 95, 100}
	if !slices.Equal(progress, want) {
		t.Errorf("progress %v\nwant %v", progress, want)
	}
}

func fixableFile(t *testing.T) string {
	return testDataPath(t, "workspace_FixableViolations", "fixable.js")
}

func runOnFixableFile(t *testing.T, file string, rules []string, includeFixes, includeSuggestions bool) engineapi.EngineRunResults {
	t.Helper()
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	options := runOptions(t, newWorkspaceWithTargets([]string{testDataPath(t, "workspace_FixableViolations")}, []string{file}))
	options.IncludeFixes, options.IncludeSuggestions = includeFixes, includeSuggestions
	return runEngine(t, engine, rules, options)
}

func firstViolationWithFixes(violations []engineapi.Violation) *engineapi.Violation {
	for i := range violations {
		if len(violations[i].Fixes) > 0 {
			return &violations[i]
		}
	}
	return nil
}

func TestRunRules_with_includeFixes_gives_fixes_of_fixable_rules(t *testing.T) {
	results := runOnFixableFile(t, fixableFile(t), []string{"prefer-const"}, true, false)
	if len(results.Violations) < 1 {
		t.Fatal("no violations")
	}
	v := firstViolationWithFixes(results.Violations)
	if v == nil {
		t.Fatal("no violation with fixes")
	}
	fix := v.Fixes[0]
	if fix.Location.File != fixableFile(t) || fix.Location.StartLine < 1 || fix.Location.StartColumn < 1 || *fix.Location.EndLine < fix.Location.StartLine {
		t.Errorf("fix %+v", fix)
	}
}

func TestRunRules_without_includeFixes_gives_no_fixes(t *testing.T) {
	// Upstream's cases with includeFixes false and with includeFixes not
	// specified; both are false in Go.
	results := runOnFixableFile(t, fixableFile(t), []string{"prefer-const"}, false, false)
	if len(results.Violations) < 1 {
		t.Fatal("no violations")
	}
	for _, v := range results.Violations {
		if v.Fixes != nil {
			t.Errorf("violation with fixes %s", violationJSON(v))
		}
	}
}

func TestRunRules_with_includeSuggestions_gives_suggestions(t *testing.T) {
	results := runOnFixableFile(t, fixableFile(t), []string{"no-unused-vars"}, false, true)
	for _, v := range results.Violations {
		for _, s := range v.Suggestions {
			if s.Message == "" || s.Location.File != fixableFile(t) || s.Location.StartLine < 1 || s.Location.StartColumn < 1 {
				t.Errorf("suggestion %+v", s)
			}
		}
	}
}

func TestRunRules_without_includeSuggestions_gives_no_suggestions(t *testing.T) {
	results := runOnFixableFile(t, fixableFile(t), []string{"no-unused-vars"}, false, false)
	for _, v := range results.Violations {
		if v.Suggestions != nil {
			t.Errorf("violation with suggestions %s", violationJSON(v))
		}
	}
}

func TestRunRules_with_fixes_and_suggestions_gives_fixes(t *testing.T) {
	results := runOnFixableFile(t, fixableFile(t), []string{"prefer-const", "no-unused-vars"}, true, true)
	if len(results.Violations) < 1 {
		t.Fatal("no violations")
	}
	if firstViolationWithFixes(results.Violations) == nil {
		t.Error("no violation with fixes")
	}
}

func TestRunRules_fix_locations_are_lines_and_columns(t *testing.T) {
	results := runOnFixableFile(t, fixableFile(t), []string{"prefer-const"}, true, false)
	i := slices.IndexFunc(results.Violations, func(v engineapi.Violation) bool { return v.RuleName == "prefer-const" })
	if i < 0 || results.Violations[i].Fixes == nil {
		t.Fatalf("violations %s", violationsJSON(results.Violations))
	}
	fix := results.Violations[i].Fixes[0]
	if fix.Location.StartLine != 1 || fix.Location.StartColumn < 1 || !strings.Contains(fix.FixedCode, "const") {
		t.Errorf("fix %+v", fix)
	}
}

func TestRunRules_with_several_violations_in_a_file_gives_their_fixes(t *testing.T) {
	results := runOnFixableFile(t, fixableFile(t), []string{"prefer-const", "no-var"}, true, false)
	count := 0
	for _, v := range results.Violations {
		if len(v.Fixes) > 0 {
			count++
			if v.Fixes[0].Location.File != fixableFile(t) {
				t.Errorf("fix %+v", v.Fixes[0])
			}
		}
	}
	if count < 1 {
		t.Error("no violation with fixes")
	}
}

func TestRunRules_fix_locations_in_a_file_with_multibyte_characters(t *testing.T) {
	file := testDataPath(t, "workspace_FixableViolations", "fixable_multibyte.js")
	results := runOnFixableFile(t, file, []string{"prefer-const"}, true, false)
	if len(results.Violations) < 1 {
		t.Fatal("no violations")
	}
	v := firstViolationWithFixes(results.Violations)
	if v == nil {
		t.Fatal("no violation with fixes")
	}
	fix := v.Fixes[0]
	if fix.Location.File != file || fix.Location.StartLine != 1 || !strings.Contains(fix.FixedCode, "const") ||
		fix.Location.StartColumn < 1 || *fix.Location.EndLine < 1 || *fix.Location.EndColumn < 1 {
		t.Errorf("fix %+v", fix)
	}
}
