package eslint

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func writeTypedWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRunRules_runs_rules_that_require_type_information_with_the_program_of_the_project(t *testing.T) {
	dir := writeTypedWorkspace(t, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"strict": true, "lib": ["es2022"]}, "include": ["src"]}`,
		"src/a.ts":      "export async function f(): Promise<number> { return 1; }\n",
		"src/b.ts":      "import { f } from './a';\nf();\ndeclare const s: string;\nexport const m = s as string;\n",
	})
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results, err := engine.RunRules(context.Background(), []string{"@typescript-eslint/no-floating-promises", "@typescript-eslint/no-unnecessary-type-assertion"}, runOptions(t, newWorkspace(dir)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range results.Violations {
		got = append(got, v.RuleName+" "+filepath.Base(v.CodeLocations[0].File))
	}
	slices.Sort(got)
	want := []string{"@typescript-eslint/no-floating-promises b.ts", "@typescript-eslint/no-unnecessary-type-assertion b.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("violations %v\nwant %v", got, want)
	}
}

func TestRunRules_gives_the_project_service_error_for_a_file_that_the_project_does_not_have(t *testing.T) {
	// The configuration extends one that sets "include", which it
	// inherits. Without a lib, TypeScript 5.9's ES5 lib does not declare
	// the Promise constructor.
	dir := writeTypedWorkspace(t, map[string]string{
		"base.json":     `{"compilerOptions": {"lib": ["es2015"]}, "include": ["src"]}`,
		"tsconfig.json": `{"extends": "./base.json"}`,
		"src/a.ts":      "Promise.resolve(1);\n",
		"other/b.ts":    "Promise.resolve(1);\n",
	})
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results, err := engine.RunRules(context.Background(), []string{"@typescript-eslint/no-floating-promises"}, runOptions(t, newWorkspace(dir)))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 1 || filepath.Base(results.Violations[0].CodeLocations[0].File) != "a.ts" {
		t.Errorf("violations %v", results.Violations)
	}
	if errors := events.logMessages(engineapi.LogLevelError); !strings.Contains(errors, filepath.Join(dir, "other", "b.ts")+" was not found by the project service") {
		t.Errorf("no project service error for b.ts: %s", errors)
	}
}

func TestRunRules_lints_a_file_of_a_solution_style_tsconfig_with_the_program_of_the_referenced_project(t *testing.T) {
	// The root tsconfig.json lists no files and references the
	// configuration that has them. The project service gives src/a.ts the
	// program of tsconfig.lib.json, whose lib declares the Promise
	// constructor; other.ts is in no project.
	dir := writeTypedWorkspace(t, map[string]string{
		"tsconfig.json":     `{"files": [], "references": [{"path": "./tsconfig.lib.json"}]}`,
		"tsconfig.lib.json": `{"compilerOptions": {"lib": ["es2022"]}, "include": ["src"]}`,
		"src/a.ts":          "Promise.resolve(1);\n",
		"other.ts":          "Promise.resolve(1);\n",
	})
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results, err := engine.RunRules(context.Background(), []string{"@typescript-eslint/no-floating-promises"}, runOptions(t, newWorkspace(dir)))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 1 || results.Violations[0].CodeLocations[0].File != filepath.Join(dir, "src", "a.ts") {
		t.Errorf("violations %v", results.Violations)
	}
	errors := events.logMessages(engineapi.LogLevelError)
	if !strings.Contains(errors, filepath.Join(dir, "other.ts")+" was not found by the project service") {
		t.Errorf("no project service error for other.ts: %s", errors)
	}
	if strings.Contains(errors, filepath.Join(dir, "src", "a.ts")) {
		t.Errorf("error for src/a.ts: %s", errors)
	}
}

func TestRunRules_takes_the_jsx_fragment_name_of_the_scope_analysis_from_the_project(t *testing.T) {
	// No rule requires type information, but the project service gives
	// the file a program, whose jsxFragmentFactory makes <></> a reference
	// to Frag, as @typescript-eslint/parser does. The factory h is reported
	// by upstream as well.
	dir := writeTypedWorkspace(t, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"jsx": "react", "jsxFactory": "h.createElement", "jsxFragmentFactory": "Frag.x"}}`,
		"a.tsx":         "import { h, Frag } from './lib';\nexport const a = <><div /></>;\n",
		"lib.ts":        "export const h = { createElement: () => null };\nexport const Frag = { x: 1 };\n",
	})
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results, err := engine.RunRules(context.Background(), []string{"@typescript-eslint/no-unused-vars"}, runOptions(t, newWorkspace(dir)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range results.Violations {
		got = append(got, v.Message)
	}
	if want := []string{"'h' is defined but never used."}; !slices.Equal(got, want) {
		t.Errorf("violations %q\nwant %q", got, want)
	}
}
