package engineapi

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf16"
)

// compareByEncodedUnits is the definition CompareUTF16 must agree with.
func compareByEncodedUnits(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			if ua[i] < ub[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(ua) < len(ub):
		return -1
	case len(ua) > len(ub):
		return 1
	}
	return 0
}

var utf16Cases = []string{
	"", "a", "ab", "b", "B", "/a/b", "/a/b/c", "/a/bc", "/a/b-c",
	"é", "é", "ÿ", "Ā",
	"", "￿", "\U00010000", "\U0001F600", "\U0001F601", "\U00020000",
	"x\U0001F600", "x", "x�",
}

func TestCompareUTF16_orders_strings_by_UTF16_code_units(t *testing.T) {
	for _, a := range utf16Cases {
		for _, b := range utf16Cases {
			if got, want := CompareUTF16(a, b), compareByEncodedUnits(a, b); got != want {
				t.Errorf("CompareUTF16(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
}

// A code point above U+FFFF begins with a high surrogate, below U+E000, so
// it sorts before U+E000 to U+FFFF though its code point is greater.
func TestCompareUTF16_puts_code_points_above_U_FFFF_before_U_E000(t *testing.T) {
	if CompareUTF16("\U0001F600", "") >= 0 {
		t.Error("U+1F600 does not sort before U+E000")
	}
	if CompareUTF16("\U0001F600", "\U0001F601") >= 0 {
		t.Error("U+1F600 does not sort before U+1F601, which has the same high surrogate")
	}
}

func TestCompareUTF16_counts_invalid_bytes_as_U_FFFD(t *testing.T) {
	if got := CompareUTF16("a\xff", "a\xfe"); got != 0 {
		t.Errorf("CompareUTF16 of two invalid bytes = %d, want 0", got)
	}
	if got := CompareUTF16("a\xff", "a\U0001F600"); got != 1 {
		t.Errorf("CompareUTF16 of an invalid byte and U+1F600 = %d, want 1", got)
	}
}

func TestSortStrings_sorts_by_UTF16_code_units(t *testing.T) {
	for _, values := range [][]string{
		{"/w/b.js", "/w/a.js", "/w/A.js", "/w/a/b.js", "/w/a-b.js", "/w/é.js"},
		{"/w/.js", "/w/\U0001F600.js", "/w/a.js", "/w/￿.js"},
		{"/w/\xff.js", "/w/a.js", "/w/\xfe.js"},
	} {
		got := slices.Clone(values)
		SortStrings(got)
		want := slices.Clone(values)
		slices.SortStableFunc(want, func(a, b string) int {
			if c := compareByEncodedUnits(a, b); c != 0 {
				return c
			}
			if a < b {
				return -1
			}
			if a > b {
				return 1
			}
			return 0
		})
		if !slices.Equal(got, want) {
			t.Errorf("SortStrings(%q) = %q, want %q", values, got, want)
		}
	}
}

func TestExpandToListAllFiles_follows_symbolic_links(t *testing.T) {
	dir := t.TempDir()
	write := func(path string) {
		t.Helper()
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pkg/a.js")
	write("pkg/sub/b.js")
	write("c.js")
	if err := os.Symlink(filepath.Join(dir, "pkg"), filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "c.js"), filepath.Join(dir, "d.js")); err != nil {
		t.Fatal(err)
	}
	got, err := ExpandToListAllFiles([]string{dir, filepath.Join(dir, "pkg")})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, p := range []string{"c.js", "d.js", "linked/a.js", "linked/sub/b.js", "pkg/a.js", "pkg/sub/b.js"} {
		want = append(want, filepath.Join(dir, p))
	}
	if !slices.Equal(got, want) {
		t.Errorf("ExpandToListAllFiles = %q, want %q", got, want)
	}
}

// upstream's fs.promises.stat fails on a link whose target does not exist.
func TestExpandToListAllFiles_fails_on_a_broken_symbolic_link(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "broken")); err != nil {
		t.Fatal(err)
	}
	if _, err := ExpandToListAllFiles([]string{dir}); err == nil {
		t.Error("ExpandToListAllFiles succeeded")
	}
}

func TestWorkspaceFiles_keeps_node_modules_files_under_an_explicit_target(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"src/a.js", "node_modules/p/x.js", "node_modules/p/lib/y.js", "node_modules/q/z.js"} {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := NewWorkspace("w", []string{dir}, []string{filepath.Join(dir, "node_modules", "p")}, nil)
	got, err := w.WorkspaceFiles()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(dir, "node_modules/p/lib/y.js"),
		filepath.Join(dir, "node_modules/p/x.js"),
		filepath.Join(dir, "src/a.js"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("WorkspaceFiles = %q, want %q", got, want)
	}
}

func makeFiles(t *testing.T, dir string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Upstream lists the files of node_modules and dot folders before it
// leaves them out, and fails on a broken link there; the port does not
// enter these folders.
func TestWorkspaceFiles_does_not_enter_node_modules_or_dot_folders(t *testing.T) {
	dir := t.TempDir()
	makeFiles(t, dir, "src/a.js", "node_modules/p/x.js", ".git/config", "src/.cache/y.js")
	for _, folder := range []string{"node_modules/p", ".git", "src/.cache"} {
		if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, folder, "broken")); err != nil {
			t.Fatal(err)
		}
	}
	w := NewWorkspace("w", []string{dir}, nil, nil)
	got, err := w.WorkspaceFiles()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, "src/a.js")}; !slices.Equal(got, want) {
		t.Errorf("WorkspaceFiles = %q, want %q", got, want)
	}
	targeted, err := w.TargetedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, "src/a.js")}; !slices.Equal(targeted, want) {
		t.Errorf("TargetedFiles = %q, want %q", targeted, want)
	}
}

func TestWorkspaceFiles_enters_an_excluded_folder_that_holds_a_workspace_path_or_target(t *testing.T) {
	dir := t.TempDir()
	makeFiles(t, dir, "src/a.js", ".hidden/keep/b.js", ".hidden/other/c.js", "node_modules/p/x.js", "node_modules/q/y.js")
	w := NewWorkspace("w", []string{dir, filepath.Join(dir, ".hidden", "keep")}, []string{filepath.Join(dir, "node_modules", "p", "x.js")}, nil)
	got, err := w.WorkspaceFiles()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(dir, ".hidden/keep/b.js"),
		filepath.Join(dir, "node_modules/p/x.js"),
		filepath.Join(dir, "src/a.js"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("WorkspaceFiles = %q, want %q", got, want)
	}
	targeted, err := w.TargetedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, "node_modules/p/x.js")}; !slices.Equal(targeted, want) {
		t.Errorf("TargetedFiles = %q, want %q", targeted, want)
	}
}

func TestWorkspaceFiles_lists_a_dot_folder_given_as_the_workspace(t *testing.T) {
	dir := t.TempDir()
	makeFiles(t, dir, ".sfdx/a.json", ".sfdx/.inner/b.json")
	w := NewWorkspace("w", []string{filepath.Join(dir, ".sfdx")}, nil, nil)
	got, err := w.WorkspaceFiles()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, ".sfdx/a.json")}; !slices.Equal(got, want) {
		t.Errorf("WorkspaceFiles = %q, want %q", got, want)
	}
}
