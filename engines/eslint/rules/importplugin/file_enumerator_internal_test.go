package importplugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The expected values come from the ignore 5.3.2, glob-parent 6.0.2 and
// is-glob 4.0.3 packages that code analyzer installs.

func TestIgnorePackage_matches_the_ignore_package(t *testing.T) {
	cases := []struct {
		patterns []string
		results  map[string]bool
	}{
		{
			[]string{".*", "!.eslintrc.*", "!../", "/**/node_modules/*"},
			map[string]bool{"a/node_modules/x.js": true, "node_modules/x.js": true, ".hidden/a.js": true, "src/.eslintrc.js": false, "../out.js": false, "src/a.js": false, "node_modules/": false},
		},
		{
			[]string{"skipped.js"},
			map[string]bool{"skipped.js": true, "dir/skipped.js": true, "skipped.jsx": false},
		},
		{
			[]string{"/build/", "!build/keep.js", "*.min.js", "docs/**", "a?c.js", "[ab].js", `\#hash.js`, "trailing.js  "},
			map[string]bool{"build/x.js": true, "build/": true, "build/keep.js": true, "x.min.js": true, "lib/x.MIN.JS": true, "docs/a/b.js": true, "docs": false, "abc.js": true, "a.js": true, "c.js": false, "#hash.js": true, "trailing.js": true},
		},
	}
	for _, c := range cases {
		ig := &ignorePkg{}
		ig.add(c.patterns)
		for path, want := range c.results {
			if got := ig.ignores(path); got != want {
				t.Errorf("patterns %q, path %q: got %v, want %v", c.patterns, path, got, want)
			}
		}
	}
}

func TestGlobParent_and_isGlob_match_glob_parent_and_is_glob(t *testing.T) {
	cases := []struct {
		pattern, parent string
		glob            bool
	}{
		{"a/b/**/*.js", "a/b", true},
		{"/abs/x/*.js", "/abs/x", true},
		{"a/{b,c}/d", "a", true},
		{"a/b/c.js", "a/b", false},
		{`\*a/b`, "*a", false},
		{"a/(b|c)/d", "a", true},
		{"[a/b]/c", ".", true},
	}
	for _, c := range cases {
		if got := eslintrcGlobParent(c.pattern); got != c.parent {
			t.Errorf("eslintrcGlobParent(%q) = %q, want %q", c.pattern, got, c.parent)
		}
		if got := isGlob(c.pattern); got != c.glob {
			t.Errorf("isGlob(%q) = %v, want %v", c.pattern, got, c.glob)
		}
	}
}

// eslintrcListPanic returns the value unusedListFiles panics with.
func eslintrcListPanic(patterns []string) (r any) {
	defer func() { r = recover() }()
	unusedListFiles(patterns, []string{".js"})
	return nil
}

func TestUnusedListFiles_without_an_eslintrc_file_throws_the_rules_error_about_flat_config(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.js"), []byte("export const a = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	r := eslintrcListPanic([]string{dir})
	err, ok := r.(error)
	if !ok || !strings.Contains(err.Error(), "the import/no-unused-modules rule requires an .eslintrc file") {
		t.Fatalf("got %v, want the flat config error", r)
	}
	t.Setenv("ESLINT_USE_FLAT_CONFIG", "false")
	r = eslintrcListPanic([]string{dir})
	if err, ok := r.(error); !ok || err.Error() != "No ESLint configuration found in "+dir+"." {
		t.Fatalf("got %v, want ESLint's error for a folder without configuration", r)
	}
}

func TestUnusedListFiles_with_an_eslintignore_file_in_the_working_directory_lists_files_without_an_eslintrc_file(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"a.js": "", "skip.js": "", ".eslintignore": "# comment\nskip.js\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	files := unusedListFiles([]string{dir}, []string{".js"})
	if len(files) != 1 || files[0].filename != filepath.Join(dir, "a.js") {
		t.Fatalf("got %v, want a.js only", files)
	}
}

func TestUnusedListFiles_takes_the_ignore_patterns_of_a_json_eslintrc_file_and_stops_at_root(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		".eslintrc.json":        `{"ignorePatterns": ["outer.js"]}`,
		"sub/.eslintrc.yml":     "root: true\nignorePatterns:\n  - inner.js\n",
		"sub/inner.js":          "",
		"sub/outer.js":          "",
		"sub/kept.js":           "",
		"sub/node_modules/x.js": "",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	var got []string
	for _, f := range unusedListFiles([]string{"sub"}, []string{".js"}) {
		got = append(got, f.filename)
	}
	// sub's configuration is root: the outer configuration's outer.js
	// pattern does not apply, and node_modules is ignored by default.
	want := []string{filepath.Join(dir, "sub/kept.js"), filepath.Join(dir, "sub/outer.js")}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if r := eslintrcListPanic([]string{"sub/nothing-*.js"}); r == nil || !strings.Contains(r.(error).Error(), "No files matching 'sub/nothing-*.js' were found.") {
		t.Fatalf("got %v, want the error for a pattern without files", r)
	}
	if r := eslintrcListPanic([]string{"sub/inner.js"}); r != nil {
		t.Fatalf("a file named by the pattern is listed even when ignored, got %v", r)
	}
	if r := eslintrcListPanic([]string{"sub/inner*.js"}); r == nil || !strings.Contains(r.(error).Error(), "All files matched by 'sub/inner*.js' are ignored.") {
		t.Fatalf("got %v, want the error for a pattern with ignored files only", r)
	}
}
