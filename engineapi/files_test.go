package engineapi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsSymbolicLink_checks_only_the_last_element_of_the_path(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.cls")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(dir, "link.cls")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "linkdir")); err != nil {
		t.Skip(err)
	}
	for path, want := range map[string]bool{
		file:                                   false,
		filepath.Join(dir, "link.cls"):         true,
		filepath.Join(dir, "linkdir"):          true,
		filepath.Join(dir, "linkdir", "f.cls"): false,
		filepath.Join(dir, "missing.cls"):      false,
	} {
		if got := IsSymbolicLink(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}
