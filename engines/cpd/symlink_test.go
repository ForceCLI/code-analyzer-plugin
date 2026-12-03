package cpd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// PMD 7.29.0's FileCollector leaves out a file that is a symbolic link
// ("Not a regular file"), and keeps a file in a folder that is one: sf
// 5.17.0 reports no match with the linked file in a workspace that holds
// a file and a link to its copy.
func TestCollectFiles_leaves_out_files_that_are_symbolic_links(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "D.cls"), []byte("public class D {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "E.cls"), []byte("public class E {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(real, "D.cls"), filepath.Join(dir, "D.cls")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "linkdir")); err != nil {
		t.Skip(err)
	}
	files := []string{filepath.Join(dir, "D.cls"), filepath.Join(dir, "E.cls"), filepath.Join(dir, "linkdir", "D.cls")}
	for _, skip := range []bool{false, true} {
		got := collectFiles(files, skip)
		want := []string{filepath.Join(dir, "E.cls"), filepath.Join(dir, "linkdir", "D.cls")}
		if !slices.Equal(got, want) {
			t.Errorf("skipDuplicateFiles %v: %v, want %v", skip, got, want)
		}
	}
}
