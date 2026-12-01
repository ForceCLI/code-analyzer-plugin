package eslint

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunRules_runs_the_rules_of_eslint_css_that_a_user_configuration_turns_on(t *testing.T) {
	ws := t.TempDir()
	files := map[string]string{
		"eslint.config.mjs": "export default [{files: ['**/*.css'], rules: {\n" +
			"\t'css/no-empty-blocks': 'error',\n" +
			"\t'css/no-invalid-properties': 'error',\n" +
			"\t'css/no-important': 'warn',\n" +
			"\t'css/no-invalid-at-rules': 'error',\n" +
			"\t'css/use-layers': ['error', {requireImportLayers: false}],\n" +
			"}}];\n",
		"a.css": "a {}\nb { colr: red; width: 10px !important; }\n@foo;\n@layer x { c { width: 1px } }\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(ws, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := defaultConfigForTesting(t)
	config.ConfigRoot = t.TempDir()
	config.ESLintConfigFile = filepath.Join(ws, "eslint.config.mjs")
	engine := createEngineFromPlugin(t, config)
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, newWorkspace(ws)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range descriptions {
		if strings.HasPrefix(d.Name, "css/") {
			names = append(names, d.Name)
		}
	}
	wantNames := []string{"css/no-empty-blocks", "css/no-important", "css/no-invalid-at-rules", "css/no-invalid-properties", "css/use-layers"}
	if !slices.Equal(names, wantNames) {
		t.Fatalf("described css rules %v, want %v", names, wantNames)
	}
	results, err := engine.RunRules(context.Background(), names, runOptions(t, newWorkspace(ws)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range results.Violations {
		l := v.CodeLocations[v.PrimaryLocationIndex]
		got = append(got, fmt.Sprintf("%s %d:%d-%d:%d %s", v.RuleName, l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	slices.Sort(got)
	want := []string{
		"css/no-empty-blocks 1:3-1:5 Unexpected empty block found.",
		"css/no-important 2:28-2:38 Unexpected !important flag found.",
		"css/no-invalid-at-rules 3:1-3:5 Unknown at-rule '@foo' found.",
		"css/no-invalid-properties 2:5-2:9 Unknown property 'colr' found.",
		"css/use-layers 1:1-1:5 Expected rule to be within a layer.",
		"css/use-layers 2:1-2:41 Expected rule to be within a layer.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("violations\n got %s\nwant %s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
