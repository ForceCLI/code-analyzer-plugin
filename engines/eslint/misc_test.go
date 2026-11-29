package eslint

// Tests transcribed from test/misc.test.ts (the base directory of a
// workspace) and test/utils.test.ts (isExecutableConfigFile and the
// warning messages) of the upstream engine.  The ESLint options test of
// misc.test.ts and the makeUnique and makeStringifiable tests of
// utils.test.ts are not ported: this port has no ESLint options, and
// those helpers are not ported as functions of their own.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestESLintWorkspace_BaseDirectory(t *testing.T) {
	testData := testDataPath(t)
	current := testDataPath(t, "workspaceWithUnparsableCode")
	exts := FileExtensions{JavaScript: []string{".js"}, TypeScript: []string{".ts"}, HTML: []string{".html"}, CSS: []string{".css"}, Other: []string{}}
	flatConfigJS := filepath.Join(testData, "workspaceWithFlatConfigJs", "eslint.config.js")
	for _, c := range []struct {
		name             string
		files            []string
		targets          []string
		configRoot       string
		eslintConfigFile string
		want             string
	}{
		{"no relevant files: the current folder", []string{testData}, []string{filepath.Join(testData, "tsconfig.json")}, packageFolder, "", current},
		{"files under the folder of the eslint config file: that folder",
			[]string{filepath.Join(testData, "workspaceWithFlatConfigJs", "dummy1.js"), filepath.Join(testData, "workspaceWithFlatConfigJs", "dummy2.ts")}, nil,
			packageFolder, flatConfigJS, filepath.Join(testData, "workspaceWithFlatConfigJs")},
		{"files under the config root but not the folder of the eslint config file: the config root",
			[]string{filepath.Join(testData, "workspaceWithFlatConfigJs", "dummy1.js"), filepath.Join(testData, "workspaceWithFlatConfigMjs", "dummy1.js")}, nil,
			testData, flatConfigJS, testData},
		{"files only under the current folder: the current folder",
			[]string{filepath.Join(current, "unparsableFile.js")}, nil,
			filepath.Join(testData, "workspaceWithInvalidFlatConfig"), flatConfigJS, current},
		{"files under none of those folders: their common parent folder",
			[]string{filepath.Join(testData, "workspace_NoCustomConfig"), filepath.Join(testData, "workspaceWithFlatConfigMjs"), packageFolder}, nil,
			filepath.Join(testData, "workspaceWithInvalidFlatConfig"), flatConfigJS, packageFolder},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(current)
			ws := newESLintWorkspace(newWorkspaceWithTargets(c.files, c.targets), c.configRoot, exts, c.eslintConfigFile)
			got, err := ws.BaseDirectory()
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("base directory = %s, want %s", got, c.want)
			}
		})
	}
}

func TestIsExecutableConfigFile(t *testing.T) {
	for _, name := range []string{"eslint.config.js", "eslint.config.cjs", "eslint.config.mjs", ".eslintrc.js", ".eslintrc.cjs",
		"ESLINT.CONFIG.JS", "ESLINT.CONFIG.CJS", "ESLINT.CONFIG.MJS", "/some/abs/path/eslint.config.cjs"} {
		if !IsExecutableConfigFile(name) {
			t.Errorf("%s is not executable", name)
		}
	}
	for _, name := range []string{".eslintrc.json", ".eslintrc.yaml", ".eslintrc.yml", ".eslintignore", "/some/abs/path/.eslintrc.json"} {
		if IsExecutableConfigFile(name) {
			t.Errorf("%s is executable", name)
		}
	}
}

func TestConfigFileWarningMessages_contain_the_file(t *testing.T) {
	for _, id := range []string{"SkippedAutoDiscoveredExecutableConfigFile", "ExplicitExecutableConfigFileWillExecute"} {
		if msg := getMessage(id, "eslint.config.cjs"); !strings.Contains(msg, "eslint.config.cjs") {
			t.Errorf("%s: %q", id, msg)
		}
	}
}

func TestConfigArray_applies_the_default_ignore_patterns_of_ESLint(t *testing.T) {
	base := filepath.FromSlash("/project")
	configs := newConfigArray(base, createBaseConfigArray(DefaultConfig()), nil)
	for _, c := range []struct {
		file string
		want bool
	}{
		{"/project/a.js", false},
		{"/project/src/a.js", false},
		{"/project/node_modules/a.js", true},
		{"/project/src/node_modules/x/a.js", true},
		{"/project/node_modules.js", false},
		{"/project/.git/a.js", true},
		{"/project/src/.git/a.js", false},
		{"/other/a.js", true},
	} {
		if got := configs.status(filepath.FromSlash(c.file)) != statusMatched; got != c.want {
			t.Errorf("ignored(%s) = %v, want %v", c.file, got, c.want)
		}
	}
}
