package eslint

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type sfUserConfigCase struct {
	Name         string         `json:"name"`
	Workspace    string         `json:"workspace"`
	Config       map[string]any `json:"config"`
	Rules        []string       `json:"rules"`
	Violations   []string       `json:"violations"`
	EngineFailed bool           `json:"engineFailed"`
}

// userConfigCaseErrors are the errors this port gives for the cases in
// which sf's eslint engine fails; {ws} is the workspace folder. sf gives
// the same first lines, followed by a stack trace and the ESLint options,
// except for misc_rejected, which sf applies.
var userConfigCaseErrors = map[string]string{
	"sev_nojs_nolwc": "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile(\"{ws}/force-app/lwc/widget/widget.js\")':\n" +
		`  | TypeError: Key "rules": Key "@lwc/lwc/no-inner-html": Could not find plugin "@lwc/lwc" in configuration.`,
	"misc_rejected": "The ESLint configuration file '{ws}/rejected.config.mjs' cannot be applied. This port of the eslint engine reads flat configuration files without running them, " +
		"and it does not support a conditional expression at line 1, column 15.\n" +
		"To analyze with the base configuration only, remove the eslint_config_file value from the eslint engine configuration in your Code Analyzer configuration file.",
	"misc_unknown_on": "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile':\n" +
		`  | TypeError: Key "rules": Key "no-conditional-expect": Could not find "no-conditional-expect" in plugin "@".`,
	"misc_plugin_missing": "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile':\n" +
		`  | TypeError: Key "rules": Key "@lwc/lwc/no-api-reassignments": Could not find plugin "@lwc/lwc" in configuration.`,
	"misc_invalid_options": "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile':\n" +
		"  | Error: Key \"rules\": Key \"eqeqeq\":\n" +
		"  | \tValue \"sometimes\" should be equal to one of the allowed values.\n" +
		"  | \tValue \"sometimes\" should be equal to one of the allowed values.\n" +
		"  | \tValue [\"sometimes\"] should match some schema in anyOf.\n  | ",
	"misc_invalid_severity": "The eslint engine encountered an unexpected error thrown from 'ESLint.calculateConfigForFile':\n" +
		`  | ConfigError: Config "my rules": Key "rules": Key "eqeqeq": Expected severity of "off", 0, "warn", 1, "error", or 2.`,
}

// userConfigDifference is a violation that the port reports differently
// from sf because it does not reproduce an upstream bug
// (testdata/userFlatConfigs/port_differences.json).
type userConfigDifference struct {
	Case  string `json:"case"`
	SF    string `json:"sf"`
	Port  string `json:"port"`
	Cause string `json:"cause"`
}

// TestUserFlatConfigs_match_code_analyzer compares the rules and
// violations of the workspaces of testdata/userFlatConfigs with those of
// sf code-analyzer 5.17.0 (testdata/userFlatConfigs/sf_results.json),
// leaving out the violations of rules that are not ported. In the recorded
// violations, {ws} stands for the workspace folder, which the React
// Compiler rules' messages for TypeScript files contain; a violation of
// port_differences.json is expected in the port's form.
func TestUserFlatConfigs_match_code_analyzer(t *testing.T) {
	data, err := os.ReadFile(testDataPath(t, "userFlatConfigs", "sf_results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var results struct {
		Cases []sfUserConfigCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &results); err != nil {
		t.Fatal(err)
	}
	if len(results.Cases) == 0 {
		t.Fatal("no cases")
	}
	data, err = os.ReadFile(testDataPath(t, "userFlatConfigs", "port_differences.json"))
	if err != nil {
		t.Fatal(err)
	}
	var documented struct {
		Differences []userConfigDifference `json:"differences"`
	}
	if err := json.Unmarshal(data, &documented); err != nil {
		t.Fatal(err)
	}
	for _, c := range results.Cases {
		t.Run(c.Name, func(t *testing.T) {
			ws := testDataPath(t, "userFlatConfigs", c.Workspace)
			t.Chdir(ws)
			config := defaultConfigForTesting(t)
			config.ConfigRoot = t.TempDir()
			for key, value := range c.Config {
				switch key {
				case "eslint_config_file":
					config.ESLintConfigFile = filepath.Join(ws, value.(string))
				case "disable_javascript_base_config":
					config.DisableJavaScriptBaseConfig = value.(bool)
				case "disable_lwc_base_config":
					config.DisableLWCBaseConfig = value.(bool)
				case "disable_react_base_config":
					config.DisableReactBaseConfig = value.(bool)
				case "auto_discover_eslint_config":
					config.AutoDiscoverESLintConfig = value.(bool)
				default:
					t.Fatalf("unknown field %s", key)
				}
			}
			engine := createEngineFromPlugin(t, config)
			descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, newWorkspace(ws)))
			if want, ok := userConfigCaseErrors[c.Name]; ok {
				expectError(t, err, strings.ReplaceAll(want, "{ws}", ws))
				return
			}
			if c.EngineFailed {
				t.Fatalf("sf's engine failed; the expected error is missing")
			}
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, d := range descriptions {
				names = append(names, d.Name)
			}
			if !slices.Equal(names, c.Rules) {
				t.Errorf("rules differ: %d, sf %d\nonly port: %v\nonly sf: %v", len(names), len(c.Rules), missing(c.Rules, names), missing(names, c.Rules))
			}
			run, err := engine.RunRules(context.Background(), names, runOptions(t, newWorkspace(ws)))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, v := range run.Violations {
				l := v.CodeLocations[v.PrimaryLocationIndex]
				file, _ := filepath.Rel(ws, l.File)
				got = append(got, fmt.Sprintf("%s %s:%d:%d %s", v.RuleName, filepath.ToSlash(file), l.StartLine, l.StartColumn, v.Message))
			}
			slices.Sort(got)
			var want []string
			applied := 0
			for _, v := range c.Violations {
				if !isPorted(strings.SplitN(v, " ", 2)[0]) {
					continue
				}
				for _, d := range documented.Differences {
					if d.Case == c.Name && d.SF == v {
						t.Logf("documented difference: %s", d.Cause)
						v = d.Port
						applied++
					}
				}
				want = append(want, strings.ReplaceAll(v, "{ws}", ws))
			}
			slices.Sort(want)
			for _, d := range documented.Differences {
				if d.Case == c.Name {
					applied--
				}
			}
			if applied != 0 {
				t.Errorf("a documented difference of %s matches no recorded violation", c.Name)
			}
			if !slices.Equal(got, want) {
				t.Errorf("violations differ\nonly port: %v\nonly sf: %v", missing(want, got), missing(got, want))
			}
		})
	}
}

// missing returns the elements of b that a lacks.
func missing(a, b []string) []string {
	var result []string
	for _, x := range b {
		if !slices.Contains(a, x) {
			result = append(result, x)
		}
	}
	return result
}
