package eslint

// Tests transcribed from test/engine.test.ts of the upstream engine: the
// tests of getName, describeRules, getEngineVersion, the events of
// describeRules and the Fixable tag.  Upstream tests that apply a legacy
// ESLint configuration file expect here the error this port reports for
// those files.  The tests of runRules are in engine_run_test.go.

import (
	"context"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// The goldfiles are upstream's test/test-data/rules_*.goldfile.json of
// code-analyzer-core d8ede21, except that rules_OnlyLwcBaseConfig.goldfile.json
// names eslint-plugin-jest v29.16.0 in the jest rules' URLs, as code analyzer
// 5.17.0 reports them; upstream's copy names v29.17.1, the version its
// repository's lock file installs.
type goldfiles struct {
	lwc, js, ts, css, html, react, reactA11y, slds, defaults []engineapi.RuleDescription
}

func loadGoldfiles(t *testing.T) goldfiles {
	t.Helper()
	g := goldfiles{
		lwc:       loadRuleDescriptions(t, "rules_OnlyLwcBaseConfig.goldfile.json"),
		js:        loadRuleDescriptions(t, "rules_OnlyJavaScriptBaseConfig.goldfile.json"),
		ts:        loadRuleDescriptions(t, "rules_OnlyTypeScriptBaseConfig.goldfile.json"),
		css:       loadRuleDescriptions(t, "rules_OnlySldsCssBaseConfig.goldfile.json"),
		html:      loadRuleDescriptions(t, "rules_OnlySldsHtmlBaseConfig.goldfile.json"),
		react:     loadRuleDescriptions(t, "rules_ReactConfig.goldfile.json"),
		reactA11y: loadRuleDescriptions(t, "rules_ReactA11yConfig.goldfile.json"),
	}
	g.slds = makeUniqueAndSorted(g.css, g.html)
	g.defaults = makeUniqueAndSorted(g.lwc, g.js, g.ts, g.slds, g.react, g.reactA11y)
	return g
}

func workspaceWithNoCustomConfig(t *testing.T) string {
	return testDataPath(t, "workspace_NoCustomConfig")
}

func TestEngine_getName_returns_eslint(t *testing.T) {
	if name := createEngineFromPlugin(t, defaultConfigForTesting(t)).Name(); name != "eslint" {
		t.Errorf("name = %q", name)
	}
}

func TestEngine_getEngineVersion_returns_the_upstream_version(t *testing.T) {
	version, err := createEngineFromPlugin(t, defaultConfigForTesting(t)).EngineVersion(context.Background())
	if err != nil || version != "0.48.0" {
		t.Errorf("version = %q, %v", version, err)
	}
}

func TestDescribeRules_with_no_customizations_returns_the_default_rules(t *testing.T) {
	g := loadGoldfiles(t)
	folder := workspaceWithNoCustomConfig(t)
	t.Run("while cwd is the folder", func(t *testing.T) {
		t.Chdir(folder)
		config := defaultConfigForTesting(t)
		config.AutoDiscoverESLintConfig = true
		expectDescriptions(t, describe(t, createEngineFromPlugin(t, config), nil), g.defaults)
	})
	t.Run("from a workspace", func(t *testing.T) {
		config := defaultConfigForTesting(t)
		config.AutoDiscoverESLintConfig = true
		expectDescriptions(t, describe(t, createEngineFromPlugin(t, config), newWorkspace(folder)), g.defaults)
	})
	t.Run("while config_root is the folder", func(t *testing.T) {
		config := defaultConfigForTesting(t)
		config.AutoDiscoverESLintConfig = true
		config.ConfigRoot = folder
		expectDescriptions(t, describe(t, createEngineFromPlugin(t, config), nil), g.defaults)
	})
}

// withoutRule returns the descriptions without the named rule.
func withoutRule(descriptions []engineapi.RuleDescription, name string) []engineapi.RuleDescription {
	return filterDescriptions(descriptions, func(d engineapi.RuleDescription) bool { return d.Name != name })
}

// The other two scenarios of upstream's testScenarios apply an
// eslint_config_file: the configuration that modifies existing rules
// turns no-useless-escape off, which removes it.
func TestDescribeRules_with_an_explicit_flat_config_file_applies_it(t *testing.T) {
	g := loadGoldfiles(t)
	modified := withoutRule(g.defaults, "no-useless-escape")
	for _, c := range []struct {
		file string
		want []engineapi.RuleDescription
	}{
		{testDataPath(t, "workspaceWithFlatConfigCjs", "eslint.config.cjs"), modified},
		{testDataPath(t, "workspaceWithFlatConfigMjs", "eslint.config.mjs"), modified},
		// No JavaScript files after the ignores means no JavaScript rules,
		// and the React rules apply to the TypeScript file.
		{testDataPath(t, "workspaceWithFlatConfigJs", "a-config-file-that-uses-ignores.js"), makeUniqueAndSorted(g.ts, g.slds, g.react, g.reactA11y)},
	} {
		for _, autoDiscover := range []bool{false, true} {
			config := defaultConfigForTesting(t)
			config.ESLintConfigFile = c.file
			config.AutoDiscoverESLintConfig = autoDiscover
			engine := createEngineFromPlugin(t, config)
			events := collectEvents(engine)
			expectDescriptions(t, describe(t, engine, newWorkspace(filepath.Dir(c.file))), c.want)
			if !events.hasLog(engineapi.LogLevelDebug, getMessage("ApplyingFlatConfigFile", c.file)) {
				t.Errorf("%s: debug logs: %s", c.file, events.logMessages(engineapi.LogLevelDebug))
			}
			if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 && !autoDiscover {
				t.Errorf("%s: warnings %v", c.file, warnings)
			}
		}
	}
}

// Upstream loads workspaceWithFlatConfigJs/eslint.config.js with the
// eslint package of its repository; the test data has no node_modules
// folder, so Node.js's error is the engine error.
func TestDescribeRules_with_a_flat_config_file_that_requires_a_missing_package_errors(t *testing.T) {
	file := testDataPath(t, "workspaceWithFlatConfigJs", "eslint.config.js")
	config := defaultConfigForTesting(t)
	config.ESLintConfigFile = file
	engine := createEngineFromPlugin(t, config)
	_, err := engine.DescribeRules(context.Background(), describeOptions(t, newWorkspace(filepath.Dir(file))))
	expectError(t, err, "Cannot find module 'eslint/config'\nRequire stack:\n- "+file)
	_, err = engine.RunRules(context.Background(), []string{"no-unused-vars"}, runOptions(t, newWorkspace(filepath.Dir(file))))
	expectError(t, err, "Cannot find module 'eslint/config'\nRequire stack:\n- "+file)
}

func TestDescribeRules_with_an_invalid_flat_config_file_errors(t *testing.T) {
	config := defaultConfigForTesting(t)
	config.ESLintConfigFile = testDataPath(t, "workspaceWithInvalidFlatConfig", "eslint.invalid.config.js")
	engine := createEngineFromPlugin(t, config)
	_, err := engine.DescribeRules(context.Background(), describeOptions(t, nil))
	expectError(t, err, "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile':\n"+
		"  | TypeError: Config (unnamed): Unexpected non-object config at user-defined index 0.")
}

// Upstream delegates to its ESLint v8 engine for a legacy configuration
// file. This port reports that it cannot.
func TestDescribeRules_with_an_explicit_legacy_config_file_errors(t *testing.T) {
	file := testDataPath(t, "workspaceWithLegacyConfigJson", ".eslintrc.json")
	config := defaultConfigForTesting(t)
	config.ESLintConfigFile = file
	engine := createEngineFromPlugin(t, config)
	_, err := engine.DescribeRules(context.Background(), describeOptions(t, newWorkspace(filepath.Dir(file))))
	expectError(t, err, getMessage("LegacyConfigFileNotSupported", file, getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")))
	_, err = engine.RunRules(context.Background(), []string{"no-unused-vars"}, runOptions(t, newWorkspace(filepath.Dir(file))))
	expectError(t, err, getMessage("LegacyConfigFileNotSupported", file, getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_config_file")))
}

func TestDescribeRules_with_a_flat_config_file_and_an_auto_discovered_eslintignore_warns_that_it_ignores_it(t *testing.T) {
	g := loadGoldfiles(t)
	file := testDataPath(t, "workspaceWithFlatConfigCjs", "eslint.config.cjs")
	ignoreFolder := testDataPath(t, "workspaceWithLegacyIgnoreFile")
	t.Chdir(ignoreFolder)
	config := defaultConfigForTesting(t)
	config.AutoDiscoverESLintConfig = true
	config.ESLintConfigFile = file
	engine := createEngineFromPlugin(t, config)
	events := collectEvents(engine)
	expectDescriptions(t, describe(t, engine, newWorkspace(ignoreFolder)), withoutRule(g.defaults, "no-useless-escape"))
	if !events.hasLog(engineapi.LogLevelWarn, getMessage("IgnoringLegacyIgnoreFile", filepath.Join(ignoreFolder, ".eslintignore"))) {
		t.Errorf("warnings: %s", events.logMessages(engineapi.LogLevelWarn))
	}
}

func TestDescribeRules_skips_an_auto_discovered_executable_flat_config_with_a_warning(t *testing.T) {
	g := loadGoldfiles(t)
	folder := testDataPath(t, "workspaceWithFlatConfigCjs")
	config := defaultConfigForTesting(t)
	config.AutoDiscoverESLintConfig = true
	config.ConfigRoot = folder
	engine := createEngineFromPlugin(t, config)
	events := collectEvents(engine)
	expectDescriptions(t, describe(t, engine, nil), g.defaults)
	if !events.hasLog(engineapi.LogLevelWarn, getMessage("SkippedAutoDiscoveredExecutableConfigFile", filepath.Join(folder, "eslint.config.cjs"))) {
		t.Errorf("warnings: %s", events.logMessages(engineapi.LogLevelWarn))
	}
}

func TestDescribeRules_from_a_workspace_targeting_no_javascript_files_returns_no_javascript_rules(t *testing.T) {
	g := loadGoldfiles(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	ws := newWorkspaceWithTargets([]string{testDataPath(t)}, []string{
		filepath.Join(workspaceWithNoCustomConfig(t), "dummy3.txt"),
		filepath.Join(workspaceWithNoCustomConfig(t), "dummy2.ts"),
	})
	expectDescriptions(t, describe(t, engine, ws), makeUniqueAndSorted(g.ts, g.react, g.reactA11y))
}

func TestDescribeRules_from_a_workspace_with_no_typescript_files_returns_no_typescript_rules(t *testing.T) {
	g := loadGoldfiles(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	ws := newWorkspace(filepath.Join(workspaceWithNoCustomConfig(t), "dummy1.js"), filepath.Join(workspaceWithNoCustomConfig(t), "dummy3.txt"))
	expectDescriptions(t, describe(t, engine, ws), makeUniqueAndSorted(g.lwc, g.js, g.react, g.reactA11y))
}

func TestDescribeRules_from_a_workspace_with_no_javascript_or_typescript_files_returns_no_rules(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	if got := describe(t, engine, newWorkspace(filepath.Join(workspaceWithNoCustomConfig(t), "dummy3.txt"))); len(got) != 0 {
		t.Errorf("got %d rules", len(got))
	}
}

func TestDescribeRules_from_an_empty_workspace_returns_no_rules(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	if got := describe(t, engine, newWorkspace()); len(got) != 0 {
		t.Errorf("got %d rules", len(got))
	}
}

func TestDescribeRules_with_base_configs_disabled(t *testing.T) {
	g := loadGoldfiles(t)
	type flags struct{ js, lwc, slds, ts, react bool }
	for _, c := range []struct {
		name     string
		disabled flags
		want     []engineapi.RuleDescription
	}{
		{"javascript", flags{js: true}, makeUniqueAndSorted(g.lwc, g.ts, g.slds, g.react, g.reactA11y)},
		{"lwc", flags{lwc: true}, makeUniqueAndSorted(g.js, g.ts, g.slds, g.react, g.reactA11y)},
		{"slds", flags{slds: true}, makeUniqueAndSorted(g.lwc, g.js, g.ts, g.react, g.reactA11y)},
		{"typescript", flags{ts: true}, makeUniqueAndSorted(g.lwc, g.js, g.slds, g.react, g.reactA11y)},
		{"lwc, typescript and slds", flags{lwc: true, ts: true, slds: true}, makeUniqueAndSorted(g.js, g.react, g.reactA11y)},
		{"javascript, lwc and slds", flags{js: true, lwc: true, slds: true}, makeUniqueAndSorted(g.ts, g.react, g.reactA11y)},
		{"javascript, typescript and slds", flags{js: true, ts: true, slds: true}, makeUniqueAndSorted(g.lwc, g.react, g.reactA11y)},
		{"react", flags{react: true}, makeUniqueAndSorted(g.lwc, g.js, g.ts, g.slds)},
		{"all but react", flags{js: true, lwc: true, ts: true, slds: true}, makeUniqueAndSorted(g.react, g.reactA11y)},
		{"javascript, typescript and lwc", flags{js: true, ts: true, lwc: true}, makeUniqueAndSorted(g.slds, g.react, g.reactA11y)},
		{"all", flags{js: true, lwc: true, ts: true, slds: true, react: true}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := defaultConfigForTesting(t)
			config.DisableJavaScriptBaseConfig = c.disabled.js
			config.DisableLWCBaseConfig = c.disabled.lwc
			config.DisableSLDSBaseConfig = c.disabled.slds
			config.DisableTypeScriptBaseConfig = c.disabled.ts
			config.DisableReactBaseConfig = c.disabled.react
			expectDescriptions(t, describe(t, createEngineFromPlugin(t, config), nil), c.want)
		})
	}
}

func TestDescribeRules_from_a_workspace_with_jsx_files_includes_react_rules(t *testing.T) {
	g := loadGoldfiles(t)
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	got := describe(t, engine, newWorkspace(testDataPath(t, "workspaceWithReactFiles")))
	expectDescriptions(t, got, makeUniqueAndSorted(g.lwc, g.js, g.react, g.reactA11y))
	for _, name := range []string{"react-hooks/rules-of-hooks", "react-hooks/exhaustive-deps"} {
		i := slices.IndexFunc(got, func(d engineapi.RuleDescription) bool { return d.Name == name })
		if i < 0 || !slices.Contains(got[i].Tags, "Recommended") || !slices.Contains(got[i].Tags, "React") {
			t.Errorf("%s missing or not tagged Recommended and React", name)
		}
	}
}

func TestDescribeRules_with_file_extensions(t *testing.T) {
	g := loadGoldfiles(t)
	for _, c := range []struct {
		name string
		exts FileExtensions
		want []engineapi.RuleDescription
	}{
		{"javascript empty", FileExtensions{JavaScript: []string{}, TypeScript: []string{".ts", ".tsx"}, HTML: []string{".html", ".htm", ".cmp"}, CSS: []string{".css", ".scss"}, Other: []string{}},
			makeUniqueAndSorted(g.ts, g.slds, g.react, g.reactA11y)},
		{"only tsx", FileExtensions{JavaScript: []string{}, TypeScript: []string{".tsx"}, HTML: []string{}, CSS: []string{}, Other: []string{}},
			makeUniqueAndSorted(g.ts, g.react, g.reactA11y)},
		{"typescript empty", FileExtensions{JavaScript: []string{".js", ".cjs", ".mjs", ".jsx"}, TypeScript: []string{}, HTML: []string{".html", ".htm", ".cmp"}, CSS: []string{".css", ".scss"}, Other: []string{}},
			makeUniqueAndSorted(g.lwc, g.js, g.slds, g.react, g.reactA11y)},
		{"html empty", FileExtensions{JavaScript: []string{".js", ".cjs", ".mjs", ".jsx"}, TypeScript: []string{".ts", ".tsx"}, HTML: []string{}, CSS: []string{".css", ".scss"}, Other: []string{}},
			makeUniqueAndSorted(g.lwc, g.js, g.ts, g.css, g.react, g.reactA11y)},
		{"css empty", FileExtensions{JavaScript: []string{".js", ".cjs", ".mjs", ".jsx"}, TypeScript: []string{".ts", ".tsx"}, HTML: []string{".html", ".htm", ".cmp"}, CSS: []string{}, Other: []string{}},
			makeUniqueAndSorted(g.lwc, g.js, g.ts, g.html, g.react, g.reactA11y)},
		{"all empty", FileExtensions{JavaScript: []string{}, TypeScript: []string{}, HTML: []string{}, CSS: []string{}, Other: []string{}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := defaultConfigForTesting(t)
			config.FileExtensions = c.exts
			expectDescriptions(t, describe(t, createEngineFromPlugin(t, config), nil), c.want)
		})
	}
}

func TestDescribeRules_without_auto_discovery_reports_an_unused_eslint_config_file(t *testing.T) {
	g := loadGoldfiles(t)
	folder := testDataPath(t, "workspaceWithFlatConfigCjs")
	t.Chdir(folder)
	config := defaultConfigForTesting(t)
	config.ConfigRoot = folder
	engine := createEngineFromPlugin(t, config)
	events := collectEvents(engine)
	expectDescriptions(t, describe(t, engine, newWorkspace(folder)), g.defaults)
	if !events.hasLog(engineapi.LogLevelInfo, getMessage("UnusedESLintConfigFile", "eslint.config.cjs", "eslint.config.cjs")) {
		t.Errorf("info logs: %s", events.logMessages(engineapi.LogLevelInfo))
	}
}

// Upstream applies a legacy configuration file found by auto-discovery
// with ESLint v8.  This port reports that it cannot.
func TestDescribeRules_with_an_auto_discovered_legacy_config_errors(t *testing.T) {
	folder := testDataPath(t, "workspaceWithLegacyConfigJson")
	config := defaultConfigForTesting(t)
	config.AutoDiscoverESLintConfig = true
	config.ConfigRoot = folder
	engine := createEngineFromPlugin(t, config)
	events := collectEvents(engine)
	_, err := engine.DescribeRules(context.Background(), describeOptions(t, nil))
	expectError(t, err, getMessage("LegacyConfigFileNotSupported", filepath.Join(folder, ".eslintrc.json"),
		getMessage("TurnOffAutoDiscoveryToUseBaseConfig")))
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings %v", warnings)
	}
}

// Upstream runs ESLint v8 when only a legacy ignore file applies.  This
// port reports that it cannot.
func TestRunRules_with_only_a_legacy_ignore_file_errors(t *testing.T) {
	ignoreFile := testDataPath(t, "workspaceWithLegacyIgnoreFile", ".eslintignore")
	config := defaultConfigForTesting(t)
	config.ESLintIgnoreFile = ignoreFile
	engine := createEngineFromPlugin(t, config)
	_, err := engine.RunRules(context.Background(), []string{"no-invalid-regexp"}, runOptions(t, newWorkspace(testDataPath(t, "workspaceWithLegacyIgnoreFile"))))
	expectError(t, err, getMessage("LegacyIgnoreFileNotSupported", ignoreFile, getMessage("RemoveConfigFieldToUseBaseConfig", "eslint_ignore_file")))

	config = defaultConfigForTesting(t)
	config.AutoDiscoverESLintConfig = true
	config.ConfigRoot = testDataPath(t, "workspaceWithLegacyIgnoreFile")
	_, err = createEngineFromPlugin(t, config).DescribeRules(context.Background(), describeOptions(t, nil))
	expectError(t, err, getMessage("LegacyIgnoreFileNotSupported", ignoreFile, getMessage("TurnOffAutoDiscoveryToUseBaseConfig")))
}

// Upstream warns that it is removing its ESLint v8 engine and points to
// ESLint's migration guide; the errors for legacy files say the same.
func TestLegacyFileErrors_point_to_the_flat_configuration_migration_guide(t *testing.T) {
	folder := testDataPath(t, "workspaceWithLegacyConfigJson")
	config := defaultConfigForTesting(t)
	config.AutoDiscoverESLintConfig = true
	config.ConfigRoot = folder
	_, configErr := createEngineFromPlugin(t, config).DescribeRules(context.Background(), describeOptions(t, nil))

	config = defaultConfigForTesting(t)
	config.ESLintIgnoreFile = testDataPath(t, "workspaceWithLegacyIgnoreFile", ".eslintignore")
	_, ignoreErr := createEngineFromPlugin(t, config).DescribeRules(context.Background(), describeOptions(t, nil))

	for _, err := range []error{configErr, ignoreErr} {
		if err == nil {
			t.Fatal("no error")
		}
		for _, want := range []string{
			"Code Analyzer will be removing support for legacy eslintrc ESLint configuration files",
			"https://eslint.org/docs/latest/use/configure/migration-guide",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err, want)
			}
		}
	}
}

func TestDescribeRules_emits_progress_events(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	describe(t, engine, nil)
	var got []float64
	for _, event := range events.events {
		if progress, ok := event.(engineapi.DescribeRulesProgressEvent); ok {
			got = append(got, math.Round(progress.PercentComplete))
		}
	}
	want := []float64{0, 10, 14, 18, 23, 29, 34, 40, 45, 51, 56, 62, 67, 73, 78, 82, 86, 90, 95, 100}
	if !slices.Equal(got, want) {
		t.Errorf("progress %v\nwant %v", got, want)
	}
}

func TestDescribeRules_tags_fixable_rules_Fixable(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	got := describe(t, engine, newWorkspace(workspaceWithNoCustomConfig(t)))
	tagsOf := func(name string) []string {
		i := slices.IndexFunc(got, func(d engineapi.RuleDescription) bool { return d.Name == name })
		if i < 0 {
			t.Fatalf("no rule %s", name)
		}
		return got[i].Tags
	}
	if !slices.Contains(tagsOf("prefer-const"), "Fixable") {
		t.Error("prefer-const is not tagged Fixable")
	}
	if slices.Contains(tagsOf("no-invalid-regexp"), "Fixable") {
		t.Error("no-invalid-regexp is tagged Fixable")
	}
}

func TestRunRules_runs_selected_react_compiler_rules_without_warnings_and_emits_progress(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	// Two React Compiler rules of eslint-plugin-react-hooks; the workspace
	// has nothing they report.
	results, err := engine.RunRules(context.Background(), []string{"react-hooks/purity", "react-hooks/refs"}, runOptions(t, newWorkspace(workspaceWithNoCustomConfig(t))))
	if err != nil {
		t.Fatal(err)
	}
	if results.Violations == nil || len(results.Violations) != 0 {
		t.Errorf("violations %v", results.Violations)
	}
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings: %s", events.logMessages(engineapi.LogLevelWarn))
	}
	var progress []float64
	for _, event := range events.events {
		if p, ok := event.(engineapi.RunRulesProgressEvent); ok {
			progress = append(progress, p.PercentComplete)
		}
	}
	// The progress of upstream's "When runRules is called, then it emits
	// correct progress events" (TestRunRules_emits_progress_events) does
	// not depend on the rules: dummy1.css, dummy1.html, dummy1.js and
	// dummy2.ts are scanned.
	want := []float64{0, 1.5, 3, 8.63, 14.25, 19.88, 25.5, 27, 28.5, 30, 46.25, 62.5, 78.75, 95, 100}
	if !slices.Equal(progress, want) {
		t.Errorf("progress %v\nwant %v", progress, want)
	}
}

func TestRunRules_runs_a_selected_rule_that_upstream_does_not_describe_where_a_directive_comment_turns_it_on(t *testing.T) {
	folder := testDataPath(t, "workspaceWithDirectivesForUndescribedRules")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results := runEngine(t, engine, []string{"no-new-object"}, runOptions(t, newWorkspace(folder)))
	want := violationAt(filepath.Join(folder, "turnsOnNoNewObject.js"), "no-new-object", "The object literal notation {} is preferable.", 2, 16, 2, 28)
	if len(results.Violations) != 1 {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
	expectContainsViolations(t, results.Violations, want)
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings %v", warnings)
	}
}

func TestRunRules_does_not_run_or_report_a_rule_that_a_directive_comment_turns_on_when_the_rule_is_not_selected(t *testing.T) {
	folder := testDataPath(t, "workspaceWithDirectivesForUndescribedRules")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results := runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(folder)))
	if len(results.Violations) != 0 {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
	if messages := events.logMessages(engineapi.LogLevelDebug); strings.Contains(messages, "no-new-object") {
		t.Errorf("debug messages: %s", messages)
	}
}

func TestRunRules_reports_a_directive_comment_that_names_a_rule_of_a_plugin_the_file_does_not_have_as_not_found(t *testing.T) {
	// The LWC configuration elements, which add the import plugin, do not
	// apply to .jsx files, so ESLint does not find import/no-unresolved
	// for them. sf code-analyzer 5.16.0 reports the directive as a
	// violation of the selected rule.
	folder := testDataPath(t, "workspaceWithDirectivesForUndescribedRules")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"import/no-unresolved"}, runOptions(t, newWorkspace(folder)))
	want := violationAt(filepath.Join(folder, "turnsOnNoUnresolved.jsx"), "import/no-unresolved", "Definition for rule 'import/no-unresolved' was not found.", 1, 1, 1, 43)
	if len(results.Violations) != 1 {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
	expectContainsViolations(t, results.Violations, want)
}

func TestRunRules_accepts_directive_comments_that_name_rules_that_are_not_ported(t *testing.T) {
	// eslint-plugin-react-hooks, which the React configuration loads for
	// .jsx files, has these React Compiler rules, so the directives give no
	// "Definition for rule ... was not found." problem. When not selected,
	// they neither run nor report, as upstream's rule filter does.
	folder := testDataPath(t, "workspaceWithDirectivesForUnportedRules")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results := runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(folder)))
	if len(results.Violations) != 0 {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
	for _, level := range []engineapi.LogLevel{engineapi.LogLevelError, engineapi.LogLevelWarn, engineapi.LogLevelDebug} {
		if messages := events.logMessages(level); strings.Contains(messages, "Definition for rule") {
			t.Errorf("log messages: %s", messages)
		}
	}
}

func TestRunRules_with_no_files_to_scan_does_not_warn(t *testing.T) {
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results, err := engine.RunRules(context.Background(), []string{"no-unused-vars"}, runOptions(t, newWorkspace(filepath.Join(workspaceWithNoCustomConfig(t), "dummy3.txt"))))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 0 {
		t.Errorf("violations %v", results.Violations)
	}
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings %v", warnings)
	}
}
