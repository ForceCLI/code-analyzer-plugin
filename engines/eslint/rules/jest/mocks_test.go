package jest_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jest"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// installedPackages are the files of the packages in the node_modules
// folder of the installed plugin that the cases of valid-mock-module-path
// name (eslint 9.39.5, jackspeak 3.4.3, esutils 2.0.3 and semver 7.8.5),
// with the package.json fields that resolution reads. jest-util and
// @doesnotexist/module are not installed.
var installedPackages = map[string]string{
	"eslint/package.json":                   `{"name": "eslint", "main": "./lib/api.js", "exports": {".": {"types": "./lib/types/index.d.ts", "default": "./lib/api.js"}, "./config": {"types": "./lib/types/config-api.d.ts", "default": "./lib/config-api.js"}, "./package.json": "./package.json", "./use-at-your-own-risk": {"types": "./lib/types/use-at-your-own-risk.d.ts", "default": "./lib/unsupported-api.js"}, "./rules": {"types": "./lib/types/rules.d.ts"}, "./universal": {"types": "./lib/types/universal.d.ts", "default": "./lib/universal.js"}}}`,
	"eslint/lib/api.js":                     "",
	"eslint/lib/config-api.js":              "",
	"eslint/lib/unsupported-api.js":         "",
	"eslint/lib/universal.js":               "",
	"jackspeak/package.json":                `{"name": "jackspeak", "main": "./dist/commonjs/index.js", "exports": {"./package.json": "./package.json", ".": {"import": {"types": "./dist/esm/index.d.ts", "default": "./dist/esm/index.js"}, "require": {"types": "./dist/commonjs/index.d.ts", "default": "./dist/commonjs/index.js"}}}}`,
	"jackspeak/dist/commonjs/index.js":      "",
	"jackspeak/dist/commonjs/parse-args.js": "",
	"jackspeak/dist/esm/index.js":           "",
	"esutils/package.json":                  `{"name": "esutils", "main": "lib/utils.js"}`,
	"esutils/lib/utils.js":                  "",
	"esutils/lib/code.js":                   "",
	"semver/package.json":                   `{"name": "semver", "main": "index.js"}`,
	"semver/index.js":                       "",
	"semver/functions/parse.js":             "",
}

func writeInstalledPackages(t *testing.T) string {
	t.Helper()
	nodeModules := filepath.Join(t.TempDir(), "node_modules")
	for name, content := range installedPackages {
		file := filepath.Join(nodeModules, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return nodeModules
}

// TestValidMockModulePath_matches_plugin_rule_tests runs the cases of
// valid-mock-module-path with the files they name: the recorded file
// names are relative to testdata/typed, whose fixtures folder the
// relative module paths of the cases name. Bare module names are looked
// up in a node_modules folder with the files of the installed packages
// that the cases name.
func TestValidMockModulePath_matches_plugin_rule_tests(t *testing.T) {
	defer jest.SetModuleLookupPaths([]string{writeInstalledPackages(t)})()
	typed, err := filepath.Abs("testdata/typed")
	if err != nil {
		t.Fatal(err)
	}
	differences := ruletest.LoadDifferences(t, "testdata/differences.json")
	for _, path := range []string{"testdata/valid-mock-module-path.json", "testdata/extra/valid-mock-module-path.json"} {
		t.Run(path, func(t *testing.T) {
			f := ruletest.Load(t, path)
			for i, c := range f.Cases {
				t.Run(fmt.Sprintf("%d %q", i, c.Code), func(t *testing.T) {
					if c.Filename != "" {
						c.Filename = filepath.Join(typed, c.Filename)
					}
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
						t.Errorf("options %v:\n got %s\nwant %s", c.Options, g, w)
					}
				})
			}
		})
	}
}
