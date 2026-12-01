package jest_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jest"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_plugin_rule_tests runs the cases of eslint-plugin-jest
// 29.16.0's tests (src/rules/__tests__/<rule>.test.ts, in testdata) and the
// cases of testdata/cases/extra-cases.js (in testdata/extra) with the
// messages the installed plugin reports for them with code analyzer's
// Babel options, and the cases of the tests with @typescript-eslint/parser
// (in testdata/typescript, those of the rules that require type
// information with the program of testdata/typed/fixtures), except the
// documented differences of testdata/differences.json.
func TestRules_match_plugin_rule_tests(t *testing.T) {
	var names []string
	for name := range jest.Rules {
		names = append(names, name)
	}
	sort.Strings(names)
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	for _, name := range names {
		file := strings.TrimPrefix(name, "jest/") + ".json"
		if name == "jest/no-deprecated-functions" {
			// TestNoDeprecatedFunctions_matches_plugin_rule_tests runs
			// these cases with the jest version their tests detect.
			continue
		}
		if name == "jest/no-large-snapshots" {
			// TestNoLargeSnapshots_matches_plugin_rule_tests_with_their_regular_expressions
			// runs these cases with the regular expressions of their
			// options, which the recording writes as {}.
			continue
		}
		if name == "jest/valid-mock-module-path" {
			// TestValidMockModulePath_matches_plugin_rule_tests runs
			// these cases with the files they name.
			continue
		}
		t.Run(name, func(t *testing.T) {
			ruletest.Run(t, "testdata/"+file, differences...)
			if _, err := os.Stat("testdata/extra/" + file); err == nil {
				t.Run("extra", func(t *testing.T) {
					ruletest.Run(t, "testdata/extra/"+file, differences...)
				})
			}
			if _, err := os.Stat("testdata/typescript/" + file); err == nil {
				t.Run("typescript", func(t *testing.T) {
					ruletest.RunTS(t, "testdata/typescript/"+file, nil, nil, differences...)
				})
			}
		})
	}
}

// detectedVersionCase is the jest version that the upstream test's mock
// of detectJestVersion gives a case (generate/extract-jest-rule-cases.js).
type detectedVersionCase struct {
	DetectedJestVersion    *float64 `json:"detectedJestVersion"`
	DetectJestVersionError string   `json:"detectJestVersionError"`
}

// TestNoDeprecatedFunctions_matches_plugin_rule_tests runs the cases of
// no-deprecated-functions. A case of the upstream tests that mock
// detectJestVersion gets the mocked version; the other cases were
// recorded where the plugin finds no jest package, so the detection
// fails for them.
func TestNoDeprecatedFunctions_matches_plugin_rule_tests(t *testing.T) {
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	for _, path := range []string{"testdata/no-deprecated-functions.json", "testdata/extra/no-deprecated-functions.json"} {
		t.Run(path, func(t *testing.T) {
			f := ruletest.Load(t, path)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var detected struct {
				Cases []detectedVersionCase `json:"cases"`
			}
			if err := json.Unmarshal(data, &detected); err != nil {
				t.Fatal(err)
			}
			for i, c := range f.Cases {
				t.Run(fmt.Sprintf("%d %q", i, c.Code), func(t *testing.T) {
					d := detected.Cases[i]
					defer jest.SetJestVersionDetector(func() (float64, error) {
						switch {
						case d.DetectedJestVersion != nil:
							return *d.DetectedJestVersion, nil
						case d.DetectJestVersionError != "":
							return 0, errors.New(d.DetectJestVersionError)
						}
						return 0, errors.New("Unable to detect Jest version - please ensure jest package is installed, or otherwise set version explicitly")
					})()
					got, err := ruletest.Verify(t, f.Rule, c)
					if diff := ruletest.FindDifference(differences, path, c); diff != nil {
						ruletest.CheckDifference(t, c, diff, got, err)
						return
					}
					if c.Error != "" {
						if err == nil || strings.SplitN(err.Error(), "\n", 2)[0] != c.Error {
							t.Errorf("ESLint throws %q, got %v", c.Error, err)
						}
						return
					}
					if err != nil {
						t.Fatalf("Verify: %v", err)
					}
					if got == nil {
						got = []ruletest.Message{}
					}
					want := c.Messages
					if want == nil {
						want = []ruletest.Message{}
					}
					if !reflect.DeepEqual(got, want) {
						g, _ := json.Marshal(got)
						w, _ := json.Marshal(want)
						t.Errorf("settings %v:\n got %s\nwant %s", c.Settings, g, w)
					}
				})
			}
		})
	}
}

// TestDetectInstalledJestVersion_reads_the_major_version_of_jest_in_NODE_PATH
// checks the lookup of jest/package.json in the folders of NODE_PATH.
func TestDetectInstalledJestVersion_reads_the_major_version_of_jest_in_NODE_PATH(t *testing.T) {
	empty := t.TempDir()
	withJest := t.TempDir()
	if err := os.MkdirAll(filepath.Join(withJest, "jest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(withJest, "jest", "package.json"), []byte(`{"name": "jest", "version": "29.7.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", empty)
	t.Setenv("NODE_PATH", empty+string(os.PathListSeparator)+withJest)
	version, err := jest.DetectInstalledJestVersion()
	if err != nil || version != 29 {
		t.Errorf("version %v, error %v; want 29", version, err)
	}
}

// TestDetectInstalledJestVersion_fails_without_a_jest_package checks the
// error when no folder has jest/package.json, or when the version is not
// a string.
func TestDetectInstalledJestVersion_fails_without_a_jest_package(t *testing.T) {
	const message = "Unable to detect Jest version - please ensure jest package is installed, or otherwise set version explicitly"
	empty := t.TempDir()
	numeric := t.TempDir()
	if err := os.MkdirAll(filepath.Join(numeric, "jest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(numeric, "jest", "package.json"), []byte(`{"version": 29}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", empty)
	for _, nodePath := range []string{empty, numeric} {
		t.Setenv("NODE_PATH", nodePath)
		if _, err := jest.DetectInstalledJestVersion(); err == nil || err.Error() != message {
			t.Errorf("NODE_PATH %s: error %v, want %q", nodePath, err, message)
		}
	}
}
