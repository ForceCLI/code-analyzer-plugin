package importplugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// TestImportType_gives_the_types_of_eslint_plugin_import checks importType,
// isExternalModule (with no resolved path), isScoped and isScopedMain
// against testdata/importtype_cases.json, which records what
// eslint-plugin-import 2.32.0's lib/core/importType.js gives for module
// names from tests/files/foo.js with several settings, run in testdata.
func TestImportType_gives_the_types_of_eslint_plugin_import(t *testing.T) {
	data, err := os.ReadFile("testdata/importtype_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name       string         `json:"name"`
		Settings   map[string]any `json:"settings"`
		Type       string         `json:"type"`
		External   bool           `json:"external"`
		Scoped     bool           `json:"scoped"`
		ScopedMain bool           `json:"scopedMain"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(testdata)
	file := filepath.Join(testdata, "tests", "files", "foo.js")
	for _, c := range cases {
		settings := map[string]any{}
		for k, v := range c.Settings {
			settings[k] = v
		}
		if resolver, ok := settings["import/resolver"].(map[string]any); ok {
			node := resolver["node"].(map[string]any)
			var paths []any
			for _, p := range node["paths"].([]any) {
				paths = append(paths, strings.Replace(p.(string), "<testdata>", testdata, 1))
			}
			settings["import/resolver"] = map[string]any{"node": map[string]any{"paths": paths}}
		}
		ctx := &linter.RuleContext{Settings: settings, Filename: file, PhysicalFilename: file}
		if got := importType(c.Name, ctx); got != c.Type {
			t.Errorf("importType(%q) with %v = %q, want %q", c.Name, c.Settings, got, c.Type)
		}
		if got := isExternalModule(c.Name, "", ctx); got != c.External {
			t.Errorf("isExternalModule(%q) with %v = %v, want %v", c.Name, c.Settings, got, c.External)
		}
		if got := isScoped(c.Name); got != c.Scoped {
			t.Errorf("isScoped(%q) = %v, want %v", c.Name, got, c.Scoped)
		}
		if got := isScopedMain(c.Name); got != c.ScopedMain {
			t.Errorf("isScopedMain(%q) = %v, want %v", c.Name, got, c.ScopedMain)
		}
	}
}
