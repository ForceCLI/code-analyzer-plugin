package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ports of upstream test/lib/factories/CodeAnalyzerConfigFactory.test.ts
// and CodeAnalyzerConfigFactory.bulk-suppressions.test.ts.
// EnginePluginsFactory.test.ts is not ported here: the real engine plugins
// are wired in main.go, outside this package.

// libRuleOverrideSpec is the expected override of one rule; a zero
// severity or nil tags is not overridden.
type libRuleOverrideSpec struct {
	severity core.SeverityLevel
	tags     []string
}

func libAssertRuleOverrides(t *testing.T, config *core.CodeAnalyzerConfig, engineName string, expectedNames []string, expected map[string]libRuleOverrideSpec) {
	t.Helper()
	overrides := config.RuleOverridesFor(engineName)
	if names := overrides.RuleNames(); !reflect.DeepEqual(names, expectedNames) {
		t.Errorf("%s: got rule overrides for %v, want %v", engineName, names, expectedNames)
	}
	for name, spec := range expected {
		override, ok := overrides.Get(name)
		if !ok {
			t.Errorf("%s: no override for %s", engineName, name)
			continue
		}
		if spec.severity == 0 && override.Severity != nil {
			t.Errorf("%s.%s: got severity %v, want none", engineName, name, *override.Severity)
		}
		if spec.severity != 0 && (override.Severity == nil || *override.Severity != spec.severity) {
			t.Errorf("%s.%s: got severity %v, want %v", engineName, name, override.Severity, spec.severity)
		}
		if !reflect.DeepEqual(override.Tags, spec.tags) {
			t.Errorf("%s.%s: got tags %#v, want %#v", engineName, name, override.Tags, spec.tags)
		}
		if override.Disabled != nil {
			t.Errorf("%s.%s: got disabled %v, want none", engineName, name, *override.Disabled)
		}
	}
}

func libValidConfig(t *testing.T, name string) string {
	return libTestdata(t, "fixtures", "valid-configs", name)
}

func libMustCreateConfig(t *testing.T, configPath string, overrides *CLIOverrides) *core.CodeAnalyzerConfig {
	t.Helper()
	config, err := configFactory{}.Create(configPath, overrides)
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func libBoolPointer(value bool) *bool { return &value }

func libStringPointer(value string) *string { return &value }

func libAssertSampleConfigFileOverrides(t *testing.T, config *core.CodeAnalyzerConfig) {
	t.Helper()
	libAssertRuleOverrides(t, config, "stubEngine1", []string{"stub1RuleB", "stub1RuleD"}, map[string]libRuleOverrideSpec{
		"stub1RuleB": {severity: 1},
		"stub1RuleD": {severity: 5, tags: []string{"Recommended", "CodeStyle", "Performance"}},
	})
}

func libAssertWorkspaceConfigOverrides(t *testing.T, config *core.CodeAnalyzerConfig, uniqueTag string) {
	t.Helper()
	libAssertRuleOverrides(t, config, "stubEngine1", []string{"stub1RuleB", "stub1RuleD"}, map[string]libRuleOverrideSpec{
		"stub1RuleB": {severity: 1},
		"stub1RuleD": {severity: 5, tags: []string{"Recommended", "CodeStyle"}},
	})
	libAssertRuleOverrides(t, config, "stubEngine2", []string{"stub2RuleA"}, map[string]libRuleOverrideSpec{
		"stub2RuleA": {tags: []string{"Security", uniqueTag}},
	})
}

func libAssertConfigWithoutSuppressionsFieldOverrides(t *testing.T, config *core.CodeAnalyzerConfig) {
	t.Helper()
	libAssertRuleOverrides(t, config, "stubEngine1", []string{"stub1RuleC"}, map[string]libRuleOverrideSpec{
		"stub1RuleC": {severity: 4, tags: []string{"TestTag"}},
	})
}

func libAssertSuppressionsEnabled(t *testing.T, config *core.CodeAnalyzerConfig, expected bool) {
	t.Helper()
	if actual := config.SuppressionsEnabled(); actual != expected {
		t.Errorf("got suppressions enabled %v, want %v", actual, expected)
	}
}

func libAssertApexGuruTargetOrg(t *testing.T, config *core.CodeAnalyzerConfig, targetOrg string) {
	t.Helper()
	actual := config.EngineOverridesFor("apexguru")
	expected := engineapi.ObjectOf("target_org", targetOrg)
	if jsonStringify(actual) != jsonStringify(expected) {
		t.Errorf("got apexguru overrides %s, want %s", jsonStringify(actual), jsonStringify(expected))
	}
}

func TestConfigFactoryLoadsValidConfigFileAtGivenPath(t *testing.T) {
	config := libMustCreateConfig(t, libValidConfig(t, "sample-config-file.yml"), nil)

	libAssertSampleConfigFileOverrides(t, config)
	libAssertRuleOverrides(t, config, "stubEngine2", []string{"stub2RuleA"}, map[string]libRuleOverrideSpec{
		"stub2RuleA": {tags: []string{"Security", "SomeNewTag"}},
	})
}

func TestConfigFactoryLocatesConfigInCurrentDirectory(t *testing.T) {
	cases := []struct {
		extension string
		dir       string
		uniqueTag string
	}{
		{"yaml", "workspace-with-yaml-config", "SomeYamlOnlyTag"},
		{"yml", "workspace-with-yml-config", "SomeYmlOnlyTag"},
	}
	for _, c := range cases {
		t.Run("Locates a config with extension: ."+c.extension, func(t *testing.T) {
			t.Chdir(libTestdata(t, "fixtures", "example-workspaces", c.dir))

			config := libMustCreateConfig(t, "", nil)

			libAssertWorkspaceConfigOverrides(t, config, c.uniqueTag)
		})
	}

	t.Run("A .yaml config outranks a .yml config", func(t *testing.T) {
		t.Chdir(libTestdata(t, "fixtures", "example-workspaces", "workspace-with-multiple-configs"))

		config := libMustCreateConfig(t, "", nil)

		libAssertWorkspaceConfigOverrides(t, config, "SomeYamlOnlyTag")
	})
}

func TestConfigFactoryUsesDefaultConfigWhenNoneIsFound(t *testing.T) {
	// Upstream runs this in its repository folder, which has no config file.
	t.Chdir(t.TempDir())

	config := libMustCreateConfig(t, "", nil)

	if expected := core.ConfigWithDefaults(); !reflect.DeepEqual(config, expected) {
		t.Errorf("got %+v, want %+v", config, expected)
	}
}

func TestConfigFactoryThrowsHelpfulErrorForInvalidConfigFile(t *testing.T) {
	// The file names a log_folder that does not exist; an error that
	// mentions it tells the user the cause.
	configPath := libTestdata(t, "fixtures", "invalid-configs", "nonexistent-log-folder.yml")

	_, err := configFactory{}.Create(configPath, nil)

	if err == nil || !strings.Contains(err.Error(), "nonExistentLogFolder") {
		t.Errorf("got error %v, want one that mentions nonExistentLogFolder", err)
	}
}

func TestConfigFactoryCLIOverrides(t *testing.T) {
	// Each case runs in an empty folder, so that no config file is found
	// there.
	t.Run("When no config file and no CLI overrides, uses defaults (suppressions enabled)", func(t *testing.T) {
		t.Chdir(t.TempDir())
		libAssertSuppressionsEnabled(t, libMustCreateConfig(t, "", nil), true)
	})

	t.Run("When no config file and noSuppressions override is true, disables suppressions", func(t *testing.T) {
		t.Chdir(t.TempDir())
		libAssertSuppressionsEnabled(t, libMustCreateConfig(t, "", &CLIOverrides{NoSuppressions: libBoolPointer(true)}), false)
	})

	t.Run("When no config file and noSuppressions override is false, uses defaults (suppressions enabled)", func(t *testing.T) {
		t.Chdir(t.TempDir())
		libAssertSuppressionsEnabled(t, libMustCreateConfig(t, "", &CLIOverrides{NoSuppressions: libBoolPointer(false)}), true)
	})

	t.Run("When config file (no suppressions field) exists with explicit path, CLI override is applied", func(t *testing.T) {
		config := libMustCreateConfig(t, libValidConfig(t, "sample-config-file.yml"), &CLIOverrides{NoSuppressions: libBoolPointer(true)})

		libAssertSuppressionsEnabled(t, config, false)
		libAssertSampleConfigFileOverrides(t, config)
	})

	t.Run("When config file (no suppressions field) is auto-discovered, CLI override is applied", func(t *testing.T) {
		t.Chdir(libTestdata(t, "fixtures", "example-workspaces", "workspace-with-yaml-config"))

		config := libMustCreateConfig(t, "", &CLIOverrides{NoSuppressions: libBoolPointer(true)})

		libAssertSuppressionsEnabled(t, config, false)
		libAssertRuleOverrides(t, config, "stubEngine2", []string{"stub2RuleA"}, map[string]libRuleOverrideSpec{
			"stub2RuleA": {tags: []string{"Security", "SomeYamlOnlyTag"}},
		})
	})

	cases := []struct {
		name           string
		file           string
		noSuppressions bool
		enabled        bool
	}{
		{"When YAML config enables suppressions, CLI override to disable is ignored (YAML wins)", "config-with-suppressions-enabled.yml", true, true},
		{"When YAML config enables suppressions, CLI override to keep enabled is ignored (YAML wins, both agree)", "config-with-suppressions-enabled.yml", false, true},
		{"When YAML config disables suppressions, CLI override is ignored (YAML wins)", "config-with-suppressions-disabled.yml", false, false},
		{"When YAML config disables suppressions and CLI also tries to disable, YAML wins (both disabled)", "config-with-suppressions-disabled.yml", true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			config := libMustCreateConfig(t, libValidConfig(t, c.file), &CLIOverrides{NoSuppressions: libBoolPointer(c.noSuppressions)})
			libAssertSuppressionsEnabled(t, config, c.enabled)
		})
	}

	withoutField := []struct {
		name      string
		overrides *CLIOverrides
		enabled   bool
	}{
		{"When YAML config exists but does not specify suppressions field, CLI override is applied", &CLIOverrides{NoSuppressions: libBoolPointer(true)}, false},
		{"When YAML config exists without suppressions field and CLI override says keep enabled, uses default", &CLIOverrides{NoSuppressions: libBoolPointer(false)}, true},
		{"When YAML config exists without suppressions field and no CLI override, uses defaults", nil, true},
	}
	for _, c := range withoutField {
		t.Run(c.name, func(t *testing.T) {
			config := libMustCreateConfig(t, libValidConfig(t, "config-without-suppressions-field.yml"), c.overrides)

			libAssertSuppressionsEnabled(t, config, c.enabled)
			libAssertConfigWithoutSuppressionsFieldOverrides(t, config)
		})
	}

	t.Run("targetOrg override", func(t *testing.T) {
		t.Run("When no config file and targetOrg override is provided, applies it to apexguru engine", func(t *testing.T) {
			t.Chdir(t.TempDir())

			config := libMustCreateConfig(t, "", &CLIOverrides{TargetOrg: libStringPointer("my-org@example.com")})

			libAssertApexGuruTargetOrg(t, config, "my-org@example.com")
		})

		t.Run("When config file exists (without engines) and targetOrg override is provided, applies it to apexguru engine", func(t *testing.T) {
			config := libMustCreateConfig(t, libValidConfig(t, "config-without-suppressions-field.yml"), &CLIOverrides{TargetOrg: libStringPointer("my-org@example.com")})

			libAssertApexGuruTargetOrg(t, config, "my-org@example.com")
			// The values of the file are kept.
			libAssertConfigWithoutSuppressionsFieldOverrides(t, config)
		})

		t.Run("When YAML config explicitly disables suppressions and targetOrg override is provided, both are applied", func(t *testing.T) {
			config := libMustCreateConfig(t, libValidConfig(t, "config-with-suppressions-disabled.yml"), &CLIOverrides{TargetOrg: libStringPointer("my-org@example.com")})

			libAssertSuppressionsEnabled(t, config, false)
			libAssertApexGuruTargetOrg(t, config, "my-org@example.com")
		})

		t.Run("When both noSuppressions and targetOrg overrides are provided, both are applied", func(t *testing.T) {
			t.Chdir(t.TempDir())

			config := libMustCreateConfig(t, "", &CLIOverrides{NoSuppressions: libBoolPointer(true), TargetOrg: libStringPointer("my-org@example.com")})

			libAssertSuppressionsEnabled(t, config, false)
			libAssertApexGuruTargetOrg(t, config, "my-org@example.com")
		})
	})
}

// ==== CodeAnalyzerConfigFactory.bulk-suppressions.test.ts ====

// libWriteBulkConfig writes code-analyzer.yml with the given contents to a
// temporary folder and returns its path.
func libWriteBulkConfig(t *testing.T, contents string) string {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "code-analyzer.yml")
	if err := os.WriteFile(configPath, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	return configPath
}

func libBulkSuppressionsFor(config *core.CodeAnalyzerConfig, path string) ([]core.BulkSuppressionRule, bool) {
	for _, entry := range config.BulkSuppressions() {
		if entry.Path == path {
			return entry.Rules, true
		}
	}
	return nil, false
}

func libAssertBulkRuleCount(t *testing.T, config *core.CodeAnalyzerConfig, path string, count int) []core.BulkSuppressionRule {
	t.Helper()
	rules, ok := libBulkSuppressionsFor(config, path)
	if !ok {
		t.Fatalf("no bulk suppressions for %s in %+v", path, config.BulkSuppressions())
	}
	if count >= 0 && len(rules) != count {
		t.Fatalf("got %d bulk suppression rules for %s, want %d", len(rules), path, count)
	}
	return rules
}

func libAssertBulkRule(t *testing.T, rule core.BulkSuppressionRule, selector string, max float64, reason string) {
	t.Helper()
	if rule.RuleSelector != selector {
		t.Errorf("got rule_selector %q, want %q", rule.RuleSelector, selector)
	}
	if rule.MaxSuppressedViolations == nil || *rule.MaxSuppressedViolations != max {
		t.Errorf("got max_suppressed_violations %v, want %v", rule.MaxSuppressedViolations, max)
	}
	if rule.Reason != reason {
		t.Errorf("got reason %q, want %q", rule.Reason, reason)
	}
}

func libAssertNoBulkSuppressions(t *testing.T, config *core.CodeAnalyzerConfig) {
	t.Helper()
	if bulk := config.BulkSuppressions(); len(bulk) != 0 {
		t.Errorf("got bulk suppressions %+v, want none", bulk)
	}
}

const libUtilsBulkSuppressionConfig = `
suppressions:
  "src/utils.js":
    - rule_selector: eslint:all
      max_suppressed_violations: 3
`

func TestConfigFactoryBulkSuppressions(t *testing.T) {
	t.Run("When YAML has bulk suppressions without disable_suppressions field, bulk suppressions are loaded", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
ignores:
  files:
    - test_file.xml

suppressions:
  "src/utils.js":
    - rule_selector: eslint:all
      max_suppressed_violations: 3
    - rule_selector: pmd:UnusedMethod
      max_suppressed_violations: 2
      reason: Helper methods for debugging
`)

		config := libMustCreateConfig(t, configPath, nil)

		rules := libAssertBulkRuleCount(t, config, "src/utils.js", 2)
		libAssertBulkRule(t, rules[0], "eslint:all", 3, "")
		libAssertBulkRule(t, rules[1], "pmd:UnusedMethod", 2, "Helper methods for debugging")
		libAssertSuppressionsEnabled(t, config, true)
	})

	t.Run("When YAML has only disable_suppressions (no bulk suppressions), it still works", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
suppressions:
  disable_suppressions: true
`)

		config := libMustCreateConfig(t, configPath, nil)

		libAssertSuppressionsEnabled(t, config, false)
		libAssertNoBulkSuppressions(t, config)
	})

	t.Run("When YAML has both disable_suppressions and bulk suppressions, both are loaded", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
suppressions:
  disable_suppressions: false
  "src/file.js":
    - rule_selector: eslint:all
      max_suppressed_violations: 5
`)

		config := libMustCreateConfig(t, configPath, nil)

		libAssertSuppressionsEnabled(t, config, true)
		rules := libAssertBulkRuleCount(t, config, "src/file.js", -1)
		libAssertBulkRule(t, rules[0], "eslint:all", 5, "")
	})

	t.Run("When YAML has bulk suppressions (no disable_suppressions field) and CLI override, bulk suppressions preserved AND CLI override applies", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, libUtilsBulkSuppressionConfig)

		config := libMustCreateConfig(t, configPath, &CLIOverrides{NoSuppressions: libBoolPointer(true)})

		libAssertBulkRuleCount(t, config, "src/utils.js", 1)
		// The override applies because the file does not set
		// disable_suppressions.
		libAssertSuppressionsEnabled(t, config, false)
	})

	t.Run("When YAML has BOTH bulk suppressions AND disable_suppressions, YAML wins completely (CLI override ignored)", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
suppressions:
  disable_suppressions: false
  "src/utils.js":
    - rule_selector: eslint:all
      max_suppressed_violations: 3
`)

		config := libMustCreateConfig(t, configPath, &CLIOverrides{NoSuppressions: libBoolPointer(true)})

		libAssertBulkRuleCount(t, config, "src/utils.js", 1)
		libAssertSuppressionsEnabled(t, config, true)
	})

	t.Run("BUG #1: When YAML has NO suppressions section at all, CLI override works", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
rules:
  eslint:
    no-console:
      severity: 2
`)

		config := libMustCreateConfig(t, configPath, &CLIOverrides{NoSuppressions: libBoolPointer(true)})

		libAssertSuppressionsEnabled(t, config, false)
		libAssertNoBulkSuppressions(t, config)
	})

	t.Run("When YAML has bulk suppressions (no disable_suppressions) and NO CLI override, uses defaults for disable_suppressions", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, libUtilsBulkSuppressionConfig)

		config := libMustCreateConfig(t, configPath, nil)

		libAssertBulkRuleCount(t, config, "src/utils.js", -1)
		libAssertSuppressionsEnabled(t, config, true)
	})

	t.Run("When YAML has bulk suppressions (no disable_suppressions) and CLI override false, bulk suppressions preserved and enabled", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, libUtilsBulkSuppressionConfig)

		config := libMustCreateConfig(t, configPath, &CLIOverrides{NoSuppressions: libBoolPointer(false)})

		libAssertBulkRuleCount(t, config, "src/utils.js", -1)
		libAssertSuppressionsEnabled(t, config, true)
	})

	t.Run("When YAML has empty suppressions object (only disable_suppressions: true), CLI override ignored", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
suppressions:
  disable_suppressions: true
`)

		config := libMustCreateConfig(t, configPath, &CLIOverrides{NoSuppressions: libBoolPointer(false)})

		libAssertNoBulkSuppressions(t, config)
		libAssertSuppressionsEnabled(t, config, false)
	})

	t.Run("BEHAVIOR: When --no-suppressions flag used, bulk suppression CONFIG is preserved but suppressions are DISABLED", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
suppressions:
  "src/utils.js":
    - rule_selector: eslint:all
      max_suppressed_violations: 3
    - rule_selector: pmd:UnusedMethod
      max_suppressed_violations: 2
`)

		config := libMustCreateConfig(t, configPath, &CLIOverrides{NoSuppressions: libBoolPointer(true)})

		rules := libAssertBulkRuleCount(t, config, "src/utils.js", 2)
		if rules[0].RuleSelector != "eslint:all" {
			t.Errorf("got rule_selector %q, want eslint:all", rules[0].RuleSelector)
		}
		libAssertSuppressionsEnabled(t, config, false)
	})

	t.Run("BUG #1: Multiple file paths with multiple rules each are all loaded", func(t *testing.T) {
		configPath := libWriteBulkConfig(t, `
suppressions:
  "src/file1.js":
    - rule_selector: eslint:no-console
      max_suppressed_violations: 2
    - rule_selector: eslint:no-unused-vars
      max_suppressed_violations: 3
  "src/file2.js":
    - rule_selector: pmd:UnusedMethod
      max_suppressed_violations: 1
  "src/folder/":
    - rule_selector: all
      max_suppressed_violations: 10
`)

		config := libMustCreateConfig(t, configPath, nil)

		if bulk := config.BulkSuppressions(); len(bulk) != 3 {
			t.Fatalf("got %d bulk suppression paths, want 3", len(bulk))
		}
		file1 := libAssertBulkRuleCount(t, config, "src/file1.js", 2)
		file2 := libAssertBulkRuleCount(t, config, "src/file2.js", 1)
		folder := libAssertBulkRuleCount(t, config, "src/folder/", 1)
		if file1[0].RuleSelector != "eslint:no-console" {
			t.Errorf("got %q, want eslint:no-console", file1[0].RuleSelector)
		}
		if file2[0].RuleSelector != "pmd:UnusedMethod" {
			t.Errorf("got %q, want pmd:UnusedMethod", file2[0].RuleSelector)
		}
		if folder[0].MaxSuppressedViolations == nil || *folder[0].MaxSuppressedViolations != 10 {
			t.Errorf("got max_suppressed_violations %v, want 10", folder[0].MaxSuppressedViolations)
		}
	})
}
