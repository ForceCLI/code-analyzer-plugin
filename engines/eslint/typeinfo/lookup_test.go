package typeinfo

import (
	"path/filepath"
	"testing"
)

// checkDefaultProjects checks the default project of files of a workspace,
// by path relative to it; "" is no project.
func checkDefaultProjects(t *testing.T, lookup *ProjectLookup, dir string, want map[string]string) {
	t.Helper()
	for file, config := range want {
		got := lookup.DefaultProject(filepath.Join(dir, file))
		if config != "" {
			config = filepath.Join(dir, config)
		}
		if got != config {
			t.Errorf("%s: project %q, want %q", file, got, config)
		}
	}
}

func TestProjectLookup_finds_the_referenced_project_of_a_solution_style_tsconfig(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":      `{"files": [], "references": [{"path": "./tsconfig.lib.json"}, {"path": "./tsconfig.node.json"}]}`,
		"tsconfig.base.json": `{"compilerOptions": {"strict": true}, "include": ["src/**/*.ts"]}`,
		// The file list of the base configuration is inherited.
		"tsconfig.lib.json":  `{"extends": "./tsconfig.base.json"}`,
		"tsconfig.node.json": `{"include": ["vite.config.ts"]}`,
		"src/a.ts":           "export const a = 1;\n",
		"src/b/c.ts":         "export const c = 1;\n",
		"vite.config.ts":     "export default {};\n",
		"other.ts":           "export const o = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"src/a.ts":       "tsconfig.lib.json",
		"src/b/c.ts":     "tsconfig.lib.json",
		"vite.config.ts": "tsconfig.node.json",
		"other.ts":       "",
	})
}

func TestProjectLookup_names_the_tsconfig_json_of_a_referenced_folder(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":            `{"files": [], "references": [{"path": "packages/a"}]}`,
		"packages/a/tsconfig.json": `{"compilerOptions": {"composite": true}, "include": ["src"]}`,
		"packages/a/src/x.ts":      "export const x = 1;\n",
		"tools/y.ts":               "export const y = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"packages/a/src/x.ts": "packages/a/tsconfig.json",
		"tools/y.ts":          "",
	})
}

func TestProjectLookup_searches_references_of_references_after_the_direct_references(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":        `{"files": [], "references": [{"path": "./tsconfig.mid.json"}, {"path": "./tsconfig.second.json"}]}`,
		"tsconfig.mid.json":    `{"files": [], "references": [{"path": "./tsconfig.leaf.json"}]}`,
		"tsconfig.leaf.json":   `{"include": ["src", "deep"]}`,
		"tsconfig.second.json": `{"include": ["src"]}`,
		"src/a.ts":             "export const a = 1;\n",
		"deep/b.ts":            "export const b = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		// Both the leaf and the second reference have src/a.ts; the second
		// is a direct reference of the solution.
		"src/a.ts":  "tsconfig.second.json",
		"deep/b.ts": "tsconfig.leaf.json",
	})
}

func TestProjectLookup_gives_the_first_reference_that_has_a_file(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":   `{"files": [], "references": [{"path": "./tsconfig.b.json"}, {"path": "./tsconfig.a.json"}]}`,
		"tsconfig.a.json": `{"include": ["src"]}`,
		"tsconfig.b.json": `{"include": ["src"]}`,
		"src/a.ts":        "export const a = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{"src/a.ts": "tsconfig.b.json"})
}

func TestProjectLookup_prefers_a_referenced_project_to_one_that_has_the_file_as_the_source_of_a_reference(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":     `{"include": ["src", "main.ts"], "references": [{"path": "./tsconfig.lib.json"}]}`,
		"tsconfig.lib.json": `{"compilerOptions": {"composite": true}, "include": ["src"]}`,
		"src/a.ts":          "export const a = 1;\n",
		"main.ts":           "export const m = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"src/a.ts": "tsconfig.lib.json",
		"main.ts":  "tsconfig.json",
	})
}

func TestProjectLookup_gives_a_project_that_has_the_file_only_as_the_source_of_a_reference_when_no_other_has_it(t *testing.T) {
	// The referenced configuration lists src/a.ts but cannot be loaded:
	// it disables the loading of references. The root project has the
	// file as the source of its reference and is the default.
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":     `{"compilerOptions": {"disableReferencedProjectLoad": true}, "include": ["src"], "references": [{"path": "./tsconfig.lib.json"}]}`,
		"tsconfig.lib.json": `{"compilerOptions": {"composite": true}, "include": ["src"]}`,
		"src/a.ts":          "export const a = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{"src/a.ts": "tsconfig.json"})
}

func TestProjectLookup_does_not_load_references_with_disableReferencedProjectLoad(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":     `{"compilerOptions": {"disableReferencedProjectLoad": true}, "files": [], "references": [{"path": "./tsconfig.lib.json"}]}`,
		"tsconfig.lib.json": `{"include": ["src"]}`,
		"src/a.ts":          "export const a = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{"src/a.ts": ""})
}

func TestProjectLookup_follows_files_include_and_exclude(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json": `{"files": ["extra/x.ts"], "include": ["src"], "exclude": ["src/gen"], /* comment */}`,
		"src/a.ts":      "export const a = 1;\n",
		"src/gen/g.ts":  "export const g = 1;\n",
		"extra/x.ts":    "export const x = 1;\n",
		"extra/y.ts":    "export const y = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"src/a.ts":     "tsconfig.json",
		"src/gen/g.ts": "",
		"extra/x.ts":   "tsconfig.json",
		"extra/y.ts":   "",
	})
}

func TestProjectLookup_gives_a_project_whose_program_imports_the_file(t *testing.T) {
	// A project that is neither composite nor a solution has the files of
	// its program; a composite project has only its file list.
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":      `{"files": ["src/index.ts"]}`,
		"src/index.ts":       "export { u } from './util';\n",
		"src/util.ts":        "export const u = 1;\n",
		"src/unused.ts":      "export const n = 1;\n",
		"comp/tsconfig.json": `{"compilerOptions": {"composite": true}, "files": ["index.ts"]}`,
		"comp/index.ts":      "export { u } from './util';\n",
		"comp/util.ts":       "export const u = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"src/index.ts":  "tsconfig.json",
		"src/util.ts":   "tsconfig.json",
		"src/unused.ts": "",
		"comp/index.ts": "comp/tsconfig.json",
		"comp/util.ts":  "",
	})
}

func TestProjectLookup_searches_the_configurations_of_ancestor_folders(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":                `{"include": ["packages/*/scripts"]}`,
		"packages/a/tsconfig.json":     `{"include": ["src"]}`,
		"packages/a/src/x.ts":          "export const x = 1;\n",
		"packages/a/scripts/s.ts":      "export const s = 1;\n",
		"packages/b/tsconfig.json":     `{"compilerOptions": {"disableSolutionSearching": true}, "include": ["src"]}`,
		"packages/b/scripts/s.ts":      "export const s = 1;\n",
		"packages/c/tsconfig.json":     `{"files": [], "references": [{"path": "./tsconfig.app.json"}]}`,
		"packages/c/tsconfig.app.json": `{"include": ["src"]}`,
		"packages/c/scripts/s.ts":      "export const s = 1;\n",
		"packages/c/src/y.ts":          "export const y = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"packages/a/src/x.ts":     "packages/a/tsconfig.json",
		"packages/a/scripts/s.ts": "tsconfig.json",
		"packages/b/scripts/s.ts": "",
		"packages/c/src/y.ts":     "packages/c/tsconfig.app.json",
		"packages/c/scripts/s.ts": "tsconfig.json",
	})
}

func TestProjectLookup_searches_a_jsconfig_json_after_the_tsconfig_json_of_a_folder(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a/tsconfig.json": `{"include": ["src"]}`,
		"a/jsconfig.json": `{"include": ["lib"]}`,
		"a/src/x.ts":      "export const x = 1;\n",
		"a/lib/y.ts":      "export const y = 1;\n",
		"b/jsconfig.json": `{"include": ["*.ts"]}`,
		"b/z.ts":          "export const z = 1;\n",
	})
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{
		"a/src/x.ts": "a/tsconfig.json",
		"a/lib/y.ts": "a/jsconfig.json",
		"b/z.ts":     "b/jsconfig.json",
	})
}

func TestProjectLookup_stops_the_search_at_the_project_root_path(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json":         `{"include": ["**/*.ts"]}`,
		"sub/a.ts":              "export const a = 1;\n",
		"other/b.ts":            "export const b = 1;\n",
		"node_modules/pkg/c.ts": "export const c = 1;\n",
	})
	// A file inside the project root path finds only the configurations
	// inside it; a file outside it finds any.
	checkDefaultProjects(t, NewProjectLookup(filepath.Join(dir, "sub")), dir, map[string]string{
		"sub/a.ts":   "",
		"other/b.ts": "tsconfig.json",
	})
	checkDefaultProjects(t, NewProjectLookup(dir), dir, map[string]string{"sub/a.ts": "tsconfig.json"})
	// The search ends at a node_modules folder.
	checkDefaultProjects(t, NewProjectLookup(""), dir, map[string]string{"node_modules/pkg/c.ts": ""})
}

func TestProjectLookup_finds_no_project_without_a_configuration(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.ts": "export const a = 1;\n"})
	checkDefaultProjects(t, NewProjectLookup(dir), dir, map[string]string{"a.ts": ""})
}
